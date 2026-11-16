---
paths:
  - "panel/internal/module/subscription/service/expire*"
  - "panel/internal/module/subscription/service/renew*"
  - "panel/internal/module/subscription/service/stack*"
  - "panel/internal/module/subscription/service/extend*"
  - "panel/internal/module/subscription/service/plan_change*"
  - "panel/internal/module/subscription/service/provision*"
  - "panel/internal/module/subscription/service/trial*"
  - "panel/internal/module/subscription/service/close*"
  - "panel/internal/module/subscription/service/period*"
  - "panel/internal/module/subscription/service/internal.go"
  - "panel/internal/module/subscription/repo/expire*"
---

# 订阅模块：到期、续费、叠加、换套餐、延期、开通与注销

## 到期与续费窗口
- `RenewalWindow` = 30 天（`service/types.go`）；`ExpireDue`：到期改 `expired`（不动凭据）→ 满窗写 `renewal_closed_at` 并吊销凭据（`service/expire.go`）
- 两类套餐（catalog `Plan.Kind`）加订阅套餐的流量重置方式（`Plan.TrafficReset`，00070）：流量「主行」落在哪一行一律按套餐判断（`trafficPeriod(plan)`：一次性 → total，订阅 + `month` → month，其余订阅 → cycle），开通、换套餐、叠加、续费重建配额前先 `withPlanTraffic` 把版本里跟着套餐走的那条流量定义（cycle、total，以及按月重置套餐的 month）的 period 改对，不信版本里存的 period；非按月重置的套餐上 day / month 是独立滚动窗口，原样保留（都改成 cycle 会折成多条同周期定义、建配额撞唯一键）。按月重置的订阅套餐没有 cycle 流量行：主行是从开通日起算的 month 行，订阅本身仍按价格档（季、年）计费到期（`service/internal.go`）
- 期末 `PeriodEndFor`：订阅按周期；一次性有天数 = 起点 + N 天，永久 = 远期哨兵，同时 `PermanentFor(价格)` 为真（一次性价没有有效天数）时订阅的 `permanent` 列写真（`service/period.go`）。**永久是订阅上的标记，与套餐类型无关**：订阅套餐也可以永久。库约束 `subscriptions_permanent_horizon`：`permanent` 为真时期末必须晚于周期起点 50 年；所以每条把期末改回有期限的写路径要同时清标记——后台改到期（`AdminSetPeriodEnd`）、注销（`CloseUserSubscriptions`）、后台终止（`AdminTerminate`）、换套餐（按新价格重定）、叠加（`StackPermanent`）。新加改期末的写路径要么保持哨兵，要么写 `permanent = false`。守卫 `service/permanent_pg_test.go`
- 续费 `Renew`：只许订阅套餐（一次性回 `ErrRenewOneTime`）；提前续接 `RenewalBase`，版本与配额不动，新周期开始时由配额滚动切到套餐当前版本；过期恢复当场切到当前版本并 `rebuildQuotas`（清已用与送的量）（`service/renew.go`、`service/plan_change.go`）
- 叠加 `Stack`：只许一次性套餐、同一个套餐（版本须属于它）；total 行上限加上新版本的流量（饱和加，新版本不限就置不限），已用与送的量不动、不写重置日志；期末 `StackEnd(原期末, 原是否永久, now, 价格)`（原来永久就不变、新价永久则永久、否则 max(原到期, now) + N 天；叠加后的标记 `StackPermanent`）；版本切到下单时的当前版本；已过期没停用的恢复成 active；事件 `renewed`（payload `mode: stack`）（`service/stack.go`）
- 换套餐 `ChangePlan` 可以跨类型，周期从现在起按新价重开，`rebuildQuotas` 按新版本重建（`service/plan_change.go`）
- 延期 `Extend`：救回折算 cycle 上限、走过到期日重对齐 day/month（`service/extend.go`）；按月重置套餐的主行是 month 行，所以救回不按天数折算流量（每月一份与天数无关），只在订阅走过到期日时随 month 行重新起算、清已用并记重置日志
- 开通 `Provision`：按套餐类型与流量重置方式建 cycle、month 或 total 流量行（`service/provision.go`）；注册试用 `GrantSignupTrial` 与它共用 `provisionAt`（指定起止），不建订单、不计佣，每人终身一次（`subscription_trials` 主键，只追加），套餐不可用时记日志跳过（`service/trial.go`）
- 试用标记：门户 `MySubscriptions` 按本人一次 `repo.TrialSubscriptionIDs` 填 `IsTrial`，DTO `is_trial`；不放进 `summarize`，免得 order、giftcard 的 `ByUser` 每次多一条 SQL。后台用户详情、用户列表经 `AdminSubs` 整页一次 `TrialSubscriptionIDs` 批量填 `is_trial`（列表与详情同一入口）
- 注销账号 `CloseUserSubscriptions`：identity 在注销事务里调，生效中的改 expired（到期截到现在）、关续费窗口、吊销全部凭据，提交后通知名单（`service/close.go`）

> 从 `module-subscription.md` 拆出，按路径单独加载，文字未改。
