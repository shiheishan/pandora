---
paths:
  - "panel/frontend/src/admin/screens/billing/ManualOrder*"
  - "panel/frontend/src/admin/screens/billing/PlacementPicker*"
  - "panel/frontend/src/admin/screens/billing/placement*"
---

# 后台 · 订单与收款：人工开单

- 人工开单不提供「从余额扣除」（D-C-3 已决），引导写在「?」帮助里（`billing:orders`）。结算方式是单选组（原生 radio，每项带说明），不是下拉框。
- 人工开单的落点由管理员选（购买模型统一，2026-10-07）：选好用户、套餐、价格后调 `POST v1/orders/manual/preview`（只读，不要重新认证、不带幂等键），服务端按 `purchase.Options` 给出选项与默认值，页面（`PlacementPicker.tsx`、`placement.ts`）只负责把每项的结果写成人话，不重算规则、不算钱。
  - 选项：续一期（订阅同款，生效中的按到期从早到晚，再接过期 30 天内的）、叠加（`stack`，一次性套餐同款，默认就是它：总流量加上、天数顺延）、恢复并改成 P、新开一份、换掉某份改成 P。每项写明到期日变化、剩余价值去向与链接是否变化。服务端给 `unavailable_reason` 的项灰着不能选，写出原因；唯一选项不可用时按钮写「这单开不了」。
  - 有入口上下文（从用户详情某份订阅点「给这份开单」，地址带 `&sub=<订阅 id>`）时预选入口那份；没有默认值时一个都不选，提交按钮灰着写「先选落点」；只有一个选项时不让选，直接写出结果。换掉生效中的订阅永远不是默认（服务端保证，页面不另行兜底）。
  - 提交带 `target: {kind, subscription_id?}`；换了用户、套餐或价格，点过的落点作废；409 或带 `fields.target` 的 422（落点已失效或没选）后重新取一遍选项。
  - preview 的 422 落到表单项上（`previewFailure`）：`fields.price_id` 落到「套餐与周期」，按钮写「先换一个价格」；`fields.entry_subscription_id` 时去掉入口重取、不预选，落点区写明原因。其余失败整块提示并给重试。
  - 待支付单低于站点最低付款额时服务端回 422 带 `fields.settlement`（billing.errManualBelowMinimum），随通用的 `useFailure` 落到「结算方式」上，并重取一次 preview。提交前的拦截全用 preview 给的数：顶层 `min_payment`（与报价、建单同一个 minPayment），每个落点的 `due`（按待用户支付开时的应付，换套餐已先抵）与 `below_minimum`（与建单同一个判定）；`manualBelowMinimum` 只把它写成「这单应付 ¥x，低于…¥y」，给「改用赠送」「改用线下已收款」两个按钮，提交按钮灰着写「低于最低付款额」。不再读渠道列表自己算
  - 响应多 `proration_credit` / `balance_refund` 时即落成了换套餐，`manualCreatedToast` 按落点（`kind`）报续费、叠加、换套餐或新开，换套餐时带退回余额的金额。
  - 删掉了「自动续同款、自动换别的套餐」的说明：后端不再替管理员挑落点。

- 用户详情的「为其开单」（`users/tabs.tsx`）跳 `#/billing/orders?new=<用户 id>`，某份订阅的「给这份开单」再带 `&sub=<订阅 id>`；订单页靠 `?new=` 打开人工开单弹窗并预选用户。改这个参数要同步 `users/tabs.tsx`。
- 人工开单（落点、最低付款额、赠送 / 线下已收款）的页面文字或结构改了，同改 `panel/frontend/tests/browser/admin.spec.ts`（按角色与可见文字选元素、按页面文字断言，见 `frontend-browser-e2e.md`），否则要等 CI 的浏览器步骤红了才发现。

> 从 `screens-admin-billing.md` 拆出，按路径单独加载，文字未改。
