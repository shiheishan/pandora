---
paths:
  - "panel/frontend/src/portal/*"
  - "panel/frontend/src/portal/skins/**"
---

# 面板前端：门户的外框与皮肤

> 从 `frontend-shells.md` 拆出的小节，文字未改。其余规则在 `frontend-shells.md`；完整原文见 `docs/rules-history/`。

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
