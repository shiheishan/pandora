package grpc

// 节点会话日志：server_id 只由鉴权拦截器挂一次（走生产同样的拦截器链）；对端断开导致的取消不记 Error。

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"testing"
	"time"

	nodev1 "github.com/aegispanel/nodeapi/pandora/node/v1"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc/test/bufconn"

	"github.com/aegispanel/aegis/internal/module/node/service"
	"github.com/aegispanel/aegis/internal/module/node/wire"
	plog "github.com/aegispanel/aegis/internal/pkg/log"
)

// cancelingAuth 是复核身份的替身：cancel 不为空时先取消请求 ctx（节点在查库途中断开），再回 err。
type cancelingAuth struct {
	cancel context.CancelFunc
	err    error
}

func (a *cancelingAuth) AuthorizeInstance(_ context.Context, serverID uuid.UUID, _ *big.Int) (uuid.UUID, error) {
	if a.cancel != nil {
		a.cancel()
	}
	return serverID, a.err
}

// helloOnlyStream 只回一条 Hello，之后的 Recv 报 EOF；Send 一律成功。
type helloOnlyStream struct{ sent bool }

func (s *helloOnlyStream) Send(*nodev1.SessionResponse) error { return nil }

func (s *helloOnlyStream) Recv() (*nodev1.SessionRequest, error) {
	if s.sent {
		return nil, io.EOF
	}
	s.sent = true
	return helloMsg(&nodev1.Hello{}), nil
}

// 节点在鉴权查库或建流途中自己断开时，请求 ctx 被取消、查库回 context canceled：这是对端走了，不记 Warn 以上；
// ctx 还活着时的查库失败（包括错误链里带 context.Canceled 的）照旧记 Error。生产 12-23 一台线路抖动的服务器
// 反复重连，「校验节点身份失败」「建立节点会话失败」把它误记成了 Error。
func TestPeerCanceledAuthNotError(t *testing.T) {
	serverID := uuid.MustParse("0190a000-0000-7000-8000-0000000000c1")
	_, leaf := clientMTLS(t, newTestCA(t), serverID)
	cs := &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{leaf}}}
	cases := []struct {
		name     string
		canceled bool
		err      error
		want     []zapcore.Level
	}{
		{"节点断开", true, context.Canceled, nil},
		{"库挂了", false, errors.New("db down"), []zapcore.Level{zapcore.ErrorLevel}},
		{"节点断开时库恰好也挂了", true, errors.New("db down"), []zapcore.Level{zapcore.ErrorLevel}},
		{"流还活着、下游自己取消", false, fmt.Errorf("pool: %w", context.Canceled), []zapcore.Level{zapcore.ErrorLevel}},
	}
	entries := []struct {
		name string
		run  func(ctx context.Context, auth wire.Authorizer)
	}{
		{"AuthorizeTLS", func(ctx context.Context, auth wire.Authorizer) {
			if _, aerr := wire.AuthorizeTLS(ctx, auth, cs); aerr == nil || aerr.Code != wire.CodeUnavailable {
				t.Fatalf("AuthorizeTLS 应回 Unavailable，得 %v", aerr)
			}
		}},
		{"Driver.Run", func(ctx context.Context, auth wire.Authorizer) {
			svc := service.New(nil, nil, nil, nil)
			svc.UseSessions(service.NewSessionManager(newFakeBackend(), nil, testSessionOpt))
			ctx = wire.WithCertSerial(wire.WithInstanceID(wire.WithServerID(ctx, serverID), serverID), leaf.SerialNumber)
			if err := (&wire.Driver{Svc: svc, Auth: auth}).Run(ctx, &helloOnlyStream{}, nodev1.Transport_TRANSPORT_GRPC); err == nil {
				t.Fatal("Driver.Run 应失败")
			}
		}},
	}
	for _, e := range entries {
		for _, c := range cases {
			core, logs := observer.New(zapcore.DebugLevel)
			ctx, cancel := context.WithCancel(plog.With(context.Background(), zap.New(core)))
			auth := &cancelingAuth{err: c.err}
			if c.canceled {
				auth.cancel = cancel
			}
			e.run(ctx, auth)
			cancel()
			var got []zapcore.Level
			for _, l := range logs.All() {
				if l.Level >= zapcore.WarnLevel {
					got = append(got, l.Level)
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(c.want) {
				t.Errorf("%s／%s：Warn 以上应为 %v，得 %v（%v）", e.name, c.name, c.want, got, logs.All())
			}
		}
	}
}

// fieldCount 是 fields 里键为 key 的字段个数。
func fieldCount(fields []zapcore.Field, key string) int {
	n := 0
	for _, f := range fields {
		if f.Key == key {
			n++
		}
	}
	return n
}

func TestSessionLogsCarryServerIDOnce(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	serverID := uuid.MustParse("0190a000-0000-7000-8000-0000000000b1")

	b := newFakeBackend()
	svc := service.New(nil, nil, nil, nil)
	m := service.NewSessionManager(b, nil, testSessionOpt)
	svc.UseSessions(m)

	ca := newTestCA(t)
	lis := bufconn.Listen(bufSize)
	auth := &fakeAuth{}
	srv, err := newServer(Options{
		PublicHost: "node.example.test",
		CA:         ca,
		Logger:     zap.New(core),
	}, &fakeEnroller{}, auth, newControlServer(svc, auth))
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = srv.ServeListener(lis)
	}()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})

	tlsCfg, _ := clientMTLS(t, ca, serverID)
	conn := dial(t, lis, tlsCfg)
	ctx, cancel := streamCtx(t)
	defer cancel()
	stream, err := nodev1.NewControlServiceClient(conn).Session(ctx)
	if err != nil {
		t.Fatalf("Session: %v", err)
	}

	if err := stream.Send(helloMsg(&nodev1.Hello{})); err != nil {
		t.Fatalf("Send hello: %v", err)
	}
	drainWelcome(t, stream)

	if err := stream.Send(&nodev1.SessionRequest{
		Seq:  2,
		Body: &nodev1.SessionRequest_Hello{Hello: &nodev1.Hello{}},
	}); err != nil {
		t.Fatalf("Send mid-stream hello: %v", err)
	}
	if err := stream.Send(&nodev1.SessionRequest{
		Seq: 3,
		Body: &nodev1.SessionRequest_ConfigAck{
			ConfigAck: &nodev1.ConfigAck{
				NodeId:        uuid.New().String(),
				ContentSha256: strings.Repeat("a", 64),
				Phase:         nodev1.ConfigPhase_CONFIG_PHASE_SWITCHED,
			},
		},
	}); err != nil {
		t.Fatalf("Send config ack: %v", err)
	}

	msgs := []string{
		"节点会话已建立",
		"流中途又收到 Hello，忽略",
		"配置回执的摘要不是最近下发的，忽略",
	}
	waitFor(t, 3*time.Second, func() bool {
		for _, msg := range msgs {
			if logs.FilterMessage(msg).Len() < 1 {
				return false
			}
		}
		return true
	}, "三条会话日志")

	wantServerID := serverID.String()
	for _, msg := range msgs {
		for _, e := range logs.FilterMessage(msg).All() {
			if n := fieldCount(e.Context, "server_id"); n != 1 {
				t.Fatalf("日志「%s」：server_id 出现 %d 次，期望 1", msg, n)
			}
			for _, f := range e.Context {
				if f.Key == "server_id" && f.String != wantServerID {
					t.Fatalf("日志「%s」：server_id=%q，期望 %q", msg, f.String, wantServerID)
				}
			}
			if n := fieldCount(e.Context, "req_id"); n != 1 {
				t.Fatalf("日志「%s」：req_id 出现 %d 次，期望 1", msg, n)
			}
			if msg == "节点会话已建立" || msg == "配置回执的摘要不是最近下发的，忽略" {
				if n := fieldCount(e.Context, "session_id"); n != 1 {
					t.Fatalf("日志「%s」：session_id 出现 %d 次，期望 1", msg, n)
				}
			}
		}
	}

	for _, e := range logs.All() {
		if n := fieldCount(e.Context, "server_id"); n > 1 {
			t.Fatalf("日志「%s」：server_id 出现 %d 次，不得超过 1", e.Message, n)
		}
	}
}
