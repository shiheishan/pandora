---
paths:
  - "panel/frontend/src/admin/*"
  - "panel/frontend/src/portal/*"
---

# 面板前端：后台与门户的外框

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

## 门户（src/portal）

- 外框布局（样稿 v5，`Shell.tsx`；组件套件见 `portal-kit.md`）：
  - 桌面（≥ 960）：左侧固定窄导航 232 宽（Logo = 站点名（系统字体粗体）+ 绿点；三组 `pages.ts` 的 `SIDE_GROUPS`：我的套餐 / 选购 / 钱包 ‖ 订单 / 邀请返利 ‖ 消息 / 工单支持 / 帮助中心 / 账号安全；当前项白底浮起；「订单」计数 = 待支付笔数 `usePendingOrderCount`，「消息」计数 = 未读数）。`<nav aria-label="主导航">` 与前三项的名字是浏览器测试的入口，不要改
  - 侧栏底部账户按钮（头像首字、名字、余额），点开在上方弹出账户菜单（`role="menu"`）：名字 + 当前套餐 chip + 邮箱、钱包（余额）、账号安全、外观「浅色 / 深色」（`menuitemradio`）、退出登录；点外面、Esc、Tab、换页收起，方向键在项之间移动
  - 手机（≤ 959）：没有侧栏，内容列顶上只有 Logo；底部悬浮标签栏四项 `TAB_PAGES`（套餐 / 选购 / 钱包 / 我的），订单、邀请、消息、工单、帮助、账号安全都从「我的」页进，这些页上「我的」高亮（`tabOwner`）；「我的」上的小红点 = 有未读消息或待支付订单
  - 内容列 720 宽，`WIDE_PAGES` 1040；大屏（按 CSS 像素，与系统缩放无关：1K 100% = 1920、2K 125% = 2048、4K 150% = 2560）≥1800 为 800 / 1200、≥2300 为 860 / 1320；`SPLIT_PAGES`（我的套餐）只在大屏取宽列，那里一份的主卡与「这一份」并成两栏（`subs/Copy.module.css`）；页标题 h1 在列里（`HIDDEN_TITLE_PAGES` 只给读屏）；标题行右侧插槽 `PageHeadAside`；换页整列重挂载触发 rise 进场
  - `#/me` 只在手机有：`resolvePage(path, { desktop })` 在 `matchMedia('(min-width: 960px)')` 为真时把它落回 `#/subs`（窗口拉宽同样跳回）；`#/overview` 已删，按未知页面落回 `#/subs`
- 首页与登录入口（10-20）：服务端在入口页 `#root` 前给了首页片段（`home.ts` 的 `hasServerHome`，模板在 `panel/internal/pkg/webapp/home.go`）时，确定未登录（`useSession()` 为 signed-out；恢复中、暂时连不上都不露首页）、地址没有页面（`''` / `#` / `#/`）、不是邀请链接或快捷 / 邮件登录 → `#root` 不渲染、露出首页；`#/login`、`#/register`（`entry-links.ts` 的 `LOGIN_PATH`、`REGISTER_PATH`、`authTabFromPath`）进登录页对应页签（`AuthPage` 按页签做 key 重挂）；其余地址未登录照旧是登录页；退出登录（含令牌失效被清）时地址是空地址才 `navigate('/login')`，停在别的页面地址上不动（重新登录后回到原页）。显隐只经 `<html data-home="off">`（`home.ts` 的 `setHomeHidden`，`core/theme-boot.js` 首帧前先按登录标志 / hash / 邀请码打一次），样式在全局的 `home.css`。没有片段（vite dev、首页开关关着）时空地址直接是登录页
- 外来链接不能用两段式路径（public 网关根下有订阅通配）
  - 邀请链接用 `/?invite=CODE`，渲染前就取走
  - 快捷登录链接用 `#/quick-login/<token>`，加载时即消费并抹掉
  - 邮件登录链接用 `#/mail-login/<token>`（`entry-links.ts` 的 `mailLoginTokenFromHash`），同样加载即消费并抹掉，失败落到登录页「用邮件里的链接登录」子页并显示原因；带 `?invite=` 打开门户时上报一次邀请访问（`POST v1/invite/visit`，失败忽略）
  - 登录页读公开的 `v1/signup-config`：`mail_link_login` 为 true 才在登录按钮下给「用邮件里的链接登录」入口；`captcha` 非空时注册第 1 步、找回第 1 步、邮件登录第 1 步、口令登录渲染人机验证（`ui/Captcha.tsx` 按需加载第三方脚本，不写内联脚本；口令登录的 action 是 `login`，验证码错的 422 `fields.captcha` 显示在验证部件下面，不与「邮箱或密码不正确」混；页面打开后才被开启人机验证、页面没有部件时提示刷新；注册完成后的自动登录：v3 再取一次 `login` 令牌，v2 / Turnstile 的令牌在第 1 步已用掉，回登录页让用户自己解）。后台登录页（`admin/LoginPage.tsx`）登录前读公开的 `v1/login-config`（只有 `captcha`），同样挂部件、同样 action `login`；部件的主题跟 `<html data-theme>`，`email_suffixes` 非空时邮箱框提示可用后缀
  - 生成与识别的格式只写在 `entry-links.ts` 一处
- 登录页（10-16 样稿 v5）：站点名与标语、公告、白卡片、页脚写注册方式；卡片里登录 / 注册两个页签（`v1/site-config` 的 `registration_mode` 为 closed 时注册页签整个藏掉，带邀请码打开也落到登录）；邀请码只有 invite_only 必填，open 模式下填了无效码的 403 落在邀请码框；邮件链接登录、快捷登录是登录按钮下的次级入口，找回密码从「忘记密码？」进，三者都是带返回的子页；后台关邮箱验证时注册只有一步
- 快捷登录只收已登录设备在账号安全页生成的链接或令牌（保留规则 1，与设计稿不同）
- 外观：生效主题的颜色经 CSSOM 写到 `<html>`，不注入 `<style>`
- 站点名取 `GET v1/appearance` 的顶层 `site_name`（系统设置 `site.name`），不读主题 branding；标语才取生效主题（主题 Logo 已删，10-21；外框的 Logo 是站点名展示字体加绿点）。服务端下发入口页时已把站点名写进 `<title>`，`useAppearanceTheme` 接口回来后照样同步 `document.title`
  - 键的白名单是 `styles/design-tokens.ts` 的 `COLOR_TOKENS`
  - 深色模式的品牌色不存主题、由浅色品牌色现算（`styles/brand-palette.ts`）
- 外框与页面共用同一个查询键的读接口，schema 必须是全字段，各处经 `select` 取自己要的部分
  - 涉及 `queries.ts` 的 `SUBSCRIPTIONS_KEY`、`COMMISSION_KEY`、`PENDING_ORDERS_KEY`（`v1/orders?status=pending_payment`，侧栏订单计数与我的套餐页的待支付横条共用）、`['portal','me']`、`['portal','balance']`
  - 页面不要另开键，也不要收窄这些 schema
- 多条订阅时，主订阅取 `pickPrimary`：生效订阅里 `current_period_end` 最晚的那条。账户菜单与「我的」页的套餐 chip、选购页都按它
- 未读数没有 SSE 推送，按契约 60 秒轮询一次 `limit=1`
- 门户外框（`*.module.css`）窄屏只用 960 与 640 两个断点，外框的手机布局都在 959 以下；大屏另有 1800 / 2300 两档只加宽内容列（见上一条）

## 门户界面（skin，2026-11-04）：classic 与七七云

- 生效主题的 `skin`（`portal/skin.ts`，`GET v1/appearance` 的 `theme.skin`）决定外框：`classic` 是上面写的左侧导航外框；`qiqiyun` 是 `portal/skins/qiqiyun/Shell.tsx` 的顶部胶囊导航（手机底部悬浮标签栏五项：仪表盘 = 我的套餐、商店 = 选购、邀请 = 邀请返利、文档 = 帮助中心、更多 = `#/me`，订单、钱包、消息、工单、账号安全从「更多」进，`navOwner` 管高亮；七七云外框 `useShellRoute(false)`，`#/me` 桌面也可用）。页面组件两套共用，外观差异靠 `<html data-skin="qiqiyun">` 下的样式。
- `data-skin` 由 `useSkin()` 写（classic 不写属性，现有样式一条不受影响）；`App.tsx` 在界面确定前不画（接口没回来、`localStorage` 的 `pandora-portal-skin` 缓存也没有时返回 null，一次请求的事），接口失败按 classic；`main.tsx` 冷启动按缓存预载对应外框分包。守卫：`portal/skin.test.ts`、`tests/xss-sinks.test.ts`（缓存键只存 `classic` / `qiqiyun`）。
- 七七云的全局覆盖在 `portal/skins/qiqiyun/skin.css`（覆盖 `roles.css` 里门户的角色令牌：控件高度、圆角、品牌实心按钮、弹窗；按钮投影用中性色，保留外框已有的中性半透明表面），三套 skin.css 都由 `skin.ts` 静态 import、随主样式表下发（11-09 起；原来按界面动态 import，三个加载桩把首屏 JS 顶过预算，CSS 晚到还会让登录页先画缺省色；CSS 预算余量大）；外框自己的样式在 `Shell.module.css`。要让某一页在七七云下长得不一样：在那一页的 module.css 里加 `:global(:root[data-skin='qiqiyun']) .类名 { … }`，不改 classic 的规则，不复制页面逻辑。
- 七七云照 ez-theme（2026-11-09，用户定「换色 + 底纹 + 仪表盘」）：`skin.css` 自带 ez-theme 的蓝（`--brand` 浅色 `#2d55ff`，深色另一组，中性色去掉绿调）、页面底是三团淡彩光斑（`--page-bg` 的 radial-gradient，`.app` 上 `background-attachment: fixed`）、卡片半透明白 + 16px 圆角（`--lift` 换成细线 + 淡投影）。**默认主题会把整套森林绿令牌原样下发**，门户写成 `<html>` 行内样式会盖掉皮肤的蓝，所以 `appearance.ts` 的 `pickThemeTokens` 在界面是七七云时跳过与内置默认值（`design-tokens.ts` 的 `COLOR_TOKENS`）相同的令牌、浅色品牌色没改过就不推导深色；管理员改过的颜色照写、照样优先（守卫 `portal/portal.test.ts`）。标题卡在我的套餐写「欢迎回来」、更多页写「更多功能」（`Shell.tsx` 的 `TITLES`）；商店顶部四张固定文案的卖点卡（`plans/index.tsx` 的 `FEATURES`，`Plans.module.css` 只在七七云下画，`aria-hidden`）；「更多」页（`#/me`）的三格与分组行在七七云下变成带图标方块的网格卡（`Me.module.css`）。我的套餐的公告板 / 四格 / 官方 App 两套界面共用，见 screens-portal-subs.md。
- 七七云账户菜单与 classic 同口径：打开后首项聚焦，方向键与 Home / End 切项，Esc 收起并回到账户按钮，Tab 收起，不靠鼠标才能使用。
- 三份外框（classic `Shell.tsx`、`skins/qiqiyun/Shell.tsx`、`skins/sidebar/Shell.tsx`）共用 `portal/shell-route.ts` 的 `useShellRoute`（解析页面、规范地址、换页回顶、返回步数）。
- 行为与数据的公共部分在 `portal/shell-common.tsx`（2026-11-12 批 4 的 4.8）：`useDesktop`（≥ 960）、`useShellData`（设备上报、账号、余额、待付笔数、未读数、本入口唯一一条 `useRealtime`）、`useHeadSlot` + `ScreenOutlet`（页标题与插槽、错误边界、页面挂载）、`navCount` + `NavCount`（订单 = 待付、消息 = 未读，99+，`aria-hidden`）、`ThemeToggle`（七七云与左侧栏的明暗按钮）、`useAccountMenu`（账户菜单的开合、点外面 / Esc / Tab / 换页收起、方向键与 Home / End，按钮上按上下键直接打开；返回 `triggerProps` / `menuProps` 展开到外框自己的按钮与容器上）。外框只管「长什么样」：标记、类名、样式文件、导航项与文案。改账户菜单键盘、取数或角标口径只改这一处，三份外框一起生效；新加一套外框也从这里取，不再复制。守卫：`portal/shell-common.test.tsx`（角标）、浏览器用例。

## 门户界面第三、四套（2026-11-09）：Vitayr 与 aurora

- `skin.ts` 的 `SKINS` 是四个值 `classic / qiqiyun / vitayr / aurora`；外框按 `portal/skins/index.ts` 的 `SHELLS[skin]` 表取（`ShellLoader` + `preloadShell`），`App.tsx` 与 `main.tsx` 都查这张表，加皮肤只登记这里，不再在两处写 if。
- Vitayr 与 aurora 共用 `portal/skins/sidebar/Shell.tsx`（照 Xboard 这两套主题的布局）：左侧固定栏 232（Logo、`<nav aria-label="主导航">` 按 `SIDE_GROUPS` 三组、`pages.ts` 的 `PAGE_ICONS` 给图标，第二、三组可带组名 `GROUP_LABELS`，aurora 原版有组名，Vitayr 由 CSS 藏掉）+ 顶栏（手机汉堡、`‹ 返回`、页名 h1、明暗按钮、账户菜单：钱包 / 账号安全 / 退出登录，键盘行为与 classic 同口径）+ 内容列（`WIDE_PAGES` 1200，其余也 1200 以内随页面）。手机（≤ 959）侧栏变 272 宽抽屉（遮罩、Esc、换页关闭，收着时 `inert`），**没有底部标签栏**，`useShellRoute(true)` 把 `#/me` 落回我的套餐。
- 颜色与圆角由各自的 `skins/{vitayr,aurora}/skin.css` 给，外框样式只读皮肤变量 `--side-bg / --side-border / --side-on-bg / --side-on-fg / --side-hover / --side-radius / --top-bg`（缺省回落到通用令牌）：Vitayr 白栏 + 藏青（`--brand #3d5a99`）实心选中块、卡片 1px 细线无投影、圆角 7；aurora 主色 `#1890ff`、圆角 8，深色组侧栏比页面更深（`#212529`）、选中项浅一级灰块，用户没存过明暗偏好时按深色（`useSkin` 调 `core/theme.ts` 的 `presetTheme('dark')`：只改 `<html data-theme>`、不写存储，不然切回别的界面后用户还一直是深色；`hasStoredTheme` 判有没有选过）。`core/theme-boot.js` 首帧前也按 `pandora-portal-skin` 缓存写 `<html data-skin>`（只认三个非 classic 的固定值），缓存是 aurora 且没选过明暗就先按深色画，不闪白；守卫 `tests/theme-boot.test.ts`「cached portal skin」。两套内置主题 tokens 为空，`appearance.ts` 在非 classic 下跳过与默认值相同的令牌，皮肤颜色才露得出来。
- 卡片圆角走 `--card-radius`（缺省 20 / 手机 18）与 `--card-radius-sm`（缺省 16），各页 module.css 已改成 `var(--card-radius, 20px)` 写法；皮肤整体收紧只改这两个变量，不逐页覆盖。页面差异照七七云的写法 `:global(:root[data-skin='vitayr']) .类名`：Vitayr 的公告板是品牌色渐变横幅带「公告」红标（`Dashboard.module.css`），「这一份」操作块是藏青底浅色行（`Copy.module.css` 的 `.side` / `.sideRows`，照它仪表盘的「捷径」块）；`kit/Btn.module.css` 里这两套与七七云同为实心 hot、描边 soft。
- 后台：`content/schemas.ts` 的 skin 枚举四个值、`theme.ts` 的 `themeSkinLabel`（「Vitayr 界面」「极光界面」）、假后端 `dev/mock/admin/content.ts` 种两套内置主题；后端见 module-appearance.md 迁移 00120。

## 门户设备特征上报（2026-11-10 第 3 批 d）
- 三个门户外框（classic `Shell.tsx`、`skins/qiqiyun/Shell.tsx`、`skins/sidebar/Shell.tsx`）挂上时各调一次 `portal/device-probe.ts` 的 `useDeviceProbe()`（经 `shell-common.tsx` 的 `useShellData`）：同一页面加载只报一次 `POST v1/me/device`（平台、屏幕「宽x高@倍率」、核数、IANA 时区，`collectDevice` 按后端 `deviceKey` 的格式清洗，不认的值置空），失败静默、不重试、不存任何东西。它在外框分包里，不进登录前的主包。后台「关联团伙」用它，见 module-identity.md。

## 后台实时断开提示（2026-11-13 批 8.2）
- `Shell.tsx` 拿 `useRealtime(true)` 的状态交给 `RealtimeNotice.tsx`：Topbar 下一条吸顶窄条（桌面 top 0，窄屏吸在 52 高顶栏下），`unavailable`（4xx 停下、不再连）立刻出「实时更新已停止，页面数据不会自动刷新」；`connecting / reconnecting` 一段持续满 15 秒（`realtime-notice.ts` 的 `STALL_MS`）才出「实时更新连接中断，正在重连；页面数据可能不是最新」，抖几秒不出；右边「刷新数据」= `queryClient.refetchQueries({ type: 'active' })`，不整页刷新；连回来自动消失（重连本身由失效器全量重拉）。判定是纯函数（`realtime-notice.test.ts`），组件只计时与摆放（一段连不上算一个 episode，计时器只给这一段标「已久」，不在渲染里读时钟）。门户不加（用户 11-13 同意：门户靠实时的只有工单与消息，轮询兜底）。
