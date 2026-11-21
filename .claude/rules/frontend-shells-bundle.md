---
paths:
  - "panel/frontend/src/admin/main.tsx"
  - "panel/frontend/src/admin/App.tsx"
  - "panel/frontend/src/admin/LoginPage.tsx"
  - "panel/frontend/src/admin/ShellLoader.tsx"
  - "panel/frontend/src/admin/site-name.ts"
  - "panel/frontend/src/admin/site.ts"
  - "panel/frontend/src/admin/screens/index.ts"
---

# 面板前端：后台外框的分包、预取与登录前文件

## 后台（src/admin）

- 首屏分包（10-20，后台与门户同口径）：两边 `App.tsx` 都不静态 import `Shell`，经各自的 `ShellLoader.tsx` 懒加载。它是 `shell/ShellLoader.tsx` 的 `createShellLoader(load, 文案)` 的薄封装：整页边界，分包取不到时提示刷新（`shell/chunk-error.ts` 判定）；`main.tsx` 有登录标志（`tokens.hasSessionHint()`）时调 `preloadShell()` 预取。外框的「改写成规范地址」effect 改写前先核对 `window.location.hash`：这次渲染的地址已过时就不改，免得外框晚挂上时拿旧地址把刚跳的新地址盖掉（10-20 CI 的 C3 就是这样挂的）
  - 开机预取当前页（11-08 性能批）：有登录标志时 `main.tsx` 同时调各自 `screens/index.ts` 的 `preloadScreen(location.hash)`，按地址取当前页 / 模块的分包（门户未知地址按我的套餐，后台认不出的模块按仪表盘），与恢复登录并行，不再等外框渲染到页面才开始下。外框、两边的页面登记表都经 `shell/preloadable.ts` 的 `preloadable(load)`：分包已取回时直接渲染，不经 `React.lazy`——lazy 第一次渲染总会挂起一次，挂起触发 React 约 300ms 的骨架节流，外框与页面的查询跟着晚发（本机假后端 h2 实测七页数据到齐 1290 → 995 ms）。`screens/index.ts` 只有动态 import，`main.tsx` 可以 import 它（不 import 具体页面目录）。
  - 冷启动的门（11-09）：`main.tsx` 写 `preloadShell(preloadScreen(location.hash))`，把当前页分包的 promise 交给外框加载器。恢复登录比分包先回来时，`ShellLoader` 先直接画占位（不经 Suspense），等外框与当前页两个分包都有结果（失败也算，交给边界）再挂外框。理由同上：经 Suspense 挂起就有约 300ms 的骨架节流，线上冷启动瀑布里分包到齐后接口空等约 0.2 秒（本机假后端复现：分包 1.00 s 到齐、接口 1.21 s 才发 = 恢复登录 0.91 s + 0.3 s）。没调 `preloadShell` 的路径（刚登录进来）照旧经 Suspense。
  - 后台外框的「空闲预取其余模块」（`preloadScreens`）挂上后先等 3 秒（`PRELOAD_AFTER_MS`）再逐个取，不和首屏的页面分包、字体、接口抢带宽（线上冷启动瀑布里它把当前页拖慢约 0.7 秒）。
  - 数据预取（11-21）：外框挂上约 4 秒后（`PRELOAD_AFTER_MS + 1000`），`screens/index.ts` 的 `prefetchScreenData` 经动态 import 取各模块的 `prefetch.ts`，把该模块首屏数据取进查询缓存（现在只有节点列表，`nodes/prefetch.ts`，与 `useNodes` 共用 `NODES_LIST_KEY` / `fetchNodesList`）；实时事件照常按主题失效。要加别的模块：导出同键同取数函数，在 `prefetchScreenData` 里加一行动态 import；有筛选参数的列表键对不上就别预取。外框同时调 `installSnapshot`（首屏快照，见 frontend-core.md）。
  - 登录前的骨架（`BootSkeleton.tsx` 与 `admin/index.html` 静态那份同形）画侧栏品牌与搜索 + 导航行、标题与副标题、五格指标、一张宽卡和两张并排卡；改一处要同改另一处与 `styles/boot.css`。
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

> 从 `frontend-shells.md` 拆出，按路径单独加载，文字未改。
