package service

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/google/uuid"

	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
)

type recordingSwitch struct {
	on    bool
	err   error
	asked []string
}

func (r *recordingSwitch) SwitchEnabled(_ context.Context, code string) (bool, error) {
	r.asked = append(r.asked, code)
	return r.on, r.err
}

// 访问留证缺省关：没接开关、开关关着、读开关出错，三种情况都算关；只有 security.access_evidence 读到开才算开。
func TestEnabledOnlyWhenSwitchIsOn(t *testing.T) {
	ctx := context.Background()
	if New(nil, nil).Enabled(ctx) {
		t.Fatal("没接开关读取端应按关处理")
	}
	for _, c := range []struct {
		name string
		sw   recordingSwitch
		want bool
	}{
		{"关着", recordingSwitch{on: false}, false},
		{"读开关出错", recordingSwitch{on: true, err: errors.New("boom")}, false},
		{"开着", recordingSwitch{on: true}, true},
	} {
		s := New(nil, nil)
		sw := c.sw
		s.UseSwitches(&sw)
		if got := s.Enabled(ctx); got != c.want {
			t.Errorf("%s：Enabled = %v，要 %v", c.name, got, c.want)
		}
		if len(sw.asked) != 1 || sw.asked[0] != settingssvc.SwitchSecurityAccessEvidence {
			t.Errorf("%s：读的开关是 %v，应是 %s", c.name, sw.asked, settingssvc.SwitchSecurityAccessEvidence)
		}
	}
}

// 关着时节点发来的上报整份丢弃：不碰库（这里 repo 与事务都是 nil，碰了就 panic），返回 nil 让会话回 ack。
func TestIngestAccessDropsEverythingWhileOff(t *testing.T) {
	s := New(nil, nil)
	s.UseSwitches(&recordingSwitch{on: false})
	end := time.Now().UTC().Add(-10 * time.Minute)
	r := Report{
		Windows: []Window{{Start: end.Add(-5 * time.Minute), End: end, Buckets: []Bucket{{
			NodeUID: 7, Src: netip.MustParseAddr("203.0.113.9"), Inbound: "in-1", Dst: "example.com", Port: 443, Network: "tcp",
			Conns: 1, First: end, Last: end,
		}}}},
		Stats: &Stats{Queued: 1},
	}
	skipped, err := s.IngestAccess(context.Background(), uuid.New(), r)
	if err != nil || skipped != 0 {
		t.Fatalf("关着时应丢弃并返回 (0, nil)，得 (%d, %v)", skipped, err)
	}
}

// 缺口说明：同一个原因并成一行，丢失数相加；原因种类封顶，多出来的并进 other，丢失数一条不少。
func TestCleanGapsMergesAndCaps(t *testing.T) {
	got := cleanGaps([]Gap{{Reason: "queue_full", Lost: 3}, {Reason: " queue_full ", Lost: 4}, {Reason: "", Lost: 1}})
	if len(got) != 2 || got[0].Reason != "queue_full" || got[0].Lost != 7 || got[1].Reason != "unknown" || got[1].Lost != 1 {
		t.Fatalf("同原因应合并：%+v", got)
	}
	var many []Gap
	for i := 0; i < maxGapsPerWindow+50; i++ {
		many = append(many, Gap{Reason: "r" + uuid.NewString()[:8], Lost: 2})
	}
	got = cleanGaps(many)
	if len(got) != maxGapsPerWindow+1 {
		t.Fatalf("应封顶在 %d 种原因加一行 other，得 %d 行", maxGapsPerWindow, len(got))
	}
	last := got[len(got)-1]
	if last.Reason != gapReasonOther || last.Lost != 100 {
		t.Fatalf("多出来的 50 条应并进 other、丢失数 100：%+v", last)
	}
	var total int64
	for _, g := range got {
		total += g.Lost
	}
	if total != int64(len(many))*2 {
		t.Fatalf("丢失数合计 %d，要 %d", total, len(many)*2)
	}
}
