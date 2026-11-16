---
paths:
  - "panel/frontend/src/portal/skin.ts"
  - "panel/frontend/src/portal/skin.test.ts"
  - "panel/frontend/src/portal/skins/**"
  - "panel/frontend/src/portal/appearance.ts"
  - "panel/frontend/src/portal/shell-common*"
  - "panel/frontend/src/portal/shell-route*"
---

# 面板前端：门户的界面皮肤与外框共用部分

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

> 从 `frontend-shells-portal.md` 拆出，按路径单独加载，文字未改。
