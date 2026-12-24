package grpc

import (
	"context"
	"math/big"
	"net"
	"net/netip"
	"testing"

	nodev1 "github.com/aegispanel/nodeapi/pandora/node/v1"
	ggrpc "google.golang.org/grpc"
	"google.golang.org/grpc/peer"

	"github.com/aegispanel/aegis/internal/module/node/service"
	"github.com/aegispanel/aegis/internal/module/node/wire"
)

// peerStream 是带 ctx 的服务端流替身：回一条 Hello 就结束。
type peerStream struct {
	ggrpc.ServerStream
	helloOnlyStream
	ctx context.Context
}

func (s *peerStream) Context() context.Context { return s.ctx }

// gRPC 是节点直连，建流时要把对端地址带进 Hello（自家地址的豁免靠它）。
func TestSessionHelloCarriesPeerAddr(t *testing.T) {
	b := newFakeBackend()
	svc := service.New(nil, nil, nil, nil)
	svc.UseSessions(service.NewSessionManager(b, nil, testSessionOpt))
	ctx := peer.NewContext(context.Background(), &peer.Peer{Addr: &net.TCPAddr{IP: net.ParseIP("203.0.113.7"), Port: 4433}})
	ctx = wire.WithInstanceID(wire.WithServerID(ctx, testServerID), testServerID)
	ctx = wire.WithCertSerial(ctx, big.NewInt(1))
	_ = newControlServer(svc, &fakeAuth{}).Session(&peerStream{ctx: ctx})
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.hellos) != 1 || b.hellos[0].PeerAddr != netip.MustParseAddr("203.0.113.7") {
		t.Fatalf("Hello 应带对端地址：%+v", b.hellos)
	}
}

var _ nodev1.ControlService_SessionServer = (*peerStream)(nil)
