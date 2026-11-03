package kernel

import (
	"context"
	"fmt"
)

func (a *vlessAdapter) startXHTTPPacketSession(id string, realitySession *RealitySession) (*xhttpSession, error) {
	if a.xhttpBroker == nil {
		return nil, fmt.Errorf("vless xhttp packet mode is not enabled")
	}
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil, fmt.Errorf("vless adapter closed")
	}
	if existing := a.xhttpSessions[id]; existing != nil {
		a.mu.Unlock()
		return existing, nil
	}
	duplex, err := a.xhttpBroker.OpenDuplex(id)
	if err != nil {
		a.mu.Unlock()
		return nil, err
	}
	ctx, cancel := context.WithCancel(a.ctx)
	session := newXHTTPSession(duplex, ctx, cancel)
	a.xhttpSessions[id] = session
	// Register the worker while holding the adapter lock. Close() takes the
	// same lock before waiting, so a concurrent HTTP request cannot Add to the
	// WaitGroup after shutdown has begun.
	a.wg.Add(1)
	a.mu.Unlock()
	session.once.Do(func() {
		go func() {
			defer a.wg.Done()
			conn := newXHTTPPacketConn(ctx, duplex)
			conn.onAuth = func() { a.xhttpBroker.Authenticated(id) }
			err := a.handleConnSession(ctx, conn, realitySession)
			cancel()
			session.stopReaper()
			// 连同会话中转里的登记一起删：以前只关队列，每个会话在 broker 里
			// 留一对队列直到进程退出。
			_ = a.xhttpBroker.Close(id, err)
			_ = duplex.Uplink.Close(err)
			_ = duplex.Downlink.Close(err)
			a.mu.Lock()
			delete(a.xhttpSessions, id)
			a.mu.Unlock()
		}()
	})
	return session, nil
}

func (a *vlessAdapter) xhttpPacketHandler(ctx context.Context, session XHTTPSession) error {
	var realitySession *RealitySession
	if captured, ok := RealitySessionFromContext(ctx); ok {
		realitySession = &captured
	}
	return serveXHTTPSessionRequest(ctx, session, xhttpDownlinkGrace(a.xhttpConfig.Mode), func() (*xhttpSession, error) {
		return a.startXHTTPPacketSession(session.ID, realitySession)
	})
}
