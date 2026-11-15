package clientcore

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/aegispanel/nodeagent/outbound"
)

const maxConnections = 256

// ErrListen 是稳定的本地绑定失败类别，不包含监听地址或系统错误文本。
var ErrListen = errors.New("客户端本地端口无法绑定")

type nodeRuntime struct {
	index    int
	config   Node
	out      outbound.Outbound
	listener net.Listener
	slots    chan struct{}
}

// Runtime 拥有本地监听、在途连接与出站；Close 可重复调用并等待收尾。
type Runtime struct {
	ctx          context.Context
	cancel       context.CancelFunc
	nodes        []*nodeRuntime
	mu           sync.Mutex
	conns        map[net.Conn]struct{}
	closed       bool
	once         sync.Once
	wg           sync.WaitGroup
	onDiagnostic func(Diagnostic)
	diagnostics  diagnosticLimiter
}

func Start(ctx context.Context, cfg Config, opts Options) (*Runtime, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if opts.Dialer == nil {
		return nil, errors.New("客户端缺少上游网络能力")
	}
	ctx, cancel := context.WithCancel(ctx)
	r := &Runtime{ctx: ctx, cancel: cancel, conns: make(map[net.Conn]struct{}), onDiagnostic: opts.OnDiagnostic,
		diagnostics: diagnosticLimiter{now: time.Now}}
	for index, n := range cfg.Nodes {
		out, err := outbound.New(outbound.Options{Tag: n.Name, Type: n.Type, Settings: n.Settings, Dialer: opts.Dialer})
		if err != nil {
			_ = r.Close()
			return nil, err
		}
		ln, err := net.Listen("tcp", n.Listen)
		if err != nil {
			_ = out.Close()
			_ = r.Close()
			return nil, ErrListen
		}
		r.nodes = append(r.nodes, &nodeRuntime{index: index, config: n, out: out, listener: ln, slots: make(chan struct{}, maxConnections)})
	}
	for _, n := range r.nodes {
		r.wg.Add(1)
		go r.accept(n)
	}
	go func() { <-ctx.Done(); _ = r.Close() }()
	return r, nil
}

func (r *Runtime) accept(n *nodeRuntime) {
	defer r.wg.Done()
	delay := 5 * time.Millisecond
	for {
		c, err := n.listener.Accept()
		if err != nil {
			if r.ctx.Err() != nil {
				return
			}
			timer := time.NewTimer(delay)
			select {
			case <-r.ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			delay = min(delay*2, time.Second)
			continue
		}
		delay = 5 * time.Millisecond
		select {
		case n.slots <- struct{}{}:
		default:
			_ = c.Close()
			continue
		}
		r.mu.Lock()
		if r.closed {
			r.mu.Unlock()
			<-n.slots
			_ = c.Close()
			return
		}
		r.conns[c] = struct{}{}
		r.wg.Add(1)
		r.mu.Unlock()
		go func() {
			defer r.wg.Done()
			defer func() { _ = c.Close(); r.mu.Lock(); delete(r.conns, c); r.mu.Unlock(); <-n.slots }()
			r.handle(n, c)
		}()
	}
}

func (r *Runtime) Close() error {
	r.once.Do(func() {
		r.mu.Lock()
		r.closed = true
		r.cancel()
		for c := range r.conns {
			_ = c.Close()
		}
		r.mu.Unlock()
		for _, n := range r.nodes {
			_ = n.listener.Close()
		}
		for _, n := range r.nodes {
			_ = n.out.Close()
		}
		r.wg.Wait()
	})
	return nil
}
