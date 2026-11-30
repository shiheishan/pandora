package service

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"

	accesssvc "github.com/aegispanel/aegis/internal/module/access/service"
)

// accessBackend 在假后端上加访问留证入账（AccessBackend）。
type accessBackend struct {
	*fakeBackend
	mu      sync.Mutex
	enabled bool
	err     error
	skipped int
	got     []accesssvc.Report
}

func (b *accessBackend) AccessEnabled(context.Context) bool { return b.enabled }

func (b *accessBackend) IngestAccess(_ context.Context, _ uuid.UUID, r accesssvc.Report) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.err != nil {
		return 0, b.err
	}
	b.got = append(b.got, r)
	return b.skipped, nil
}

// switchedSink 是一个带开关的入账端口（access 模块的 Service 就是这个形状）。
type switchedSink struct{ on bool }

func (s *switchedSink) Enabled(context.Context) bool { return s.on }

func (s *switchedSink) IngestAccess(context.Context, uuid.UUID, accesssvc.Report) (int, error) {
	return 0, nil
}

// 访问留证缺省关：入账端口装配了也不够，后台开关关着时面板不声明 access_v1，节点不上传；打开后新建的会话才协商。
func TestAccessNotNegotiatedWhileEvidenceSwitchIsOff(t *testing.T) {
	ctx := context.Background()
	svc := New(nil, nil, nil, nil)
	if svc.AccessEnabled(ctx) {
		t.Fatal("没装配入账端口不该算开")
	}
	sink := &switchedSink{on: false}
	svc.UseAccess(sink)
	if svc.AccessEnabled(ctx) {
		t.Fatal("开关关着不该算开")
	}
	// 会话层只认 AccessEnabled：这里用真 Service 的回答驱动协商
	open := func() *Session {
		b := &accessBackend{fakeBackend: newFakeBackend(), enabled: svc.AccessEnabled(ctx)}
		s, _ := NewSessionManager(b, nil, fastOptions()).Open(ctx, uuid.New(), Hello{Features: []string{FeatureAccessV1}})
		return s
	}
	if s := open(); s.accessV1 || slices.Contains(s.features, FeatureAccessV1) {
		t.Fatal("开关关着时不该向节点声明 access_v1")
	}
	sink.on = true
	if !svc.AccessEnabled(ctx) {
		t.Fatal("开关打开且端口装配了应算开")
	}
	if s := open(); !s.accessV1 || !slices.Contains(s.features, FeatureAccessV1) {
		t.Fatal("开关打开后新建的会话应协商 access_v1")
	}
}

func accessAcks(ss []Outbound) []Outbound {
	var out []Outbound
	for _, o := range ss {
		if o.Kind == OutAccessAck {
			out = append(out, o)
		}
	}
	return out
}

// 面板装配了入账端口且节点声明了 access_v1 才协商；缺一个就不协商，这条流发来的上报也被忽略。
func TestAccessNegotiatedOnlyWhenBothSidesSupportIt(t *testing.T) {
	ctx := context.Background()
	on := &accessBackend{fakeBackend: newFakeBackend(), enabled: true}
	m := NewSessionManager(on, nil, fastOptions())
	with, _ := m.Open(ctx, uuid.New(), Hello{Features: []string{FeatureUsersDelta, FeatureAccessV1}})
	if !with.accessV1 {
		t.Fatal("双方都支持应协商 access_v1")
	}
	without, _ := m.Open(ctx, uuid.New(), Hello{Features: []string{FeatureUsersDelta}})
	if without.accessV1 {
		t.Fatal("节点没声明不该协商")
	}
	off := &accessBackend{fakeBackend: newFakeBackend(), enabled: false}
	m2 := NewSessionManager(off, nil, fastOptions())
	noSink, _ := m2.Open(ctx, uuid.New(), Hello{Features: []string{FeatureAccessV1}})
	if noSink.accessV1 {
		t.Fatal("面板没装配入账端口不该协商")
	}
	noSink.HandleAccess(ctx, "r1", accesssvc.Report{})
	if len(off.got) != 0 || len(accessAcks(pending(noSink))) != 0 {
		t.Fatal("没协商的流发来的上报应忽略，也不回 ack")
	}
}

// 入账成功回 ack；上报本身不合规也回 ack（免得节点无限重发）；临时失败不回 ack（节点会重发）。
func TestHandleAccessAcksOnSuccessAndInvalidButNotOnTransientFailure(t *testing.T) {
	ctx := context.Background()
	b := &accessBackend{fakeBackend: newFakeBackend(), enabled: true}
	m := NewSessionManager(b, nil, fastOptions())
	s, _ := m.Open(ctx, uuid.New(), Hello{Features: []string{FeatureAccessV1}})
	_ = pending(s)

	s.HandleAccess(ctx, "r-ok", accesssvc.Report{})
	if acks := accessAcks(pending(s)); len(acks) != 1 || acks[0].ReportID != "r-ok" {
		t.Fatalf("成功应回 ack：%+v", acks)
	}
	b.err = accesssvc.ErrReportInvalid
	s.HandleAccess(ctx, "r-bad", accesssvc.Report{})
	if acks := accessAcks(pending(s)); len(acks) != 1 || acks[0].ReportID != "r-bad" {
		t.Fatalf("不合规也应回 ack：%+v", acks)
	}
	b.err = errors.New("db down")
	s.HandleAccess(ctx, "r-fail", accesssvc.Report{})
	if acks := accessAcks(pending(s)); len(acks) != 0 {
		t.Fatalf("临时失败不该回 ack：%+v", acks)
	}
}
