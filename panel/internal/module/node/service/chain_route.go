package service

// 链式组选路由组（迁移 00180，2026-12-01 用户定「只换命中的」）：组的路由开关打开时，入口节点文档里
//   - 路由组的出站改名 cr-<原名> 后接在出站末尾（规则与出站组成员里引用到的同步改名），不与入口已有出站同名；
//   - 路由组每条启用规则复制一份，matcher 加 chain_code = 本组全部成员编号（节点端同一条规则各条件是「且」），
//     排在链式兜底规则（chain_code → 落地）前面：命中走路由组的出站，没命中照旧去落地；
//   - 规则里的 geoip / geosite 照常改写成 rule_set 引用并并进 rule_sets。
// 注入后的文档过不了这台服务器的能力门（如节点端不支持规则集、出站组）或引用了入口上不存在的出站时，
// 不注入、照旧原链式，并把原因记进 notes 给后台看——不能因为选了路由组让入口节点整个停掉。
// 普通节点绑路由组仍走 nodeRoutingLayers / mergeRouting，与这里无关。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/node/model"
	"github.com/aegispanel/aegis/internal/module/node/repo"
)

// chainRouteTagPrefix 是路由组出站在入口文档里的改名前缀。
const chainRouteTagPrefix = "cr-"

// chainRouteGroup 是一个路由组的出站与已启用规则（按 sort_order / priority 排好）。
type chainRouteGroup struct {
	outbounds []model.NodeOutbound
	routes    []model.NodeRoute
}

// chainRouteEnv 是给入口文档注入路由组要用的东西：组数据、规则集解析、这台服务器的能力门。
type chainRouteEnv struct {
	groups  map[uuid.UUID]chainRouteGroup
	resolve ruleSetResolver
	gate    func(NodeConfigDoc) string
}

// chainRouteGroups 读这些入口用到的路由组（只读开关打开的组；没有时不查库）。
func (s *Service) chainRouteGroups(ctx context.Context, entries map[uuid.UUID][]repo.ChainEntryRow) (map[uuid.UUID]chainRouteGroup, error) {
	var ids []uuid.UUID
	for _, rows := range entries {
		if len(rows) > 0 && rows[0].RouteGroupID != nil && !slices.Contains(ids, *rows[0].RouteGroupID) {
			ids = append(ids, *rows[0].RouteGroupID)
		}
	}
	out := map[uuid.UUID]chainRouteGroup{}
	if len(ids) == 0 {
		return out, nil
	}
	outs, routes, err := s.repo.RouteGroupsEnabledRouting(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		out[id] = chainRouteGroup{}
	}
	for _, o := range outs {
		g := out[*o.GroupID]
		g.outbounds = append(g.outbounds, o)
		out[*o.GroupID] = g
	}
	for _, r := range routes {
		g := out[*r.GroupID]
		g.routes = append(g.routes, r)
		out[*r.GroupID] = g
	}
	return out, nil
}

// chainRouteSections 把路由组翻成要注入的出站与规则。existing 是入口文档（含链式出站）已有的出站名；
// 规则引用的出站既不是本组的、也不在 existing 里时返回错误（节点端会整份拒收）。
func chainRouteSections(g chainRouteGroup, codes []int, existing map[string]bool, resolve ruleSetResolver) (outs, routes []any, used map[string]RuleSetData, err error) {
	rename := make(map[string]string, len(g.outbounds))
	for _, o := range g.outbounds {
		rename[o.Tag] = chainRouteTagPrefix + o.Tag
		if existing[rename[o.Tag]] {
			return nil, nil, nil, fmt.Errorf("入口节点已有出站 %s，与路由组出站改名后的名字相同", rename[o.Tag])
		}
	}
	ref := func(tag string) (string, error) {
		if t, ok := rename[tag]; ok {
			return t, nil
		}
		if tag == "direct" || tag == "block" || existing[tag] {
			return tag, nil
		}
		return "", fmt.Errorf("路由组引用的出站 %s 在入口节点上不存在", tag)
	}
	for _, o := range g.outbounds {
		var settings map[string]any
		if err := json.Unmarshal([]byte(o.Settings), &settings); err != nil {
			return nil, nil, nil, fmt.Errorf("路由组出站 %s 的 settings 解码失败: %w", o.Tag, err)
		}
		if o.Type == outboundGroupType {
			members, _ := settings["members"].([]any)
			for i, m := range members {
				if tag, ok := m.(string); ok {
					if members[i], err = ref(tag); err != nil {
						return nil, nil, nil, err
					}
				}
			}
		}
		outs = append(outs, map[string]any{"tag": rename[o.Tag], "type": o.Type, "settings": settings})
	}
	used = map[string]RuleSetData{}
	codeList := make([]any, len(codes))
	for i, c := range codes {
		codeList[i] = c
	}
	for _, r := range g.routes {
		var matcher map[string]any
		if err := json.Unmarshal([]byte(r.Matcher), &matcher); err != nil || matcher == nil {
			return nil, nil, nil, fmt.Errorf("路由组规则的 matcher 不是对象")
		}
		matcher["chain_code"] = codeList
		if err := rewriteRuleSetMatchers(matcher, resolve, used); err != nil {
			return nil, nil, nil, err
		}
		target, err := ref(r.OutboundTag)
		if err != nil {
			return nil, nil, nil, err
		}
		item := map[string]any{"outbound": target, "matcher": matcher}
		if r.AuditID != nil && *r.AuditID > 0 {
			item["audit"] = *r.AuditID
		}
		routes = append(routes, item)
	}
	return outs, routes, used, nil
}

// docOutboundTags 取文档 outbounds 里的出站名。
func docOutboundTags(cfg map[string]json.RawMessage) map[string]bool {
	var list []struct {
		Tag string `json:"tag"`
	}
	_ = json.Unmarshal(cfg["outbounds"], &list)
	out := make(map[string]bool, len(list))
	for _, o := range list {
		out[o.Tag] = true
	}
	return out
}

// mergeDocRuleSets 把注入规则用到的规则集并进文档的 rule_sets 与 RuleSets（按摘要去重、排序）。
func mergeDocRuleSets(cfg map[string]json.RawMessage, doc *NodeConfigDoc, used map[string]RuleSetData) error {
	if len(used) == 0 {
		return nil
	}
	refs := map[string]any{}
	if raw, ok := cfg["rule_sets"]; ok {
		if err := json.Unmarshal(raw, &refs); err != nil {
			return fmt.Errorf("文档的 rule_sets 不是对象: %w", err)
		}
	}
	newRefs, list := docRuleSets(used)
	for k, v := range newRefs {
		refs[k] = v
	}
	for _, d := range list {
		if !slices.ContainsFunc(doc.RuleSets, func(x RuleSetData) bool { return x.SHA256 == d.SHA256 }) {
			doc.RuleSets = append(doc.RuleSets, d)
		}
	}
	slices.SortFunc(doc.RuleSets, func(a, b RuleSetData) int {
		switch {
		case a.SHA256 < b.SHA256:
			return -1
		case a.SHA256 > b.SHA256:
			return 1
		}
		return 0
	})
	b, err := json.Marshal(refs)
	if err != nil {
		return err
	}
	cfg["rule_sets"] = b
	return nil
}

// chainRouteNotePrefix 是路由没生效时后台原因的前缀。
const chainRouteNotePrefix = "路由组没有生效，入口照旧走原链式："

// chainRouteNote 把注入失败的原因写成后台文案；规则集还在后台算时给专门的说法。
func chainRouteNote(err error) string {
	if errors.Is(err, errRuleSetPending) {
		return chainRouteNotePrefix + "geoip 网段还在后台计算，算好后自动生效"
	}
	return chainRouteNotePrefix + err.Error()
}

// applyChainRoutePatch 把改组输入里的路由组与开关写进 upd：选的组要存在（锁住，防同时删除），开关打开时必须选了组。
func (s *Service) applyChainRoutePatch(ctx context.Context, upd *model.ChainGroup, in ChainGroupPatch) error {
	if in.RouteGroup.Set {
		if v := in.RouteGroup.Value; v != nil {
			if err := s.repo.LockRouteGroups(ctx, []uuid.UUID{*v}); err != nil {
				return err
			}
			ids, err := s.repo.ExistingRouteGroupIDs(ctx, []uuid.UUID{*v})
			if err != nil {
				return err
			}
			if len(ids) == 0 {
				return inventoryInvalid("route_group_id", "路由组不存在")
			}
		}
		upd.RouteGroupID = in.RouteGroup.Value
	}
	if in.RouteEnabled != nil {
		upd.RouteEnabled = *in.RouteEnabled
	}
	if upd.RouteEnabled && upd.RouteGroupID == nil {
		return inventoryInvalid("route_enabled", "先选路由组再打开")
	}
	return nil
}

// fillChainRouteNotes 给开关开着的组填「为什么没生效」：按入口所在服务器现算一遍配置文档（与下发同一条路径）。
// 没有开着的组时不查库。
func (s *Service) fillChainRouteNotes(ctx context.Context, groups []ChainGroup) error {
	var entries []uuid.UUID
	for _, g := range groups {
		if g.Enabled && g.RouteEnabled && g.RouteGroupID != nil {
			entries = append(entries, g.EntryNodeID)
		}
	}
	if len(entries) == 0 {
		return nil
	}
	servers, err := s.repo.EntryServerIDs(ctx, entries)
	if err != nil {
		return err
	}
	serverIDs := make([]uuid.UUID, 0, len(servers))
	for _, sid := range servers {
		serverIDs = append(serverIDs, sid)
	}
	_, skips, notes, err := s.serverConfigsBuild(ctx, serverIDs)
	if err != nil {
		return err
	}
	for i := range groups {
		g := &groups[i]
		if !g.Enabled || !g.RouteEnabled || g.RouteGroupID == nil {
			continue
		}
		if sk, ok := skips[g.EntryNodeID]; ok {
			g.RouteNote = "入口节点的配置没有下发：" + sk.Reason
			continue
		}
		g.RouteNote = notes[g.EntryNodeID]
	}
	return nil
}

// markChainRouteUsers 在路由组的出站、规则变了或组被删时调：有链式组开着路由用这个组，就推配置纪元（入口文档跟着变）。
// 删组要在删之前调（外键会把引用置空）。
func (s *Service) markChainRouteUsers(ctx context.Context, routeGroupID uuid.UUID) error {
	n, err := s.repo.ChainGroupsRoutingVia(ctx, routeGroupID)
	if err != nil {
		return err
	}
	if n > 0 {
		s.MarkConfigChanged(ctx)
	}
	return nil
}
