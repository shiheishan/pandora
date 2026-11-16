---
paths:
  - "pdnd/kernel/defense_rules*"
  - "pdnd/kernel/defense_grey*"
  - "pdnd/kernel/defense_panel*"
---

# NativeCore 节点侧防御：面板规则执行与灰名单

- 面板规则执行点 `defense_rules.go`（面板下发的 L4/L5 封禁规则；规则包格式、前缀树、验签在共享模块 `nodeapi/defrules`，节点和面板共用）：规则是数据，节点只验证和执行，从不自己决定封谁。**入口只有 `applyPanelRules`**（节点 `onDefenseRules` 经 `core.DefenseRuleController` 调进来）：公钥第一次收到就钉住，之后只认这把；验签、SHA-256、`Decode` 严格解码任何一步失败都保留旧规则表并计数 `rules_rejected`；**熔断**（`defrules.AuthBreaker`，数据来自 `goodSourceList`）：新包里命中最近认证来源的数量 ×200 超过这些来源的总数就整包拒收（`breaker_trips`），所以面板被攻破或配置错误也封不掉真用户。通过后原子替换整张表（`atomic.Pointer`），到期的规则查询时视为不存在，没有任何失败路径会变成「封」。**执行点只有 accept 循环里一处**：`if denyBySourceRules(conn) { _ = conn.Close(); continue }`，在握手之前；`neverBlocked`（已认证来源、回环 / 私网 / 链路本地 / 组播 / 未指定地址、配置 `never_block` 最多 256 条）和 UDP 永不丢；各级 L4 / L5 沿用 `defense.json` 的 off / monitor / enforce，`defrules.ReasonObserve` 位让单条规则只观察；同一前缀的规则取最高级别，同级时执行规则压过只观察规则（`ruleOutranks`）。执行点 0 分配（`TestDenyBySourceRulesAllocations`）。统计 `ruleStats` 随防御上报带回面板（`rules_seq / rules_active / rules_rejected / breaker_trips / rule_drops / would_rule_drop`）。守卫：`defense_rules_test.go`、`node/defense_rules_test.go`；变异检查 `docs/node-defense/mutate-pdndrules.sh`（57 个）与 `mutate-defrules.sh`（46 个），改这条链路前后都要重跑，不得有 SURVIVED。
- 面板规则执行点 `defense_rules.go`（面板下发的 L4/L5 封禁规则；规则包格式、前缀树、验签在共享模块 `nodeapi/defrules`，节点和面板共用）：规则是数据，节点只验证和执行，从不自己决定封谁。**入口只有 `applyPanelRules`**（节点 `onDefenseRules` 经 `core.DefenseRuleController` 调进来）：公钥第一次收到就钉住，之后只认这把；验签、SHA-256、`Decode` 严格解码任何一步失败都保留旧规则表并计数 `rules_rejected`；**熔断**（`defrules.AuthBreaker`，数据来自 `goodSourceList`）：新包里命中最近认证来源的数量 ×200 超过这些来源的总数就整包拒收（`breaker_trips`），所以面板被攻破或配置错误也封不掉真用户。通过后原子替换整张表（`atomic.Pointer`），到期的规则查询时视为不存在，没有任何失败路径会变成「封」。**执行点只有 accept 循环里一处**：`if denyBySourceRules(conn) { _ = conn.Close(); continue }`，在握手之前；`neverBlocked`（已认证来源、回环 / 私网 / 链路本地 / 组播 / 未指定地址、配置 `never_block` 最多 256 条）和 UDP 永不丢；各级 L4 / L5 沿用 `defense.json` 的 off / monitor / enforce，`defrules.ReasonObserve` 位让单条规则只观察；同一前缀的规则取最高级别，同级时执行规则压过只观察规则（`ruleOutranks`）。执行点 0 分配（`TestDenyBySourceRulesAllocations`）。统计 `ruleStats` 随防御上报带回面板（`rules_seq / rules_active / rules_rejected / breaker_trips / rule_drops / would_rule_drop`）。守卫：`defense_rules_test.go`、`node/defense_rules_test.go`；变异检查 `docs/node-defense/mutate-pdndrules.sh`（58 个）与 `mutate-defrules.sh`（46 个），改这条链路前后都要重跑，不得有 SURVIVED。

## 灰名单规则的节点执行（DEF-602，`kernel/defense_grey.go`、`nodeapi/defrules` 的 Grey 操作）
- `defrules.Table` 把灰名单（级别 2 / 3）与丢弃规则（级别 4 / 5）分开存、分开查：`Current()` 只含丢弃规则，`Grey()` 只含灰名单；`Entries()`（给内核层）与熔断都只看丢弃规则。更长前缀的灰名单条目不能遮住更短前缀的丢弃规则，灰名单永远进不了内核丢弃集合。
- `denyBySourceRules` 先查丢弃规则（命中且该级为 enforce 才丢），放行后再 `greylistBySourceRules`：多个面板的表取最高级（同级时真处置压过只观察），守卫关着 / 熄火、该级 off、never-block 都不动；带 `ReasonObserve` 只计 `wouldGrey`；否则 `seedFloor` 把来源分数抬到该级门槛（`sourceDegradeFails` / `sourceTarpitScore`），**只抬不降、不累加**，认证成功过的来源不动，并记 `peak` 让最短停留期生效。之后的限制全部走已有的 L2 / L3 逻辑（只限制未认证连接、半衰期回落），灰名单自己不丢连接。
- `seedFloor` 自带 `recover`，守卫自己出 panic 时放行并计入熄火阈值；没命中的热路径零分配（`TestGreylistLookupAllocatesNothing`）。计数 `greyApplied` / `wouldGrey`（测试经 `defense_helpers_test.go` 的 `GreyStatsNow()` 读）。
- 规则包里有 Grey 操作时旧版节点整包拒收（见 module-node.md「外部情报灰名单」的发布顺序）。变异检查 `docs/node-defense/mutate-greylist.sh` 不得有 SURVIVED。

> 从 `pdnd-kernel-defense.md` 拆出，按路径单独加载，文字未改。
