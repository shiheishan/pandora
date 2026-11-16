package service

import (
	"context"
	"encoding/json"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/aegispanel/aegis/internal/module/security/model"
	"github.com/aegispanel/aegis/internal/pkg/ipintel"
	plog "github.com/aegispanel/aegis/internal/pkg/log"
)

// 后台作业：定时重算账号行为判定、汇总每日拉取。都只读订阅拉取日志，只写 guard 自己的表。

const (
	behaviorEvery   = 10 * time.Minute
	pullDailyEvery  = time.Hour
	behaviorMaxRows = 300000
	// 每日汇总第一次跑时往回补多少天（拉取日志只留 31 天）；之后每次重算最近两天
	pullDailyBackfill = 31
	pullDailyRecent   = 2
	// 超过这么久没被重新命中的规则命中与判定视为过期（账号不再拉取了），清掉
	staleAfter = behaviorWindow
)

// beijing 是汇总用的「一天」：北京时间。
var beijing = time.FixedZone("CST", 8*3600)

// RunBehavior 重算一轮账号行为判定。
func (s *Service) RunBehavior(ctx context.Context) error {
	if s.behavior == nil {
		return nil
	}
	now := s.clock()
	rows, err := s.behavior.FetchRows(ctx, now.Add(-behaviorWindow), behaviorMaxRows)
	if err != nil {
		return err
	}
	facts, err := s.behavior.AccountFacts(ctx, now.Add(-behaviorWindow))
	if err != nil {
		return err
	}
	factOf := make(map[uuid.UUID]AccountFact, len(facts))
	for _, f := range facts {
		factOf[f.UserID] = f
	}

	classOf := map[string]ipintel.Class{}
	classify := func(ip string) ipintel.Class {
		if c, ok := classOf[ip]; ok {
			return c
		}
		var c ipintel.Class
		if addr, err := netip.ParseAddr(ip); err == nil && s.class != nil {
			c = s.class.ClassifySource(ctx, addr)
		}
		classOf[ip] = c
		return c
	}
	byUser := map[uuid.UUID]*acctInput{}
	ipUsers := map[string]map[uuid.UUID]struct{}{}
	for _, r := range rows {
		if r.UserID == nil || r.IP == "" || SourceQuality(r.IP) == "loopback" {
			continue
		}
		a := byUser[*r.UserID]
		if a == nil {
			f, ok := factOf[*r.UserID]
			a = &acctInput{id: *r.UserID, fact: f, hasFt: ok}
			byUser[*r.UserID] = a
		}
		a.obs = append(a.obs, obs{
			at: r.At, ip: r.IP, ua: r.UserAgent, family: r.Family,
			ok: r.Result == "ok" || r.Result == "expired", class: classify(r.IP),
		})
		m := ipUsers[r.IP]
		if m == nil {
			m = map[uuid.UUID]struct{}{}
			ipUsers[r.IP] = m
		}
		m[*r.UserID] = struct{}{}
	}
	shared := make(map[string]int, len(ipUsers))
	for ip, m := range ipUsers {
		shared[ip] = len(m)
	}

	// 节点侧事实读不到就整轮放弃（下一轮重试）：带着缺失的节点数据去重算，会把已有的节点类命中当成过期清掉
	var nodeFacts map[uuid.UUID]NodeRuleFact
	if s.node != nil {
		if nodeFacts, err = s.node.RuleFacts(ctx); err != nil {
			return err
		}
	}

	// 登录来源与付费状态读不到同样整轮放弃重试
	entry, err := s.entryHits(ctx, now, factOf, byUser)
	if err != nil {
		return err
	}

	evaluated := make([]uuid.UUID, 0, len(byUser))
	var hitRows []model.RuleHit
	var verdicts []model.Verdict
	record := func(id uuid.UUID, hits []Hit) {
		if len(hits) == 0 {
			return
		}
		for _, h := range hits {
			ev, _ := json.Marshal(h.Evidence)
			hitRows = append(hitRows, model.RuleHit{UserID: id, RuleCode: h.Code, Score: h.Score, Evidence: string(ev), FirstSeen: now, LastSeen: now})
		}
		if j := judge(hits); j.Verdict != "" {
			verdicts = append(verdicts, model.Verdict{UserID: id, Verdict: j.Verdict, Score: j.Score, Rules: j.Rules, Strong: j.Strong, UpdatedAt: now})
		}
	}
	for id, a := range byUser {
		evaluated = append(evaluated, id)
		record(id, append(append(evalAccount(*a, shared, now), evalNode(nodeFacts[id])...), entry[id]...))
	}
	// 只有节点侧事实、近 7 天没拉过订阅的账号
	for id, f := range nodeFacts {
		if _, ok := byUser[id]; ok {
			continue
		}
		evaluated = append(evaluated, id)
		record(id, append(evalNode(f), entry[id]...))
	}
	// 既没拉过订阅、节点上也没有事实，只有登录来源命中的账号
	for id, hits := range entry {
		if _, ok := byUser[id]; ok {
			continue
		}
		if _, ok := nodeFacts[id]; ok {
			continue
		}
		evaluated = append(evaluated, id)
		record(id, hits)
	}
	if err := s.repo.ReplaceRuleHits(ctx, evaluated, hitRows, verdicts); err != nil {
		return err
	}
	return s.repo.PurgeStaleBehavior(ctx, now.Add(-staleAfter))
}

// RunPullDaily 汇总每日拉取：第一次往回补整个日志保留期，之后每次重算最近两天（含今天）。
func (s *Service) RunPullDaily(ctx context.Context) error {
	if s.behavior == nil {
		return nil
	}
	now := s.clock().In(beijing)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, beijing)
	back := pullDailyRecent - 1
	if latest, err := s.repo.LatestPullDay(ctx); err != nil {
		return err
	} else if latest.IsZero() {
		back = pullDailyBackfill
	}
	from := today.AddDate(0, 0, -back)
	rows, err := s.behavior.FetchDaily(ctx, from, now.Add(time.Minute))
	if err != nil {
		return err
	}
	out := make([]model.PullDaily, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.PullDaily{UserID: r.UserID, Day: r.Day, Pulls: r.Pulls, Failures: r.Failures, IPs: r.IPs})
	}
	return s.repo.UpsertPullDaily(ctx, out)
}

// runJob 在后台循环里按节奏调用两个作业；失败只记警告，下一轮再来。
func (s *Service) runJob(ctx context.Context, name string, f func(context.Context) error) {
	if err := f(ctx); err != nil {
		plog.From(ctx).Warn("防御后台作业失败", zap.String("job", name), zap.Error(err))
	}
}
