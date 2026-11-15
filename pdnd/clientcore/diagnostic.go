package clientcore

import (
	"errors"
	"sync"
	"time"

	"github.com/aegispanel/nodeagent/outbound"
)

// diagnosticInterval 内同一节点的同一类诊断只报一次：断网时上游每次重试都会失败，
// 不限频会每秒刷上百行（实测断网 70 秒写了一万多行）。
const diagnosticInterval = time.Second

// Diagnostic 只含稳定类别和配置数组下标，不含节点名、目标、凭据或底层错误。
// Node 从 0 开始；LocalReady 不能代替远端健康检查。
// Suppressed 是自上一条同节点同类诊断以来因限频省略的条数；最后一段省略的条数要等下一次同类诊断才报。
type Diagnostic struct {
	Level      string `json:"level"`
	Code       string `json:"code"`
	Node       int    `json:"node"`
	Suppressed int    `json:"suppressed,omitempty"`
}

type diagnosticKey struct {
	node int
	code string
}

type diagnosticState struct {
	at         time.Time
	suppressed int
}

// diagnosticLimiter 按（节点, 类别）限频；键数不超过节点数×类别数，不会无界增长。
type diagnosticLimiter struct {
	mu    sync.Mutex
	now   func() time.Time
	state map[diagnosticKey]*diagnosticState
}

// allow 返回这一条是否该报，以及要随它带出的省略条数。
func (l *diagnosticLimiter) allow(key diagnosticKey) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	s := l.state[key]
	if s != nil && now.Sub(s.at) < diagnosticInterval {
		s.suppressed++
		return false, 0
	}
	suppressed := 0
	if s != nil {
		suppressed = s.suppressed
	}
	if l.state == nil {
		l.state = make(map[diagnosticKey]*diagnosticState)
	}
	l.state[key] = &diagnosticState{at: now}
	return true, suppressed
}

func (r *Runtime) report(n *nodeRuntime, code string) {
	if r.onDiagnostic == nil {
		return
	}
	if ok, suppressed := r.diagnostics.allow(diagnosticKey{n.index, code}); ok {
		r.onDiagnostic(Diagnostic{Level: "warn", Code: code, Node: n.index, Suppressed: suppressed})
	}
}

func (r *Runtime) reportUpstream(n *nodeRuntime, err error) {
	code := "upstream_connect_failed"
	switch {
	case errors.Is(err, outbound.ErrHY3Auth):
		code = "upstream_auth_failed"
	case errors.Is(err, outbound.ErrHY3TLS):
		code = "upstream_tls_failed"
	case errors.Is(err, outbound.ErrHY3Target):
		code = "target_unconfirmed"
	}
	if r.ctx.Err() == nil {
		r.report(n, code)
	}
}
