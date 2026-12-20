// Package quiclife 管理同一服务各监听器接到的 QUIC 连接。
package quiclife

import (
	"context"
	"sync"

	"github.com/sagernet/quic-go"
)

type Group struct {
	AcceptLoops sync.WaitGroup
	active      sync.Map
}

// Track 在 Accept 循环内登记。TUIC 的处理函数在启动子协程后就返回，
// 因此用连接本身的生命周期决定何时移除。
func (g *Group) Track(c *quic.Conn) {
	g.active.Store(c, struct{}{})
	context.AfterFunc(c.Context(), func() { g.active.Delete(c) })
}

type connKey struct{}

// WithConn 把承载流与 UDP 会话的 QUIC 连接挂进交给处理器的 ctx。内核按它认出
// 流属于哪条外层连接：热升级后的上一代排空时，关掉空着的外层连接（kernel 的 outer_idle.go）。
func WithConn(ctx context.Context, c *quic.Conn) context.Context {
	return context.WithValue(ctx, connKey{}, c)
}

// ConnFrom 取出 WithConn 挂上的连接；没有时（HY3 的 TCP 回落等）返回 nil。
func ConnFrom(ctx context.Context) *quic.Conn {
	c, _ := ctx.Value(connKey{}).(*quic.Conn)
	return c
}

// Close 放在关监听和关 transport 之间。先等最后一次 Accept 完成登记，
// 再同步发关闭帧；直接关 transport 会静默销毁连接，客户端仍会复用它。
func (g *Group) Close() error {
	g.AcceptLoops.Wait()
	g.active.Range(func(key, _ any) bool {
		_ = key.(*quic.Conn).CloseWithError(0, "")
		return true
	})
	return nil
}
