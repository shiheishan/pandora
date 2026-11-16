---
paths:
  - "panel/frontend/src/admin/screens/defense/**"
  - "panel/frontend/src/admin/screens/guard/**"
---

# 后台 · 防御模块页面

> 页面通用约定在 `screens-admin.md`。

- 「防御」模块（`defense`，网络分组；原叫「节点防御」，2026-11-03 起合成防御中心，计划见 `docs/defense-integration-plan.md`）：页签 订阅防御（默认，`guard/SubscriptionTab.tsx`：模式横幅、统计、趋势柱、命中原因、最近命中的请求）/ 名单（`guard/ListsTab.tsx`：IP 或网段、UA 关键词、订阅令牌的拦截与放行，多行批量加，令牌只显示哈希前 12 位）/ 防御设置（`guard/GuardSettingsTab.tsx`：只记录或拦截，切拦截要确认；每分钟上限）；后面四个 节点总览 / 节点开关 / 节点规则 / 节点豁免 是原来节点端扫描器防御的四页，键与地址不变。网站防御页签等 P4 做好再加。
- 防御设置页里两个「按来源网络」开关（机房与云厂商、公开的扫描器）与订阅防御事件表的行菜单（把这个 IP 加入拦截 / 放行名单，一键写进名单）：2026-11-03 加，后端见 `panel-http.md` 防御中心。
- 防御页写操作必填原因（2026-11-07，对应后端 `panel-http.md` 防御中心加固批）：「防御设置」保存条里有「修改原因」输入（`reason` state，`settingsBody(form, reason)`），添加名单弹窗有「修改原因」，删除名单是带原因输入的 `Modal`（`api.delete(…, { body: { reason } })`）；校验统一用 `logic.ts` 的 `reasonProblem`（空或超 200 字），后端 422 的 `fields.reason` 标在同一个输入下。添加名单弹窗写明网段不能太宽、拦截不能包含自己的来源地址（IPv4 不比 /16 宽，IPv6 不比 /32 宽）。假后端 `guard.ts` 同步（缺原因 422、过宽网段 422，审计带 reason）。
- 防御模块页签（2026-11-03 起，`modules.ts`）：订阅防御 / 网站防御（同一个 `ScopeView`，按范围各算各的统计与事件）/ 名单 / IP 归属（`GeoTab`）/ 防御设置（一页五张卡：处置方式、订阅防御、风险评分、网站防御、告警，一个「保存全部设置」，数字用字符串编辑、`logic.ts` 的 `settingsProblems` 与后端同文案）/ 节点总览 / 节点开关 / 节点规则 / 节点豁免。`settingsBody` 的键与后端 DTO 一一对应，`logic.test.ts` 核对。审计动作 `guard.*` 的中文名在 `security/logic.ts` 的 `ACTION_NAMES`。
- 防御设置的「网站防御」卡多一项「命中后先要求人机验证，不直接拦」（`site_challenge`）；事件与统计多一种结果 `challenged`（「要求先验证」，计入命中与「已处置」）。注册防护的人机验证多「触发方式」（每次都验证 / 只在异常来源上验证，`captcha_mode`）：后者要同时在防御设置里打开挑战才有效。假后端 `guard.ts`、`signup-settings.ts` 同步。
- 防御设置「网站防御」卡再多一项「用户登录与使用面板只接受 IPv4」（`site_require_ipv4`），假后端 `guard.ts` 同步。
- 防御页新增三个页签（2026-11-03）：行为判定（`guard/BehaviorTab.tsx`）、案件（`CasesTab.tsx`，快照对比、停用/恢复）、溯源（`TraceTab.tsx`：搜索 + 水印查人；画像抽屉 `ProfileDrawer.tsx` 里 IP 与账号互相跳转）；防御设置多猜链接、订阅水印两项与「配置模拟」卡（`SimulateCard.tsx`，用未保存的表单重放）。面板自己的防御页顶上有待处理条（`AttentionBar`），侧栏「防御」徽标与页签数字来自 `GET guard/attention`（`behaviorLogic.ts` 的 `guardBadges`，行为判定 = 建议封禁，案件 = 处理中案件；2026-11-12 起「关注」不进任何角标，只在悬停说明里写「另有关注 N 个，不计入」，只有关注时不画角标）。假后端 `dev/mock/admin/guard-behavior.ts`。
