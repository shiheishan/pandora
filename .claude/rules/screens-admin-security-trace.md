---
paths:
  - "panel/frontend/src/admin/screens/security/TraceTab*"
  - "panel/frontend/src/admin/screens/security/trace*"
---

# 后台 · 安全：溯源总览

- 溯源总览（`TraceTab.tsx`，数据层 `trace.ts`，10-20）：
  - 初始排行取地址 `view`（`ips` / `subscribers` / `accounts` / `clients`，其余落 `ips`），之后切换只是组件状态、不回写地址。
  - 客户端排行（`clients`，11-10 第 3 批）：两张表「按客户端」「按返回结果」（次数带占比、失败、来源 IP、账号），中文名在 `trace.ts` 的 `clientFamilyLabel` / `fetchResultLabel`；选 30 天时不发请求，显示「客户端排行最多看 7 天」。假后端 `security-trace.ts` 的 `buildClients` 由拉取日志现算，两张表的次数之和都等于概览的拉取次数（`tests/mock-admin-security-trace.test.ts`）。
  - 客户端排行多一张「按订阅类型」（分销 / 零售，`subKindLabel`）。操作排行（`actions`，`ActionRanking`）：「按操作类型」合计表与「操作最多的来源」表（各类次数、合计、账号数，IP 同样打码 + 「显示」）；支付按下单真实 IP，挂不上的数在表下注脚里写「无真实来源」。假后端没有订单号与分销标记：支付全算「挂不上」、订阅类型全算零售。
  - 「加入名单」：IP 访问排行与操作排行的每个 IP 行在「显示」旁有「加入名单」（`TraceRuleDialog.tsx`），弹框选动作（拦截 / 放行，缺省拦截）、范围、有效期（缺省 7 天）、备注、原因，`POST v1/trace/rules` 只带「显示」令牌，不用先显示；成功后该行变「已在名单」（本页状态）并作废名单页缓存。本机与内网地址拦截回 422 `fields.action`。假后端路由在 `dev/mock/admin/guard.ts`（要用名单数组），守卫在 `tests/mock-admin-security-trace.test.ts`。
  - 时间窗 24h / 7d / 30d（`Segmented`，24h 不带 `window` 参数）；选 30d 时提示拉取日志只保留 31 天。概览与 IP 排行是同一个请求（`/v1/trace/ips`），订阅、账号两张排行只在切到时才发请求；都不在 SSE 里、不轮询，换窗口保留上一份数据（`placeholderData`）；整窗聚合较重，`staleTime` 5 分钟、关掉 `refetchOnWindowFocus`，工具条上手动「刷新」（`useRefreshTrace` 作废 `TRACE_KEY` 整组）。「失败」= 拉取结果不是 ok，含到期提示与被限流（页面说明里写明）。
  - IP 默认打码（后端给 `ip_masked` 与 `token`），点「显示」调 `/v1/trace/reveal`，每次都写审计，所以结果不进 react-query 缓存，只放组件状态；关联账号在单元格里展开，链接 `/users/list/<id>`，已注销显示 `traceUserLabel`（与 `userLabel` 同口径）。
  - 账号排行手机上只留「账号」「与他人共用 IP」两列，关联 IP 与登录次数挪到账号下一行（`m-only`；四列时账号列只剩一个字宽）。
  - 排序都是降序、由后端排（`SUB_SORTS` / `ACC_SORTS`，列 key 与 sort 值一致）；订阅排行的「地区数」只在本页内排（`sortByRegions`）。
  - schema 与 `identity/handler/trace.go` 的 DTO 逐键一致、全部必有；假后端在 `dev/mock/admin/security-trace.ts`，由审计行与拉取日志现算（与访问日志、审计页对得上，口径与不同处见 frontend-mock），校验文案与 Go 相同。

> 从 `screens-admin-security.md` 拆出，按路径单独加载，文字未改。
