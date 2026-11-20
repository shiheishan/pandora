---
paths:
  - "panel/frontend/src/admin/Shell.tsx"
  - "panel/frontend/src/admin/Sidebar.tsx"
  - "panel/frontend/src/admin/Topbar.tsx"
  - "panel/frontend/src/admin/scale.ts"
  - "panel/frontend/src/admin/modules.ts"
  - "panel/frontend/src/admin/tasks.ts"
  - "panel/frontend/src/admin/nav-icons.ts"
  - "panel/frontend/src/admin/page-help.ts"
  - "panel/frontend/src/admin/PageHelp.tsx"
---

# 面板前端：后台外框的布局、徽标与大屏适配

## 后台（src/admin）

- 外框布局（样稿 `dev/prototype/admin-v4.html`，av4 落地）：`Shell.tsx` 是两栏网格（侧栏 232 + 主区），页面随文档滚动；**桌面（≥ 960）没有顶栏**
  - 侧栏（`Sidebar.tsx`，`id="admin-sidebar"`，`position: sticky` 贴顶，z-index 20 让侧栏里的弹层盖住内容）自上而下：环形 Logo + 站点名（不放版本号、构建号、dev 之类的徽标，登录页也不放：用户 2026-11-03 定「产品里不用测试显示」；构建常量 `__APP_RELEASE__` 随之删了）；搜索框（点开 ⌘K，显示 ⌘K 提示）；`<nav aria-label="主导航">`（浏览器测试的入口，不要改）——照 `NAV_GROUPS` 分组（第一组标题为 null 不画组名：仪表盘 / 经营 / 网络 / 系统，11-10 起，见 screens-admin.md 第二批一条），`nav` 是纵向 flex，`NAV_FOOT`（安全）用 `margin-top: auto` 推到导航区底部、上面一条线；工单提醒卡（`tasks.ts` 的 `ticketAlert`，仪表盘与工单页不显示，点进工单的待处理筛选 `?f=todo`，与卡上的数同口径）；账户区：头像 + 名字（ui `Menu` 向上弹出：名字 + 邮箱、我的订阅、修改密码、两步验证（`TwoFactorDialog.tsx`，2026-11-13 批 7）、绑定 Telegram、外观「浅色 / 深色」choice、界面大小、退出登录），旁边「打开用户端」（新标签，地址是主域名的根：`site.ts` 的 `portalUrl`，读 `v1/settings/site` 的 `url`，空就 `url_fallback`，与后端 `SiteURL` 同口径；没加载或不是 http(s) 才退回 `../`。2026-11-12 起，原来写死 `../` 在后台与用户端不同域时会打开后台域名的根）与主题切换两个图标按钮
  - 导航徽标（`navBadges`）：工单（红，`hot`）、订单 `orders_pending_stale`、支付 `withdrawals_pending`（11-10 起两个模块各一个数，不再合并）、节点 `nodes_offline`；数字 `aria-hidden`，不进链接的无障碍名称（浏览器用例按精确名点导航）；每个徽标带 `label`，挂在数字的 `title` 上写清数的是什么（「待处理工单 N 个」「超时未支付订单 N 个：下单超过 M 分钟还没到账，与「待处理到账」无关」「提现待审核 N 笔」「离线节点 N 个」）——订单与收款下的「待处理到账」是钱到了没对上订单，与徽标口径不同（10-21 测试员对错过）
  - 页签上的数字（2026-11-03，`tasks.ts` 的 `tabBadges`，`Shell.tsx` 画在页签栏）：把侧栏徽标拆回各页签，加起来就是侧栏那个数——订单与收款 = 「订单」页签（超时未支付）+「佣金与提现」页签（提现待审核）；节点与服务器 = 「节点」页签（离线）；分销 = 「申请审核」页签（待审申请，`reseller_applications`，侧栏「分销」同一个数，11-20 补；用 60 秒轮询刷新，没有实时主题）；为 0 不画；数字 `aria-hidden`、悬停写清口径（同侧栏徽标，浏览器按页签精确名点击不受影响）。「待处理到账」没有数字：它与侧栏徽标是两回事。新增会进侧栏徽标的待办要同时决定它落在哪个页签。
  - 大屏适配（2026-11-03，`admin/scale.ts`，用户：「分辨率不适配、左边太小、空间没用好」「中间内容太大，到 1 倍」）：**主内容与侧栏分开放大**。内容列宽 = `clamp(1120px, 72vw / --ui-zoom, 1680px)`，窄屏仍是 1120，屏越宽越宽；主内容整体放大用 CSS `zoom`（`<html>`，`--ui-zoom`），侧栏另在自己身上再 `zoom: var(--side-zoom)`（物理宽 ≥ 1800 的大屏 `SIDEBAR_BOOST` = 1.15，其余 1），网格第一列写 `calc(232px * var(--side-zoom, 1))`，侧栏高度与所有 vh 要把两层 zoom 一起除掉。`Shell` 挂载期间按「界面大小」偏好写到 `<html>`，卸载（退出登录）时还原，登录页与用户端不放大。偏好在账户菜单里 自动（后面写主内容当前倍数）/ 标准 / 大 1.25 / 特大 1.5 / 超大 1.75 / 最大 2，存 `localStorage` 的 `pandora-admin-scale`，只存这六个固定字符串。自动档按**物理像素**（CSS 宽度 × `devicePixelRatio`）定主内容总放大：2K（≥2400）1.2、4K（≥3600）1.5，1K 及以下不放大，再除以系统缩放比例扣掉系统已放大的部分（`TOTAL_SCALE_TIERS`、`autoScale`；取 0.05 的整数倍，差不到 4% 不动）——4K 屏系统缩放 100% 放大 1.5、125% 放大 1.2、150%（最常见，用户这台）及以上不放大；用户 11-03 先后试过主内容 1.0（字小）、1.35、1.15 都嫌大，最后定主内容 1 倍、侧栏 1.15。浏览器自己的页面缩放同样算进 dpr，只会补不足。**zoom 会把 vh 一并放大**，后台与共用 `ui/Modal` 里所有 `vh` 一律写成 `calc(100vh / var(--ui-zoom, 1))`（`--ui-zoom`、`--side-zoom` 在 `styles/tokens.css` 声明缺省 1），侧栏里的再除 `--side-zoom`；新写 vh 要照这个写。弹层（菜单、对话框）放大后位置已验证正确；以后新加依赖 `getBoundingClientRect` 再写回 fixed 坐标的浮层要在放大档下试一遍。
  - 侧栏收起成图标栏的功能与 `pandora-admin-sidebar` 存储键已删，不再恢复
  - 窄于 960（`useMedia('(max-width: 959px)')`）：主区顶上一条 52 高的手机顶栏（`Topbar.tsx`：汉堡「打开导航」+ 页名 + 操作插槽），侧栏变成 272 宽的抽屉：遮罩、Esc、换页、点遮罩关闭，收着时 `inert`
  - 页头由外框画（`Shell.tsx`）：20px 模块名 + 计数插槽（同一行），下面一行 13.5px 副标题（`page-help.ts` 的 `PAGE_SUBTITLE`，11-10 起）+ 弹性空白 + 「?」（`PageHelp.tsx`，32 的图标按钮，悬停或聚焦展开阴影卡片，手机隐藏）+ 操作插槽；下面是页签栏（ui `Tabs`）。内容列最宽 1120、页边距 28 / 32 / 72（手机 24 / 16）
  - 插槽：外框把计数格与操作格的元素经 `kit/PageActions` 的 `PageActionsProvider` 交下去，页面用 `PageActions` / `PageCount` portal 进来（照门户 `PageHeadAside` 的做法）。手机（≤ 639，`useMedia('(max-width: 639px)')`）页头标题行整行隐藏，操作格换成顶栏右侧那格（`Topbar` 的 `actionsRef`），按钮压到 30 高
  - 三种外框模式（`modules.ts`）：详情 `isDetailRoute(module, tab, rest)`（`DETAIL_ROUTES` 登记的「模块:页签」且 rest 非空；不能写成「任何 rest 非空」，路由页把 rest 当范围用）——不画页头与页签栏；全幅 `fullBleed`（工单）——不画页头与页签栏、内容区无边距，给页面一块 `100vh`（窄屏减 52）的纵向 flex 容器；自画页头 `ownHead`（仪表盘）——不画标题行
  - 模块图标与外框图标在 `nav-icons.ts`（Hugeicons Pro），新模块要同时登记图标

> 从 `frontend-shells.md` 拆出，按路径单独加载，文字未改。
