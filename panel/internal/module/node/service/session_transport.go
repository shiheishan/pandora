package service

import (
	"context"

	"go.uber.org/zap"

	plog "github.com/aegispanel/aegis/internal/pkg/log"
)

// 节点通道的传输优先序：后台设在 settings（node.transport_order），面板在 Welcome 里下发（Welcome.TransportOrder），
// 节点按它排三条通道（gRPC / WebSocket / HTTPS）的先后；改了以后各节点下一次建流时生效。
// 装配：app 里 `nodeSvc.UseTransportPolicy(settingsSvc)`。

// TransportPolicy 是 settings 的传输优先序读取面（只要这一个方法）。
type TransportPolicy interface {
	NodeTransportOrder(ctx context.Context) ([]string, error)
}

// UseTransportPolicy 注入传输优先序的来源。
func (s *Service) UseTransportPolicy(p TransportPolicy) { s.transport = p }

// TransportPolicyBackend 是 SessionBackend 的可选扩展：实现了才会在 Welcome 里带传输优先序。
type TransportPolicyBackend interface {
	TransportOrder(ctx context.Context) ([]string, error)
}

var _ TransportPolicyBackend = (*Service)(nil)

// TransportOrder 实现 TransportPolicyBackend：转给 settings；没装配时为空（节点按自己的顺序）。
func (s *Service) TransportOrder(ctx context.Context) ([]string, error) {
	if s.transport == nil {
		return nil, nil
	}
	return s.transport.NodeTransportOrder(ctx)
}

// loadTransportOrder 建流时读一次优先序；后端没实现或读失败时为空，只记日志，不挡建流。
func (m *Sessions) loadTransportOrder(ctx context.Context) []string {
	be, ok := m.b.(TransportPolicyBackend)
	if !ok {
		return nil
	}
	order, err := be.TransportOrder(ctx)
	if err != nil {
		plog.From(ctx).Warn("读取节点通道传输优先序失败，Welcome 不带", zap.Error(err))
		return nil
	}
	return order
}
