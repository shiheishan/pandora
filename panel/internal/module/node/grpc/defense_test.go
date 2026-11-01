package grpc

import (
	"context"
	"sync"
	"testing"
	"time"

	nodev1 "github.com/aegispanel/nodeapi/pandora/node/v1"
	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/node/service"
)

// defenseBackend 在假后端上加 IngestDefense（service.DefenseBackend）。
type defenseBackend struct {
	*fakeBackend
	dmu     sync.Mutex
	reports []service.DefenseReport
}

func (d *defenseBackend) IngestDefense(_ context.Context, _ uuid.UUID, r service.DefenseReport) error {
	d.dmu.Lock()
	d.reports = append(d.reports, r)
	d.dmu.Unlock()
	return nil
}

func (d *defenseBackend) got() []service.DefenseReport {
	d.dmu.Lock()
	defer d.dmu.Unlock()
	return append([]service.DefenseReport(nil), d.reports...)
}

// 节点在流上发的防御上报经 recvLoop 转成 service 类型并交给后端；Welcome 里声明了 defense_v1。
func TestSessionDefenseReportReachesBackend(t *testing.T) {
	b := &defenseBackend{fakeBackend: newFakeBackend()}
	client, _ := startControl(t, b, testSessionOpt, true)
	ctx, cancel := streamCtx(t)
	defer cancel()
	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(helloMsg(&nodev1.Hello{Features: []string{"users_delta", "defense_v1", "unknown_feature"}})); err != nil {
		t.Fatal(err)
	}
	welcome := recvResp(t, stream)
	if welcome.GetWelcome() == nil {
		t.Fatalf("期望 Welcome，得到 %v", welcome)
	}
	var hasDefense bool
	for _, f := range welcome.GetWelcome().GetFeatures() {
		hasDefense = hasDefense || f == "defense_v1"
		if f == "unknown_feature" {
			t.Fatal("面板不该回声它不认识的能力")
		}
	}
	if !hasDefense {
		t.Fatalf("Welcome 应声明 defense_v1：%v", welcome.GetWelcome().GetFeatures())
	}

	now := time.Now()
	if err := stream.Send(&nodev1.SessionRequest{Seq: 2, Body: &nodev1.SessionRequest_DefenseReport{DefenseReport: &nodev1.DefenseReport{
		BootId: "boot-x", BatchSeq: 9,
		WindowStartUnixMs: now.Add(-time.Minute).UnixMilli(), WindowEndUnixMs: now.UnixMilli(),
		DroppedBuckets: 3,
		Stats:          &nodev1.DefenseStats{Mode: "monitor", Tarpitted: 4, TrackedSources: 2, Tripped: true},
		Buckets: []*nodev1.DefenseBucket{
			{Source: "203.0.113.5", Scenario: nodev1.DefenseScenario_DEFENSE_SCENARIO_AUTH_FAIL, Count: 7, FirstUnixMs: now.Add(-50 * time.Second).UnixMilli(),
				LastUnixMs: now.UnixMilli(), Inbound: "n1", Level: 2, Authenticated: true, ObserveOnly: false,
				PortPairs: 6, PortSame: 4, PortSeq: 1},
			{Source: "not-an-ip", Scenario: nodev1.DefenseScenario_DEFENSE_SCENARIO_TLS_GARBAGE, Count: 1},
			{Source: " 2001:db8::1 ", Scenario: nodev1.DefenseScenario_DEFENSE_SCENARIO_REPLAY_HIT, Count: 2, ObserveOnly: true},
		},
	}}}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, func() bool { return len(b.got()) == 1 }, "后端收到防御上报")
	r := b.got()[0]
	if r.BootID != "boot-x" || r.BatchSeq != 9 || r.DroppedBuckets != 3 || r.Stats.Mode != "monitor" || r.Stats.Tarpitted != 4 ||
		r.Stats.TrackedSources != 2 || !r.Stats.Tripped {
		t.Fatalf("头部或统计转换不对：%+v", r)
	}
	if len(r.Buckets) != 2 {
		t.Fatalf("无效来源的桶应在传输层丢掉，得到 %d 个桶", len(r.Buckets))
	}
	if x := r.Buckets[0]; x.Source.String() != "203.0.113.5" || x.Scenario != 6 || x.Count != 7 || x.Inbound != "n1" || x.Level != 2 || !x.Authenticated || x.ObserveOnly {
		t.Fatalf("桶转换不对：%+v", x)
	} else if x.PortPairs != 6 || x.PortSame != 4 || x.PortSeq != 1 {
		t.Fatalf("端口摘要转换不对：%+v", x)
	}
	if x := r.Buckets[1]; x.Source.String() != "2001:db8::1" || x.Scenario != 7 || !x.ObserveOnly {
		t.Fatalf("带空格的 IPv6 来源应被裁剪后解析：%+v", x)
	}
}

// 后端没实现 DefenseBackend（旧替身 / 精简装配）：收到防御上报只是忽略，流不断，后续消息照常处理。
func TestSessionDefenseReportIgnoredWithoutBackendSupport(t *testing.T) {
	b := newFakeBackend()
	client, _ := startControl(t, b, testSessionOpt, true)
	ctx, cancel := streamCtx(t)
	defer cancel()
	stream, err := client.Session(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(helloMsg(&nodev1.Hello{})); err != nil {
		t.Fatal(err)
	}
	drainWelcome(t, stream)
	if err := stream.Send(&nodev1.SessionRequest{Seq: 2, Body: &nodev1.SessionRequest_DefenseReport{DefenseReport: &nodev1.DefenseReport{BootId: "b", BatchSeq: 1}}}); err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&nodev1.SessionRequest{Seq: 3, Body: &nodev1.SessionRequest_Traffic{Traffic: &nodev1.TrafficReport{ReportId: "after-defense"}}}); err != nil {
		t.Fatal(err)
	}
	ack := recvResp(t, stream)
	if ack.GetTrafficAck().GetReportId() != "after-defense" {
		t.Fatalf("防御上报被忽略后，后面的流量上报应照常确认：%v", ack)
	}
}

// 开关下发的转换：修订号、总开关和 L2–L5 原样带到线上；负修订号夹成 0。
func TestOutboundDefenseSettingsToProto(t *testing.T) {
	msgs := outboundToProto(service.Outbound{Kind: service.OutDefenseSettings, Defense: service.DefenseSettings{
		Revision: 9, Mode: "monitor", Level2: "off", Level3: "enforce", Level4: "monitor", Level5: "monitor",
	}})
	if len(msgs) != 1 {
		t.Fatalf("消息数 %d", len(msgs))
	}
	d := msgs[0].GetDefenseSettings()
	if d == nil || d.GetRevision() != 9 || d.GetMode() != "monitor" || d.GetLevel2() != "off" ||
		d.GetLevel3() != "enforce" || d.GetLevel4() != "monitor" || d.GetLevel5() != "monitor" {
		t.Fatalf("开关转换不符：%+v", d)
	}
	neg := outboundToProto(service.Outbound{Kind: service.OutDefenseSettings, Defense: service.DefenseSettings{Revision: -1}})
	if neg[0].GetDefenseSettings().GetRevision() != 0 {
		t.Fatal("负修订号应夹成 0")
	}
}

// 节点上报的生效模式与已应用修订号带到 service。
func TestDefenseStatsCarriesAppliedSettings(t *testing.T) {
	got := defenseFromProto(&nodev1.DefenseReport{Stats: &nodev1.DefenseStats{
		Mode: "enforce", EffectiveLevels: "L2:enforce,L3:monitor", AppliedSettingsRevision: 4,
	}})
	if got.Stats.EffectiveLevels != "L2:enforce,L3:monitor" || got.Stats.AppliedSettingsRevision != 4 {
		t.Fatalf("%+v", got.Stats)
	}
}

// 内核层状态码与端口扫描标记数带到 service；旧节点不报时是空串。
func TestDefenseStatsCarriesKernelFW(t *testing.T) {
	got := defenseFromProto(&nodev1.DefenseReport{Stats: &nodev1.DefenseStats{KernelFw: "helper_error", KernelFwScanFlags: 9}})
	if got.Stats.KernelFW != "helper_error" || got.Stats.KernelFWScanFlags != 9 {
		t.Fatalf("%+v", got.Stats)
	}
	if old := defenseFromProto(&nodev1.DefenseReport{Stats: &nodev1.DefenseStats{Mode: "monitor"}}); old.Stats.KernelFW != "" {
		t.Fatalf("旧节点不报应是空串：%+v", old.Stats)
	}
}
