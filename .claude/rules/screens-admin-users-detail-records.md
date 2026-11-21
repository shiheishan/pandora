---
paths:
  - "panel/frontend/src/admin/screens/users/LegacyOrdersTab*"
  - "panel/frontend/src/admin/screens/users/TimelineTab*"
  - "panel/frontend/src/admin/screens/users/ReferralTab*"
  - "panel/frontend/src/admin/screens/users/RiskTab*"
  - "panel/frontend/src/admin/screens/users/TrafficTab*"
  - "panel/frontend/src/admin/screens/users/referral*"
  - "panel/frontend/src/admin/screens/users/timeline*"
  - "panel/frontend/src/admin/screens/users/traffic*"
---

# 后台 · 用户详情：历史订单、操作记录、邀请与佣金、风控、流量

- 用户详情的页签有：资料、订阅与设备、流量、订单与余额、历史订单、邀请与佣金、操作记录、风控、独立节点、节点访问（节点访问 11-05 加，见 `module-access.md`；`DetailTab` / `isDetailTab` 与页签清单在 `detail.ts`，`visibleDetailTabs` 决定显示哪些）。「历史订单」（2026-11-11，`LegacyOrdersTab.tsx`、`Legacy.module.css`，只读）列这个人从旧站迁入的订单（`GET v1/legacy-orders?user_id=`，`api.ts` 的 `useUserLegacyOrders`，每页 20，5 分钟不重取、不挂实时事件）：订单号 / 内容（类型 + 套餐 · 周期）/ 金额（下面一项一行写优惠、手续费、余额抵扣）/ 状态与支付方式 / 下单与付款时间，表格 `fixedLayout`、格内不折行；手机只留订单号与金额两列。页签只给有这类订单的人显示（详情页先读第一页的 total，同一个查询键，页签里不再多发），地址停在 `/legacy`（或工单抽屉 `?u=legacy`）时照样显示、空了写「没有迁入的历史订单」。schema 与类型、状态、周期的叫法和订单页「迁移前订单」共用 `billing/legacy.ts`（纯 zod 与纯函数，`legacy.test.ts`）。「操作记录」（`TimelineTab.tsx`、纯函数 `timeline.ts`、假后端 `dev/mock/admin/users-timeline.ts`）读 `GET v1/users/:id/timeline`（audit 模块，与审计列表同形）：本人做的加管理员对该账号做的，6 个类别筛选，订阅拉取不在内；行展开复用审计页的 `AuditDetailView`；mock 测试里的类别清单要与后端 `audit/service/timeline.go` 一致。
- 「邀请与佣金」页签（2026-11-07 第 4 阶段，`ReferralTab.tsx`、纯函数 `referral.ts`，只读）：上面一排 7 格汇总（邀请人数、付费好友、累计佣金、冻结中、可提现、提现中、已提现）、邀请人（链到 TA 的详情）与佣金口径（比例含这个人单独设置的、计佣范围）；下面三块：「TA 邀请的人」（`GET v1/users/:id/invitees`，每页 20、绑定时间新的在前、邮箱链到那位的详情）、「佣金明细」（最近 100 条，订单号链到 `#/billing/orders?q=`；来源邮箱沿用门户的打码，第 2、3 级为空；状态 待复核 / 冻结至某日 / 即将解冻 / 已解冻 / 已作废，`entryStateLabel`）、「提现与转入余额」（合并按时间倒序，提现方式用 `core/withdraw-methods` 的叫法、状态与营销页 `withdrawalState` 同一份）。佣金三块与汇总来自 `GET v1/users/:id/commission`，**就是门户「我的佣金」那份数据按路径里的用户读**（schema 在 `schemas.ts` 的 `userCommissionSchema`，与门户 `commissionSchema` 各写一份、不跨目录引用）；它读的是用户可见口径，所以可提现 = 唯一口径（已解冻 + 期初 − 在途提现 − 已打款 − 已转余额 − 注销作废），不等于「已解冻条目之和」。时间、订单号、金额、级别格都 `nowrap`，手机上时间并进订单 / 类型格（`m-only`）。改单独佣金比例、批准提现仍在「营销 › 佣金与提现」，这里不做写入口。

- 风控页签（`RiskTab.tsx`）：评估四项——风险等级（画像顶层 `risk` → `PROFILE_RISK_VIEW`，后端按共用 IP 用 `clusterRisk` 推出，与「安全与运维 › 风控」同一规则）、注册 IP、近 7 天用过的 IP 数（`loginIps7d`：画像 `ips[].last` 在近 7 天内的去重 IP 数，前端算，≥ `LOGIN_IPS_WARN` 标警示）、共享 IP 聚类（`related`，有无都带一句灰字解释）；评估标题右侧「看审计记录 →」（`#/security/audit?q=<用户 id>`：id 精确匹配操作人或对象，邮箱是包含匹配会混进别人）。下面「最近使用的 IP」表（画像 `ips[]` 是本人所有操作——登录、改密码、下单等——的 IP，不只登录；按 last 倒序 `recentIps`；列：IP、归属地（`geo` + `networkLabel`）、次数、首次、最近、同 IP 账号（有 `risk` 时带风险标签））；标题右侧「看登录记录 →」（`#/security/access?view=login&user=<id>`，含冲着他的匿名登录失败）；没有共享时一句 Callout 指向「安全与运维 › 风控」。「最近使用的 IP」下面是「最近订阅拉取」（画像 `fetches[]`，最近 50 次）：IP 默认打码（文件内 `maskIp`，与 identity `maskIP` 同口径），「显示完整 IP」只在组件内切换、不另发请求（打开画像时后端已记查看审计）；结果文案 `fetchResultLabel` 对应拉取日志的 ok / expired / rate_limited / error / not_found。画像 schema `profileSchema`（含 `ProfileRisk`、`ProfileIpActivity`）放在纯 zod 的 `schemas.ts`，假后端用例（node 侧 tsconfig，不能 import 带 React 的 api.ts）直接用，api.ts 转出。

- 「流量」页签（2026-11-10，`TrafficTab.tsx`、纯函数 `traffic.ts`、假后端 `dev/mock/admin/users-traffic.ts`，只读）：读 `GET v1/subscriptions/{id}/traffic`（node 模块，见 module-node「订阅流量历史」），一份订阅一屏；用户有多份订阅时上面一排分段按钮切换（默认当前订阅）。摘要四格：本期已用（配额口径，取该订阅 `traffic.bytes` 的 `consumed`）、窗口内扣量 / 下载 / 上传合计；「按日」近 31 天（北京时间切天）、「按小时」近 72 小时（显示本机时区），新的在前，没有流量的桶不占行，「扣量占比」条按完整序列的最大扣量算。扣量 = 乘过节点倍率后实际扣进配额的字节，上传、下载是节点上的实际字节，所以**本期已用与明细合计不一定相等**（明细只含节点流量入账之后的记录，迁入时带来的用量没有明细）。页签说明与口径提示写在页面里，不进 `PAGE_HELP`（详情页没有页头）。

> 从 `screens-admin-users-detail.md` 拆出，按路径单独加载，文字未改。
- 风控页签「最近订阅拉取」的客户端列显示完整 User-Agent（2026-11-21，`RiskTab.tsx` 的 `FetchClient`：家族名一行、UA 全文一行，可换行，悬停看全文），不只显示家族名。
