---
paths:
  - "panel/frontend/src/admin/*"
---

# 面板前端：后台与门户的外框

> 部分小节已拆到 `frontend-shells-portal.md`（按路径单独加载）。

## 后台（src/admin）

- 首屏分包（10-20，后台与门户同口径）：两边 `App.tsx` 都不静态 import `Shell`，经各自的 `ShellLoader.tsx` 懒加载。它是 `shell/ShellLoader.tsx` 的 `createShellLoader(load, 文案)` 的薄封装：整页边界，分包取不到时提示刷新（`shell/chunk-error.ts` 判定）；`main.tsx` 有登录标志（`tokens.hasSessionHint()`）时调 `preloadShell()` 预取。外框的「改写成规范地址」effect 改写前先核对 `window.location.hash`：这次渲染的地址已过时就不改，免得外框晚挂上时拿旧地址把刚跳的新地址盖掉（10-20 CI 的 C3 就是这样挂的）
  - 开机预取当前页（11-08 性能批）：有登录标志时 `main.tsx` 同时调各自 `screens/index.ts` 的 `preloadScreen(location.hash)`，按地址取当前页 / 模块的分包（门户未知地址按我的套餐，后台认不出的模块按仪表盘），与恢复登录并行，不再等外框渲染到页面才开始下。外框、两边的页面登记表都经 `shell/preloadable.ts` 的 `preloadable(load)`：分包已取回时直接渲染，不经 `React.lazy`——lazy 第一次渲染总会挂起一次，挂起触发 React 约 300ms 的骨架节流，外框与页面的查询跟着晚发（本机假后端 h2 实测七页数据到齐 1290 → 995 ms）。`screens/index.ts` 只有动态 import，`main.tsx` 可以 import 它（不 import 具体页面目录）。
  - 冷启动的门（11-09）：`main.tsx` 写 `preloadShell(preloadScreen(location.hash))`，把当前页分包的 promise 交给外框加载器。恢复登录比分包先回来时，`ShellLoader` 先直接画占位（不经 Suspense），等外框与当前页两个分包都有结果（失败也算，交给边界）再挂外框。理由同上：经 Suspense 挂起就有约 300ms 的骨架节流，线上冷启动瀑布里分包到齐后接口空等约 0.2 秒（本机假后端复现：分包 1.00 s 到齐、接口 1.21 s 才发 = 恢复登录 0.91 s + 0.3 s）。没调 `preloadShell` 的路径（刚登录进来）照旧经 Suspense。
  - 后台外框的「空闲预取其余模块」（`preloadScreens`）挂上后先等 3 秒（`PRELOAD_AFTER_MS`）再逐个取，不和首屏的页面分包、字体、接口抢带宽（线上冷启动瀑布里它把当前页拖慢约 0.7 秒）。
  - 登录前就会加载的文件直接 import 具体组件文件（`../ui/Toast`、`../ui/Button`、`./kit/Btn`），不经 `../ui`、`./kit` 汇总出口。页面照旧从汇总出口 import
    - 后台：`main.tsx`、`App.tsx`、`LoginPage.tsx`、`ShellLoader.tsx`、`site-name.ts`。不 import `screens/**`（登记表 `screens/index.ts` 除外，它只有动态 import）与 `site.ts`（它带内容页 schema）
    - 门户：`main.tsx`、`App.tsx`、`AuthPage.tsx`、`MailLinkLogin.tsx`、`PasswordReset.tsx`、`SiteBrand.tsx`、`Captcha.tsx`、`queries.ts`、`appearance.ts`、`entry-links.ts`、`home.ts`、`skin.ts`、`skins/index.ts`（四套外框加载器都在这里建）
    - 两步验证第二步（2026-11-13 批 7）：登录前的主包只多 `core/second-factor.ts`（凭证 schema 与输码预检，纯 zod）；第二步界面后台 `SecondFactorStep.tsx`、门户 `SecondFactorForm.tsx` 都由登录页 `React.lazy` 在拿到凭证后才加载，不进首屏预算。门户邮件链接登录拿到凭证时 `App.tsx` 的 `UrlLoginState` 进 `factor` 阶段，渲染 `<AuthPage challenge>`；第二步回 401（凭证过期、试满、两步之间改了密）退回登录页并显示原因。
    - 两边共用：`shell/runtime.tsx`、`shell/ShellLoader.tsx`。实时事件的 `useRealtime` 在 `shell/realtime.ts`，只有外框 import 它，事件流解析（`core/sse.ts`）随外框分包走（11-09 挪出主包，两边各省约 2.3KB）；不要再从登录前的文件 import 它
  - 守卫：`panel/web/app_test.go` 的 `TestEmbeddedEntryFirstScreenBudget`。它对嵌入的真实产物，把 index.html 里 script、modulepreload、stylesheet 引用的文件大小加起来，与 `firstScreenBudget` 比
    - 10-20 实测：后台 JS 384KB、CSS 28KB；门户 JS 423KB、CSS 124KB
    - 11-08 性能批后：后台 JS 399,437（预算 400,000）、门户 JS 439,968（预算 440,000），余量都不到 1KB。11-09 `useRealtime` 挪出主包后：后台 397,184、门户 437,701。11-09 四套界面后门户 440,449，预算提到 445,000（外框按界面在登录前挑，每套一份加载桩；门户的四个 ShellLoader 并进 `portal/skins/index.ts` 一个文件，`portal/ShellLoader.tsx` 已删）。引导脚本 `theme-boot.js` 构建时压缩（`vite.config.ts` 的 `minifySync`），两边 `screens/index.ts` 为了不把 `core/router` / `pages.ts` 拉进登录前的主包，自己取地址第一段
    - 两边 JS 的大头都是 react-dom、zod、query-core 底座
    - 门户 CSS 原来约 95KB 是展示字体的 @font-face，11-09 删了展示字体
    - 超预算先查是不是有模块被静态 import 进了登录路径，不要直接调高预算
- 发版后旧标签页自己换新、崩溃不白屏（2026-11-09，`shell/stale.ts`、`shell/RootBoundary.tsx`，两个入口的 `main.tsx` 接线）：用户反馈发版后开着的用户端页面会崩。① 分包取不到（`vite:preloadError`、`isChunkLoadError`）由 `reloadForNewVersion()` 自动整页刷新一次，同一标签页 30 秒内最多一次（`sessionStorage` 记时间，防刷新死循环；存储不可用就不自动刷），刷了还不行才显示原来的「刷新页面」按钮；`ShellLoader`、`ScreenFrame`、`RootBoundary` 三道边界都在 `componentDidCatch` 里走它，自动刷新时显示「页面正在更新…」。② `installStaleGuard()` 在标签页开着时每 10 分钟（及回到前台、距上次核对超过 5 分钟时）取一次入口页（`cache: 'no-store'`），把里面的模块脚本地址与本页启动时的比较；变了就记「已过期」，等用户下一次换页（`hashchange`）再刷新，不在填表中途刷。③ `RootBoundary` 包在 `App` 外，外框、登录页、会话恢复里任何渲染错误都不留白屏（分包错误自动刷新，其它错误一句话加「刷新页面」）；页面里的错误仍由 `ScreenFrame` 就地接住。核对入口页用的是 `window.location.pathname`，不加新的 CSP 来源。守卫：`shell/shell.test.ts`。
- 写失败统一交给 `actions.ts` 的 `useFailure`：有 `fields` 就标到表单，其余用 Toast
  - 带幂等键的写操作要传 `{ fields, intent }`，键的去留由这一处按 `endsIntent` 决定
  - 自己先处理 4xx 分支、不经 `useFailure` 的写操作，在 catch 开头直接调用 `endsIntent`
- 后台权限只分有和没有：登录了就是管理员，能做全部操作
  - 前端不按权限隐藏任何入口、按钮或页签；侧栏、⌘K、页签栏、仪表盘卡片全部照 `modules.ts` 的登记显示
  - 页面不等 `GET v1/me` 回来再渲染；me 只给头像与名字用（`me.ts`），身份一律显示「管理员」
- 外框布局（样稿 `dev/prototype/admin-v4.html`，av4 落地）：`Shell.tsx` 是两栏网格（侧栏 232 + 主区），页面随文档滚动；**桌面（≥ 960）没有顶栏**
  - 侧栏（`Sidebar.tsx`，`id="admin-sidebar"`，`position: sticky` 贴顶，z-index 20 让侧栏里的弹层盖住内容）自上而下：环形 Logo + 站点名（不放版本号、构建号、dev 之类的徽标，登录页也不放：用户 2026-11-03 定「产品里不用测试显示」；构建常量 `__APP_RELEASE__` 随之删了）；搜索框（点开 ⌘K，显示 ⌘K 提示）；`<nav aria-label="主导航">`（浏览器测试的入口，不要改）——照 `NAV_GROUPS` 分组（第一组标题为 null 不画组名：仪表盘 / 经营 / 网络 / 系统，11-10 起，见 screens-admin.md 第二批一条），`nav` 是纵向 flex，`NAV_FOOT`（安全）用 `margin-top: auto` 推到导航区底部、上面一条线；工单提醒卡（`tasks.ts` 的 `ticketAlert`，仪表盘与工单页不显示，点进工单的待处理筛选 `?f=todo`，与卡上的数同口径）；账户区：头像 + 名字（ui `Menu` 向上弹出：名字 + 邮箱、我的订阅、修改密码、两步验证（`TwoFactorDialog.tsx`，2026-11-13 批 7）、绑定 Telegram、外观「浅色 / 深色」choice、界面大小、退出登录），旁边「打开用户端」（新标签，地址是主域名的根：`site.ts` 的 `portalUrl`，读 `v1/settings/site` 的 `url`，空就 `url_fallback`，与后端 `SiteURL` 同口径；没加载或不是 http(s) 才退回 `../`。2026-11-12 起，原来写死 `../` 在后台与用户端不同域时会打开后台域名的根）与主题切换两个图标按钮
  - 导航徽标（`navBadges`）：工单（红，`hot`）、订单 `orders_pending_stale`、支付 `withdrawals_pending`（11-10 起两个模块各一个数，不再合并）、节点 `nodes_offline`；数字 `aria-hidden`，不进链接的无障碍名称（浏览器用例按精确名点导航）；每个徽标带 `label`，挂在数字的 `title` 上写清数的是什么（「待处理工单 N 个」「超时未支付订单 N 个：下单超过 M 分钟还没到账，与「待处理到账」无关」「提现待审核 N 笔」「离线节点 N 个」）——订单与收款下的「待处理到账」是钱到了没对上订单，与徽标口径不同（10-21 测试员对错过）
  - 页签上的数字（2026-11-03，`tasks.ts` 的 `tabBadges`，`Shell.tsx` 画在页签栏）：把侧栏徽标拆回各页签，加起来就是侧栏那个数——订单与收款 = 「订单」页签（超时未支付）+「佣金与提现」页签（提现待审核）；节点与服务器 = 「节点」页签（离线）；为 0 不画；数字 `aria-hidden`、悬停写清口径（同侧栏徽标，浏览器按页签精确名点击不受影响）。「待处理到账」没有数字：它与侧栏徽标是两回事。新增会进侧栏徽标的待办要同时决定它落在哪个页签。
  - 大屏适配（2026-11-03，`admin/scale.ts`，用户：「分辨率不适配、左边太小、空间没用好」「中间内容太大，到 1 倍」）：**主内容与侧栏分开放大**。内容列宽 = `clamp(1120px, 72vw / --ui-zoom, 1680px)`，窄屏仍是 1120，屏越宽越宽；主内容整体放大用 CSS `zoom`（`<html>`，`--ui-zoom`），侧栏另在自己身上再 `zoom: var(--side-zoom)`（物理宽 ≥ 1800 的大屏 `SIDEBAR_BOOST` = 1.15，其余 1），网格第一列写 `calc(232px * var(--side-zoom, 1))`，侧栏高度与所有 vh 要把两层 zoom 一起除掉。`Shell` 挂载期间按「界面大小」偏好写到 `<html>`，卸载（退出登录）时还原，登录页与用户端不放大。偏好在账户菜单里 自动（后面写主内容当前倍数）/ 标准 / 大 1.25 / 特大 1.5 / 超大 1.75 / 最大 2，存 `localStorage` 的 `pandora-admin-scale`，只存这六个固定字符串。自动档按**物理像素**（CSS 宽度 × `devicePixelRatio`）定主内容总放大：2K（≥2400）1.2、4K（≥3600）1.5，1K 及以下不放大，再除以系统缩放比例扣掉系统已放大的部分（`TOTAL_SCALE_TIERS`、`autoScale`；取 0.05 的整数倍，差不到 4% 不动）——4K 屏系统缩放 100% 放大 1.5、125% 放大 1.2、150%（最常见，用户这台）及以上不放大；用户 11-03 先后试过主内容 1.0（字小）、1.35、1.15 都嫌大，最后定主内容 1 倍、侧栏 1.15。浏览器自己的页面缩放同样算进 dpr，只会补不足。**zoom 会把 vh 一并放大**，后台与共用 `ui/Modal` 里所有 `vh` 一律写成 `calc(100vh / var(--ui-zoom, 1))`（`--ui-zoom`、`--side-zoom` 在 `styles/tokens.css` 声明缺省 1），侧栏里的再除 `--side-zoom`；新写 vh 要照这个写。弹层（菜单、对话框）放大后位置已验证正确；以后新加依赖 `getBoundingClientRect` 再写回 fixed 坐标的浮层要在放大档下试一遍。
  - 侧栏收起成图标栏的功能与 `pandora-admin-sidebar` 存储键已删，不再恢复
  - 窄于 960（`useMedia('(max-width: 959px)')`）：主区顶上一条 52 高的手机顶栏（`Topbar.tsx`：汉堡「打开导航」+ 页名 + 操作插槽），侧栏变成 272 宽的抽屉：遮罩、Esc、换页、点遮罩关闭，收着时 `inert`
  - 页头由外框画（`Shell.tsx`）：20px 模块名 + 计数插槽（同一行），下面一行 13.5px 副标题（`page-help.ts` 的 `PAGE_SUBTITLE`，11-10 起）+ 弹性空白 + 「?」（`PageHelp.tsx`，32 的图标按钮，悬停或聚焦展开阴影卡片，手机隐藏）+ 操作插槽；下面是页签栏（ui `Tabs`）。内容列最宽 1120、页边距 28 / 32 / 72（手机 24 / 16）
  - 插槽：外框把计数格与操作格的元素经 `kit/PageActions` 的 `PageActionsProvider` 交下去，页面用 `PageActions` / `PageCount` portal 进来（照门户 `PageHeadAside` 的做法）。手机（≤ 639，`useMedia('(max-width: 639px)')`）页头标题行整行隐藏，操作格换成顶栏右侧那格（`Topbar` 的 `actionsRef`），按钮压到 30 高
  - 三种外框模式（`modules.ts`）：详情 `isDetailRoute(module, tab, rest)`（`DETAIL_ROUTES` 登记的「模块:页签」且 rest 非空；不能写成「任何 rest 非空」，路由页把 rest 当范围用）——不画页头与页签栏；全幅 `fullBleed`（工单）——不画页头与页签栏、内容区无边距，给页面一块 `100vh`（窄屏减 52）的纵向 flex 容器；自画页头 `ownHead`（仪表盘）——不画标题行
  - 模块图标与外框图标在 `nav-icons.ts`（Hugeicons Pro），新模块要同时登记图标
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
