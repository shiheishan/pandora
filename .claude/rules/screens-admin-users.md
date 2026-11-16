---
paths:
  - "panel/frontend/src/admin/screens/users/**"
---

# 后台 · 用户

> 按路径拆出的小节（碰到对应源码才加载；改这些页面前先读对应文件）：
> - 用户列表：勾选与批量、行菜单、列与排序、高级筛选 → `screens-admin-users-list.md`（`UserList*`、`UserActions*`、`AdvancedFilter*`、`userFilter*`、`rowActions*`、`statusAction*`）
> - 用户详情：页签、页头与右栏、订阅操作与各弹窗、余额流水、流量、风控 → `screens-admin-users-detail.md`（`UserDetail*`、`tabs.tsx`、各 `*Tab.tsx`、`*Dialog*`、`detail.ts`、`adjust*` 等）
> - 批量运营、注册设置、设备策略、用户组 → `screens-admin-users-ops.md`（`BulkTab*`、`BulkBanForm*`、`Signup*`、`DevicePolicy*`、`Groups*`）

- 页签四个（11-10 起）：用户列表、用户组、注册与邀请（`/users/signup`：`SignupGrowth` 在上、`SignupSecurity` 在下，原 `/marketing/signup` 与 `/marketing/protect` 由 `LEGACY_TABS` 改写过来）、批量运营。`DevicePolicy` 仍由安全模块接。会员折扣、流量重置统计页与重置历史、用户级「加时长」「加流量包」已删（10-16）。
- 保留规则 2 贯穿整个模块：后台默认看不到订阅地址，唯一的例外是「复制订阅地址」（2026-10-29，`POST v1/subscriptions/{id}/reveal`，见 module-subscription）。列表、详情、画像都不含令牌，也不显示地址；「订阅与设备」页签顶部 Callout 说明默认仅本人可见、管理员可在那一份的「操作」里复制。例外的写法：`RevealDialog`（`dialogs.tsx`）不要原因、不要 reauth（2026-11-08 用户：「复制其他用户的订阅不需要理由、也不需要验证」），点「复制」即请求（`body: {}`；后端原因选填、≤200 字，没填审计记「后台复制订阅链接」，审计照写），响应 `revealedSchema`（`api.ts`，`{user_email, url}`，`.strict()`）取回后直接写进剪贴板、toast 提示「这次查看已写入审计」，地址不进 React state、不进缓存、不显示；只有浏览器拒绝写剪贴板时才把地址放进一个只读输入框让管理员手动复制，关掉对话框就清空（截图验证过这条回退）。换发订阅链接的响应 schema 用 `.strict()` 守住「不回令牌」（`model.test.ts` 断言带令牌即判不符），成功后提示让用户到用户端重新复制。换发会连节点密码一起换（2026-10-07），对话框写明旧链接和已导入的节点立即失效、用户所有设备要重新更新订阅；后台换发不限频。换发从订阅表那一行的「操作」菜单进（`RotateDialog` 的 `subscriptionId`），候选口径仍是 `rotatableSubscriptions`。
- 明文注册 IP 只从风控画像接口取。
- 产品取舍：重置密码是管理员直接设新密码，不要原因、不发邮件、不回显（D-B-2）；不给全局「默认同时在线设备」滑块；批量生成不带「开通套餐」（引导去人工开单）；设备只有在线台数与上限，不列逐台客户端与 IP（节点只上报 IP 哈希，D-B-8）；识别窗口只给 5 / 10 / 30 / 60 分钟（`DEVICE_WINDOWS`），下拉旁说明代价。
- 前端口径与后端逐一对齐，改后端这些函数时同步改 `model.ts`：当前订阅挑法 = subscription service 的 `currentIndex`（`panel/internal/module/subscription/service/state.go`）；套餐类型按流量配额周期认（`planKind`：`total` 是一次性，= subscription 服务 `trafficPeriod`），永久 = 订阅上的 `permanent` 标记（后端 00139 的 `permanent` 列，随 `current_subscription` 与订阅行下发，`isPermanent(sub)` 只读它，前端不再从期末日期猜；订阅套餐、一次性套餐都可以永久）；批量生成校验 = identity service 的 `normalizeGenerateInput`（`ops_generate.go`）；密码预检 = identity service 的 `validatePassword`（`password.go`）。
- 订阅只有 `active` / `expired` 两态（`00011_subscription.sql`）：「还在用」只有一处判断 `model.ts` 的 `isLive`（`status === 'active'`），不要另写状态集合；换发链接的候选是 `rotatableSubscriptions`（还在用的，一个都没有时退回全部）。
- 订单状态叫法与用户端一致（报告 2.3-13）：`ORDER_STATUS_VIEW` 的 `expired` 写「超时取消」（用户端归「已取消」、结果写「超时未支付，已自动取消」；订单页「已取消」筛选同样含 cancelled 与 expired；状态列 80px、标签不换行，所以不写长叫法）；这张表由订单页共用；外框的 ⌘K（`entity-search.ts` 的 `ORDER_STATUS_TEXT`）与实时动态（`events-lookup.ts` 用同一份）不能 import screens，外框单独写这一份，守卫 `entity-search.test.ts` 逐条比对。付款方式 offline 两边都叫「线下收款」。
- 用户相关的地址被别处引用：仪表盘排行、工单「查看用户」、订单抽屉、⌘K 都跳 `#/users/list/<用户 id>`，订单标签跳 `#/billing/orders?user_id=`；改地址格式要同步这些入口。
- 已注销（`status === 'deleted'`）：列表与详情标题一律 `userLabel`（「已注销 #<短 id>」，不显示占位邮箱）；详情顶部一句说明，没有任何写入口。注销对话框（`UserEditDialogs.tsx` 的 `DeleteDialog`）11-10 起只有一句后果 + 红按钮「注销账号」，不填原因、不抄邮箱（body `{}`）；管理员不显示「注销账号」。
- 手机（≤ 639）各表只留两三列（`hideOnMobile`，照样稿 `.h-m` / `m-only`）：用户列表留「用户」（第三行并进套餐 · 到期）与「状态」；用户组留名字、成员与「查看成员」（编辑、停用 / 启用、删除在手机上不显示，同样稿）；最近订单 / 订单表留订单号、金额、状态；最近登录 IP 留 IP 与最近；生成记录的时间并进原因格。详情页头三个按钮与「新建用户组」带图标（`Button icon`：CalendarAdd01Icon、ChartHistogramIcon、Wallet01Icon、PlusSignIcon）。
- 列表行菜单与用户详情「更多操作」共用 `rowActions.ts` 一份清单，对话框是同一批，不另写一套；用户列表这张表不加横向滚动，加列或加宽列要把各档宽度重量一遍（细则见 `screens-admin-users-list.md`）。
- 写操作里原因必填只剩调整余额（≥5 字、用户能看到）；其余不带原因，审计照写（细则见 `screens-admin-users-detail.md`）。
