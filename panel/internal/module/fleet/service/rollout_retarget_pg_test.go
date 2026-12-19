package service

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// 停发时不能靠重新指定同一个包或清空目标把故障证据清零（那等于绕过停发）：放行口只有 exclude。
// 关了总开关再指定也一样；整单拒绝，同一次修改里的别的项也不落库。面板换上了另一个包时照常能定为目标。
func TestRolloutHaltedRefusesRetarget(t *testing.T) {
	e, ctx := newRolloutEnvCommitted(t)
	e.publish(t, "v100", 100)
	a := e.liveMachine(t, ctx, "retarget-a")
	e.liveMachine(t, ctx, "retarget-b")
	e.update(t, ctx, RolloutPatch{Mode: rolloutPtr(RolloutObserve), Follow: rolloutPtr(false), Target: rolloutPtr(RolloutTargetCurrent)})

	// 没停发时重新指定同一个包照常可以（清失败与退避）
	e.now = e.now.Add(time.Minute)
	e.update(t, ctx, RolloutPatch{Target: rolloutPtr(RolloutTargetCurrent)})

	e.now = e.now.Add(10 * time.Minute)
	e.brokenOnTarget(t, ctx, a, "v100", 100)
	before := e.status(t, ctx)
	if before.Plan.State != RolloutHalted {
		t.Fatalf("前提：停发：%+v", before.Plan)
	}
	audits := e.auditCount("server.rollout_changed")

	e.now = e.now.Add(time.Minute)
	for _, mode := range []string{RolloutObserve, RolloutOn, RolloutOff} {
		e.update(t, ctx, RolloutPatch{Mode: rolloutPtr(mode)})
		audits++
		for _, target := range []string{RolloutTargetCurrent, RolloutTargetNone} {
			err := e.svc.UpdateRollout(ctx, RolloutPatch{Follow: rolloutPtr(true), Target: rolloutPtr(target)})
			if err == nil || errs.As(err).Code != errs.Conflict {
				t.Fatalf("mode=%s 停发时 --target %s 应回 409：%v", mode, target, err)
			}
		}
	}
	e.update(t, ctx, RolloutPatch{Mode: rolloutPtr(RolloutObserve)})
	audits++
	after := e.status(t, ctx)
	if after.Plan.State != RolloutHalted || !after.Config.TargetSince.Equal(before.Config.TargetSince) ||
		after.Config.TargetVersion != "v100" || after.Config.Follow {
		t.Fatalf("被拒的修改不该动设置，证据应还在：state=%s %+v", after.Plan.State, after.Config)
	}
	if n := e.auditCount("server.rollout_changed"); n != audits {
		t.Fatalf("被拒的修改不留审计：%d 条，应 %d 条", n, audits)
	}

	// 目标的归档一时读不出：结论变成 blocked，证据还在，照样拒绝；归档回来后仍停发、target_since 没动
	archive := filepath.Join(e.dist+"-versions", before.Config.TargetManifestSHA)
	if err := os.Rename(archive, archive+".away"); err != nil {
		t.Fatal(err)
	}
	if v := e.status(t, ctx); v.Plan.State != RolloutBlocked {
		t.Fatalf("前提：归档读不出时结论是 blocked：%+v", v.Plan)
	}
	if err := e.svc.UpdateRollout(ctx, RolloutPatch{Target: rolloutPtr(RolloutTargetNone)}); err == nil || errs.As(err).Code != errs.Conflict {
		t.Fatalf("归档读不出时清空目标也应回 409：%v", err)
	}
	if err := os.RemoveAll(archive); err != nil { // 被拒之前的 --target current 可能已把归档重新放好
		t.Fatal(err)
	}
	if err := os.Rename(archive+".away", archive); err != nil {
		t.Fatal(err)
	}
	if v := e.status(t, ctx); v.Plan.State != RolloutHalted || !v.Config.TargetSince.Equal(before.Config.TargetSince) {
		t.Fatalf("归档回来后应仍停发、证据还在：state=%s %+v", v.Plan.State, v.Config)
	}

	// 面板换上了序号更高的另一个包：照常能定为目标（新版本是停发的出路之一）
	e.publish(t, "v200", 200)
	e.update(t, ctx, RolloutPatch{Target: rolloutPtr(RolloutTargetCurrent)})
	if v := e.status(t, ctx); v.Config.TargetVersion != "v200" || v.Plan.State == RolloutHalted {
		t.Fatalf("新包应能定为目标并解除停发：state=%s %+v", v.Plan.State, v.Config)
	}
}

// 停发后人查明是那台机器自己的事、把它排除：不再停发，这时重新指定同一个包不再被拒。
func TestRolloutRetargetAllowedAfterExclude(t *testing.T) {
	e, ctx := newRolloutEnvCommitted(t)
	e.publish(t, "v100", 100)
	a := e.liveMachine(t, ctx, "excl-a")
	e.liveMachine(t, ctx, "excl-b")
	e.update(t, ctx, RolloutPatch{Mode: rolloutPtr(RolloutObserve), Target: rolloutPtr(RolloutTargetCurrent)})
	e.now = e.now.Add(10 * time.Minute)
	e.brokenOnTarget(t, ctx, a, "v100", 100)
	if err := e.svc.UpdateRollout(ctx, RolloutPatch{Target: rolloutPtr(RolloutTargetCurrent)}); err == nil || errs.As(err).Code != errs.Conflict {
		t.Fatalf("前提：停发时被拒：%v", err)
	}
	if err := e.svc.ExcludeRollout(ctx, a, "这台机器自己的事"); err != nil {
		t.Fatal(err)
	}
	e.update(t, ctx, RolloutPatch{Target: rolloutPtr(RolloutTargetCurrent)})
}
