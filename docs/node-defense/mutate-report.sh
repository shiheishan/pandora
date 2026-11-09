#!/bin/bash
# 防御上报链路（内核窗口聚合、节点上报器、按面板过滤、面板入账）的变异检查：每个变异体必须让对应测试变红（KILLED）。
# 在能跑 go test 与 PG 测试的环境里执行（WSL / Linux，PANDORA_TEST_DATABASE_URL 已设）：bash docs/node-defense/mutate-report.sh
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
survived=0
run() { # name dir file go-pkg test-regex sedexpr
  local name="$1" dir="$2" file="$3" pkg="$4" re="$5" expr="$6"
  cd "$ROOT/$dir" || exit 97
  cp "$file" /tmp/mutr.bak
  sed -i "$expr" "$file"
  if cmp -s "$file" /tmp/mutr.bak; then echo "$name: NO-CHANGE (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(go test "$pkg" -short -count=1 -run "$re" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed" | tr '\n' ' ' | cut -c1-160)
  cp /tmp/mutr.bak "$file"
  case "$out" in *"--- FAIL"*) echo "KILLED   $name" ;; *) echo "SURVIVED $name => $out"; survived=$((survived+1)) ;; esac
}
K='TestDefenseWindow|TestDefenseBucket'
run agg-bucket-cap-off pdnd kernel/defense_report.go ./kernel "$K" 's/if len(w.buckets) >= defenseMaxBuckets {/if false {/'
run agg-consumer-cap-off pdnd kernel/defense_report.go ./kernel "$K" 's/if len(a.consumers) >= defenseMaxConsumers {/if false {/'
run agg-no-reset-after-drain pdnd kernel/defense_report.go ./kernel "$K" 's/w.start, w.buckets, w.dropped = now, make(map\[bucketKey\]\*bucketVal), 0/w.start = now/'
run agg-auth-flag-lost pdnd kernel/defense_report.go ./kernel "$K" 's/b.authenticated = b.authenticated || authenticated/b.authenticated = false/'
run agg-udp-flag-lost pdnd kernel/defense_report.go ./kernel "$K" 's/b.observeOnly = observeOnly/b.observeOnly = false/'
run agg-ignores-off-switch pdnd kernel/source_guard.go ./kernel "$K" 's/^\tif !g.active(cfg) || sc == ScenarioNone || sc >= numScenarios {/\tif sc == ScenarioNone || sc >= numScenarios {/'
run agg-udp-not-recorded pdnd kernel/source_guard.go ./kernel "$K" 's/g.agg.record(key, sc, tag, g.now(), 0, false, true, 0, x, false)/_ = tag/'
run agg-multi-port-not-recorded pdnd kernel/source_guard.go ./kernel "$K" 's/^\tif multiFired {/\tif false \&\& multiFired {/'
run scoped-leaks-other-panels pdnd core/scoped.go ./core 'TestScopedDefense' 's/if own, ok := s.Owns(b.Inbound); ok {/if own, ok := b.Inbound, true; ok {/'
run scoped-shared-consumer pdnd core/scoped.go ./core 'TestScopedDefense' 's/dr.DrainDefenseWindow(s.prefix+consumer, now)/dr.DrainDefenseWindow(consumer, now)/'
N='TestDefense'
run node-queue-unbounded pdnd node/defense_report.go ./node "$N" 's/for len(d.pending) > defensePendingMax {/for false {/'
run node-bucket-cap-off pdnd node/defense_report.go ./node "$N" 's/if len(buckets) > defenseMaxBucketsPerReport {/if false {/'
run node-ignores-negotiation pdnd node/defense_report.go ./node "$N" 's/if !s.defenseNegotiated {/if false {/'
run node-resend-drops-on-fail pdnd node/defense_report.go ./node "$N" 's/^\t\td.pending = d.pending\[1:\]\n//; s/if !sender.SendDefenseReport(d.pending\[0\]) {/if !sender.SendDefenseReport(d.pending[0]) \&\& false {/'
run node-no-idle-throttle pdnd node/defense_report.go ./node "$N" 's/now.Sub(d.lastSent) >= defenseIdleReportEvery/true/'
run node-seq-not-monotonic pdnd node/defense_report.go ./node "$N" 's/^\td.seq++/\td.seq = 1/'
P='TestIngestDefense|TestPurgeDefense|TestUpsertDefense'
run panel-not-idempotent panel internal/module/node/service/defense.go ./internal/module/node/service "$P" 's/if err != nil || !fresh {/if err != nil || (!fresh \&\& false) {/'
run panel-no-time-clamp panel internal/module/node/service/defense.go ./internal/module/node/service "$P" 's/^\t\tcase t.IsZero() || t.Before(lo):/\t\tcase false:/'
run panel-trusts-source-keying panel internal/module/node/service/defense.go ./internal/module/node/service "$P" 's/src := deviceKey(b.Source)/src := b.Source.String()/'
run panel-no-age-check panel internal/module/node/service/defense.go ./internal/module/node/service "$P" 's/end.Before(now.Add(-defenseMaxAge)) || //'
run panel-no-bucket-limit panel internal/module/node/service/defense.go ./internal/module/node/service "$P" 's/ || len(r.Buckets) > DefenseMaxBuckets//'
run panel-no-merge panel internal/module/node/service/defense.go ./internal/module/node/service "$P" 's/if row := merged\[k\]; row != nil {/if row := merged[k]; false \&\& row != nil {/'
run panel-retention-wrong-hourly panel internal/module/node/service/retention.go ./internal/module/node/service "$P" 's/before = now.AddDate(0, 0, -DefenseHourlyRetentionDays)/before = now.AddDate(0, 0, -DefenseWatermarkRetentionDays)/'
run panel-retention-wrong-watermark panel internal/module/node/service/retention.go ./internal/module/node/service "$P" 's/before = now.AddDate(0, 0, -DefenseWatermarkRetentionDays)/before = now.AddDate(0, 0, -DefenseHourlyRetentionDays)/'
run panel-status-older-overwrites panel internal/module/node/repo/defense.go ./internal/module/node/service "$P" 's/ WHERE d.reported_at <= EXCLUDED.reported_at//'
run panel-hourly-no-accumulate panel internal/module/node/repo/defense.go ./internal/module/node/service "$P" 's/event_count          = h.event_count + EXCLUDED.event_count,/event_count          = EXCLUDED.event_count,/'
# B 批：水位去重、小时表新键与新列（00122）
run panel-watermark-no-guard panel internal/module/node/repo/defense.go ./internal/module/node/service "$P" 's/ WHERE w.last_seq < EXCLUDED.last_seq//'
run panel-detail-not-in-key panel internal/module/node/service/defense.go ./internal/module/node/service "$P" 's/detail: int16(detail)}/detail: 0}/'
run panel-detail-unclamped panel internal/module/node/service/defense.go ./internal/module/node/service "$P" 's/if detail < 0 || detail > defenseMaxDetail {/if false {/'
run panel-creds-summed panel internal/module/node/repo/defense.go ./internal/module/node/service "$P" 's/distinct_credentials = GREATEST(h.distinct_credentials, EXCLUDED.distinct_credentials)/distinct_credentials = h.distinct_credentials + EXCLUDED.distinct_credentials/'
run panel-creds-over-count panel internal/module/node/service/defense.go ./internal/module/node/service "$P" 's/min(b.DistinctCredentials, uint32(cnt), defenseMaxCredentials)/min(b.DistinctCredentials, defenseMaxCredentials)/'
run panel-infra-flag-overwritten panel internal/module/node/repo/defense.go ./internal/module/node/service "$P" 's/infrastructure       = h.infrastructure OR EXCLUDED.infrastructure/infrastructure       = EXCLUDED.infrastructure/'
run panel-merge-infra-lost panel internal/module/node/service/defense.go ./internal/module/node/service "$P" 's/row.Infrastructure = row.Infrastructure || b.Infrastructure/row.Infrastructure = b.Infrastructure/'
run panel-merge-creds-last panel internal/module/node/service/defense.go ./internal/module/node/service "$P" 's/row.DistinctCredentials = max(row.DistinctCredentials, creds)/row.DistinctCredentials = creds/'
run panel-wire-drops-detail panel internal/module/node/wire/convert.go ./internal/module/node/grpc 'TestSessionDefense' 's/Detail: int(b.GetDetail()), //'
run panel-wire-drops-creds panel internal/module/node/wire/convert.go ./internal/module/node/grpc 'TestSessionDefense' 's/DistinctCredentials: b.GetDistinctCredentials(), //'
run panel-wire-drops-infra panel internal/module/node/wire/convert.go ./internal/module/node/grpc 'TestSessionDefense' 's/Infrastructure: b.GetInfrastructure(),//'
# 按天汇总（RollupDefenseDaily）
D='TestRollupDefenseDaily'
run panel-daily-auth-over-infra panel internal/module/node/repo/defense.go ./internal/module/node/service "$D" "s/CASE WHEN bool_or(infrastructure) THEN 'infrastructure'/CASE WHEN bool_or(authenticated) THEN 'authenticated' WHEN bool_or(infrastructure) THEN 'infrastructure'/"
run panel-daily-auth-and panel internal/module/node/repo/defense.go ./internal/module/node/service "$D" "s/WHEN bool_or(authenticated) THEN 'authenticated'\$/WHEN bool_and(authenticated) THEN 'authenticated'/"
run panel-daily-no-day-trunc panel internal/module/node/repo/defense.go ./internal/module/node/service "$D" "s/WHERE hour_start >= date_trunc('day', ?::timestamptz AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' AND/WHERE hour_start >= ?::timestamptz AND/"
run panel-daily-no-upper panel internal/module/node/repo/defense.go ./internal/module/node/service "$D" "s/ AT TIME ZONE 'UTC' AND hour_start < ?\$/ AT TIME ZONE 'UTC' AND hour_start < ?::timestamptz - interval '3 hours'/"
run panel-daily-always-rewrite panel internal/module/node/repo/defense.go ./internal/module/node/service "$D" 's/ WHERE d.event_count IS DISTINCT FROM EXCLUDED.event_count OR d.source_count IS DISTINCT FROM EXCLUDED.source_count//'
run panel-daily-count-events-not-sources panel internal/module/node/repo/defense.go ./internal/module/node/service "$D" 's/SELECT day, server_id, role, sum(events)::bigint, count(\*)::bigint/SELECT day, server_id, role, sum(events)::bigint, sum(events)::bigint/'
run panel-daily-window-today-only panel internal/module/node/service/retention.go ./internal/module/node/service "$D" 's/now.AddDate(0, 0, -1), now.Add(time.Hour)/now, now.Add(time.Hour)/'
run panel-grpc-drops-defense panel internal/module/node/wire/driver.go ./internal/module/node/grpc 'TestSessionDefense' 's/sess.HandleDefense(ctx, DefenseFromProto(body.DefenseReport))/_ = body/'
run panel-feature-not-offered panel internal/module/node/service/session.go ./internal/module/node/grpc 'TestSessionDefense' 's/FeatureUpgradeV1, FeatureDefenseV1}/FeatureUpgradeV1}/'
echo "survivors/bad=$survived"
