---
paths:
  - "panel/frontend/src/portal/*"
  - "panel/frontend/src/portal/skins/**"
---

# 面板前端：门户的外框与皮肤

> 从 `frontend-shells.md` 拆出的小节，文字未改。其余规则在 `frontend-shells.md`；完整原文见 `docs/rules-history/`。
> 再按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 门户界面皮肤（classic / 七七云 / Vitayr / aurora）、三份外框共用的 `shell-common` → `frontend-shells-portal-skins.md`（`portal/skin*`、`skins/**`、`appearance.ts`、`shell-common*`、`shell-route*`）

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

## 门户设备特征上报（2026-11-10 第 3 批 d）
- 三个门户外框（classic `Shell.tsx`、`skins/qiqiyun/Shell.tsx`、`skins/sidebar/Shell.tsx`）挂上时各调一次 `portal/device-probe.ts` 的 `useDeviceProbe()`（经 `shell-common.tsx` 的 `useShellData`）：同一页面加载只报一次 `POST v1/me/device`（平台、屏幕「宽x高@倍率」、核数、IANA 时区，`collectDevice` 按后端 `deviceKey` 的格式清洗，不认的值置空），失败静默、不重试、不存任何东西。它在外框分包里，不进登录前的主包。后台「关联团伙」用它，见 module-identity.md。
