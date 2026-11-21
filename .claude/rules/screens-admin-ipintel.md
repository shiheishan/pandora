---
paths:
  - "panel/frontend/src/admin/screens/ipintel/**"
  - "panel/frontend/dev/mock/admin/defense-ipintel.ts"
---

# 后台 · 安全 › IP 情报页

- 页签「IP 情报」（`/security/intel`）只读：`queries.ts` 两个查询 1 分钟轮询；schema 照 `security/handler/ip_intel.go` 的 DTO，假后端 `defense-ipintel.ts` 同形，守卫 `tests/mock-admin-defense-ipintel.test.ts`。
- 图与档案联动：点原因条、来源类型筛选档案；状态页签计数随筛选变。档案点一行开 `SourceDrawer`（右侧抽屉），溯源画像从抽屉底部按钮进（`traceQuery`），不再整行直接跳转。
- 归属单位纯真为主、补漏标出处（`owner_from`）；国内机房策略网段不进档案，只在原因占比单列。页面只展示，不改防御判定。
- 图表区是六列网格（`.charts`，用 `nth-child` 定列宽，DOM 顺序不能乱）：第一行「每天新增封禁」与排行卡各占三列，第二行「为什么被封」「设定封多久」「来源是什么网络」各占两列（用户 11-21 定：排行占原来「为什么被封」的右上位置，它下移成三联）；窄于 1200 时第二行变成原因、时长各半 + 来源网络整行，窄于 960 全部单列。排行列表 `.rank` 限高 360px、超出在卡片内滚动，免得十行把左边趋势图撑出空白。
- 排行卡「最常被拦的来源」（`TopCard.tsx`，接口 `GET v1/node-defense/ip-intel/top?days=7|30`，`service/ip_intel_top.go`）：窗口跟随顶部 7/30 天，两张榜各前 10，前端切口径不再请求。「被封次数」按 `node_defense_rules` 的前缀计，「命中事件数」按 `node_defense_hourly` 的单个来源计（不含已认证与基础设施来源）；每个来源再一次查询补事件、被限速（`throttled`：事件等级 ≥L2 且不是仅观察，节点本地等级最高到 L3，L4 只来自面板规则）、服务器数、最近出现与「正被封」（封禁前缀覆盖到它的都算）。点一行：被封过的（IPv6 单地址 /128 除外）清掉其余筛选、在档案里搜它；没封过的去溯源。事件榜里常有没封过的来源，是有意显示的。
- 关键数里的「规则已丢弃」读 `node_defense_status.rule_drops` / `would_rule_drop` 各服务器之和（`IPIntelRuleDrops`），是节点自开机起的累计、不随 7/30 天变；不要再用小时汇总的 `max_level >= 4` 算丢弃（节点本地等级到不了 L4，永远是 0）。L4 在 monitor 档位时只有「本来会丢」。
- 档案固定回看 90 天、上限 5000 个前缀（`truncated` 时提示），不随顶部 7/30 天切换。
- 文案、时长、图形几何在 `logic.ts`（纯函数，配单测）；时间的「N 分钟前」用 `agoText(relativeTime(…))`，`relativeTime` 本身不带「前」。
