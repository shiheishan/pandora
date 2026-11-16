---
paths:
  - "panel/frontend/src/admin/*"
---

# 面板前端：后台与门户的外框

> 部分小节已拆到 `frontend-shells-portal.md`（按路径单独加载）。
> 再按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 首屏分包、开机预取、冷启动的门、登录前文件的 import 规矩、首屏预算、发版后旧标签页 → `frontend-shells-bundle.md`（`admin/main.tsx`、`App.tsx`、`LoginPage.tsx`、`ShellLoader.tsx`、`site-name.ts`、`site.ts`）
> - 后台外框布局、导航徽标、页签数字、大屏适配、三种外框模式 → `frontend-shells-layout.md`（`admin/Shell.tsx`、`Sidebar.tsx`、`Topbar.tsx`、`scale.ts`、`modules.ts`、`tasks.ts`、`nav-icons.ts`）

## 后台（src/admin）

- 写失败统一交给 `actions.ts` 的 `useFailure`：有 `fields` 就标到表单，其余用 Toast
  - 带幂等键的写操作要传 `{ fields, intent }`，键的去留由这一处按 `endsIntent` 决定
  - 自己先处理 4xx 分支、不经 `useFailure` 的写操作，在 catch 开头直接调用 `endsIntent`
- 后台权限只分有和没有：登录了就是管理员，能做全部操作
  - 前端不按权限隐藏任何入口、按钮或页签；侧栏、⌘K、页签栏、仪表盘卡片全部照 `modules.ts` 的登记显示
  - 页面不等 `GET v1/me` 回来再渲染；me 只给头像与名字用（`me.ts`），身份一律显示「管理员」

- 新增模块或页签：`modules.ts` 的 `MODULES` 与 `NAV_GROUPS`、`nav-icons.ts`；不再登记权限码
  - 页签已登记、页面还没接上的，放进 `modules.ts` 的 `PENDING_TABS`（外框画空状态，不交给模块页面分发）；接好页面后删掉那一项
- 页面级说明只放页头标题行右侧的「?」（`PageHelp.tsx`，悬停或聚焦展开），数据在 `page-help.ts` 的 `PAGE_HELP`：键是「模块:页签」，没有页签的模块用模块名；值是 `{ label, sections: [{ title, ordered?, items }] }`，要点是字符串或 `{ term, text }`。各模块只改这份数据，不在页面里写说明段落；字段旁的就地提示不受此限
- ⌘K（`CommandPalette.tsx`）：候选来自 `modules.ts` 的 `paletteGroups(query)`——空查询一组「快速跳转」列全部模块，有查询一组「页面」列模块、「模块 › 页签」与 `PALETTE_EXTRAS` 深链；实体搜索经组件的 `sources` 传入，分组接在「页面」之后
  - 实体搜索（10-16）：`entity-search.ts` 的 `useEntitySearch` 在有查询时并行查 `GET v1/users`、`v1/orders`、`v1/nodes`（`q`、`limit=4`），分「用户」「订单」「节点」三组接在「页面」之后、`sources` 之前；防抖 200ms，查询键带搜索词、`signal` 传给 `api.get`，搜索词变了旧请求由 react-query 取消；某组失败就不显示那组，不报错；没有结果且还在查时显示「正在搜索…」
  - 「溯源」组（11-10）：同时查防御中心的 `GET v1/guard/search`（`q` 2–200 字，认完整 IP、用户 UUID、令牌哈希前缀 ≥8 位、邮箱片段），接在「节点」之后；IP、账号命中打开 `#/security/todo/trace?ip=` / `?account=` 的画像抽屉，令牌命中 `?q=` 预填搜索（`traceItems`）
  - 实体候选带 `path`（`EntityItem`），选中直接 `navigate` 到那一条：`/users/list/<用户id>`、`/billing/orders/<订单id>`、`/nodes/nodes/<节点id>`；只用本文件里的最小 schema 与状态文案，不 import `screens/**`（外框不把模块页面拉进主包）
- 没有「实时动态」面板（2026-11-03 用户：「这个功能好像是鸡肋」，整块删了：侧栏第一项、手机顶栏的「实时」按钮、`EventsCapsule`、`events.ts`、`events-lookup.ts` 及其测试）。事件只说「哪张表的哪一行变了」，没有业务内容，打开页面以来没有新事件时面板是空的，真正要看的东西仪表盘待办、导航与页签徽标、审计日志已经覆盖。**实时推送本身保留**：`Shell.tsx` 开头调一次 `useRealtime(true)`，后台只开这一条 SSE，各页面的查询靠 `meta.topics` 声明关心哪些事件、由 `createRealtimeInvalidator` 失效刷新，不另做面板。不要再加「事件流」类的 UI。
- 接口回 404 时统一显示「不存在或已删除」（`ui/QueryView`），不提权限
- 与设计稿不同的产品命名：
  - 「欠费单」叫「待处理到账」（10-16 设计稿，取代原「挂账」）
- 改密码成功后，后端已在同一事务里吊销全部会话：前端直接清令牌回登录页，不再发任何请求
- 浏览器标题（`Shell.tsx`、`LoginPage.tsx`）、登录页页脚与侧栏品牌区随站点名：已登录读 `site.ts` 的 `useAdminSiteName()`（`v1/settings/site`，与内容页共用缓存），登录前读服务端写进入口页的 `<meta name="application-name">`（`documentSiteName()`，开发期没有就是 Pandora）；侧栏只画环形标记加站点名文字，不写死 Pandora
- 2 小时无操作自动退出（`idle.ts` 的 `startIdleWatch`，在 `Shell.tsx` 挂上）：后台有定时轮询，服务端按 last_seen 判的空闲在开着的标签页上永远不会触发，所以前端只把点击、按键、滚轮、触摸算作操作，多个标签页经 localStorage 共享最近操作时间
- 侧栏徽标与仪表盘「待办」共用 `tasks.ts` 的同一条查询和同一种缓存形状

## 后台实时断开提示（2026-11-13 批 8.2）
- `Shell.tsx` 拿 `useRealtime(true)` 的状态交给 `RealtimeNotice.tsx`：Topbar 下一条吸顶窄条（桌面 top 0，窄屏吸在 52 高顶栏下），`unavailable`（4xx 停下、不再连）立刻出「实时更新已停止，页面数据不会自动刷新」；`connecting / reconnecting` 一段持续满 15 秒（`realtime-notice.ts` 的 `STALL_MS`）才出「实时更新连接中断，正在重连；页面数据可能不是最新」，抖几秒不出；右边「刷新数据」= `queryClient.refetchQueries({ type: 'active' })`，不整页刷新；连回来自动消失（重连本身由失效器全量重拉）。判定是纯函数（`realtime-notice.test.ts`），组件只计时与摆放（一段连不上算一个 episode，计时器只给这一段标「已久」，不在渲染里读时钟）。门户不加（用户 11-13 同意：门户靠实时的只有工单与消息，轮询兜底）。
