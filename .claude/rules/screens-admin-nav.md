---
paths:
  - "panel/frontend/src/admin/modules.ts"
  - "panel/frontend/src/admin/nav-icons.ts"
  - "panel/frontend/src/admin/screens/index.ts"
  - "panel/frontend/src/admin/screens/security/index.tsx"
  - "panel/frontend/src/admin/screens/setup/**"
---

# 后台页面通用约定：导航分组、页签归属与上线清单

- **11-25 侧栏分组改成 Xboard 官方管理端的四块（用户定「按照你的来」，依据是 `xboard-admin-dist` 的中文语言包 nav）**：仪表盘 ‖ 用户管理：用户、工单 ‖ 订阅管理：套餐、订单、优惠与礼品卡 ‖ 分销：分销（我们独有）‖ 节点管理：节点、服务器、订阅下发 ‖ 系统管理：支付、公告与知识库、设置 ‖ 底部：安全。只改 `modules.ts` 的 `group` 与 `NAV_GROUPS`，模块、页签、地址都没动；下面 11-10 一条里的「经营 / 网络 / 系统」分组由这一条取代。

- **11-10 后台全盘重做第二批：按对象一级平铺**（用户认可样稿 `dev/prototype/admin-v5.html` 后落地，取代下面 11-07 / 11-02 的分组）：侧栏 仪表盘 ‖ 经营：用户、订单、套餐、优惠与礼品卡、工单、公告与知识库 ‖ 网络：节点、服务器、订阅下发 ‖ 系统：支付、设置 ‖ 底部单列（`modules.ts` 的 `NAV_FOOT`，账户区上方、与分组隔一条线）：安全。分组里每个模块页签 ≤ 4（设置例外，6 个），没有第三层子页（安全中心 11-10 第五批已收成 4 页，页内分段 ≤ 4，见下一条）。模块键的变化：`setup` 并进 `system` 的页签 `setup`（页面仍在 `screens/setup/`，`system/index.tsx` 接）；新增 `servers`（`/servers`、详情 `/servers/<id>`，`DETAIL_ROUTES` 登记模块名）、`subscription`（`/subscription`）、`payment`（`providers` / `commission`）三个只做分发的薄模块（`screens/<模块>/index.tsx` 引 nodes / billing / marketing 目录里的现成组件；`tests/admin-module-registry.test.ts` 的 `SHARED` 表把它们的接口扫描与假后端文件映射回原模块，不另建假后端）；`nodes` 只剩 节点 / 权限组 / 路由、默认落在节点；`billing`（标题「订单」）只剩 订单 / 待处理到账 / 收入调整；`marketing`（标题「优惠与礼品卡」）只剩 优惠券 / 礼品卡；`users` 多页签 `signup`「注册与邀请」（`SignupGrowth` 在上、`SignupSecurity` 在下）。旧地址全部进 `LEGACY_TABS`（`/nodes/servers`、`/nodes/subscription`、`/setup`、`/billing/{providers,commission}`、`/marketing/{commission,signup,protect}`、`/security/signup`），守卫 `admin.test.ts`；内部链接已改写成新地址（`Commission.tsx`、`ServersTab`、`ServerDetailPage`、`NodeDetailPage`、`diagnose.ts`、`DomainsCard`、dash `model.ts` / `Trend.tsx` / `SetupHint`），Go 上线清单的 `module` / `tab` 同步（`report/service/setup.go`）。侧栏徽标拆开：订单 = 超时未支付，支付 = 提现待审核（`tasks.ts`）。**每页一行副标题**：`page-help.ts` 的 `PAGE_SUBTITLE`（键同 `PAGE_HELP`），外框画在标题下（`Shell.tsx` 的 `.sub`），`admin.test.ts` 要求外框画页头的每个页签都有一句、≤ 32 字；段落说明仍进「?」。叫法暂未改（权限组、待处理到账、收入调整照旧），候选清单等用户定。
- **11-10 后台重做第五批：安全中心 4 页 + 原因全部选填 + 行末动作推到其余模块**：
  - 安全中心（`modules.ts` 的 `MODULES.security.tabs`）：待处理 `todo`（分段 行为判定 / 案件 / 风控 / 溯源）、防御 `protect`（订阅 / 网站 / 节点〔节点防御总览 + 节点开关同一页〕/ 设置〔防御设置 + 降级开关同一页〕）、名单 `lists`（名单 / 节点规则 / 节点豁免）、日志 `logs`（访问日志 / 审计日志）；分段登记在 `SUBPAGES`，专业分析面放页底「高级」折叠（`ADVANCED_PANES`：名单页的 IP 归属、探测路径，日志页的来源排行；地址 `#/security/lists/geo` 打开时折叠展开、分段仍显示默认子页，`advancedPaneOf` / `helpPaneOf`）。`screens/security/index.tsx` 按「页签/子页」分发。旧地址（11-07 的 6 页签 18 子页、更早的 `/defense/*`、`/security/{trace,access,audit,switches,...}`）全部进 `LEGACY_TABS`，守卫 `admin.test.ts`。
  - 原因改选填（第三批「原因只在涉钱处必填」延伸到防御与名单）：guard 的 `PUT guard/settings` / `POST guard/rules` / `DELETE guard/rules/:id`、案件停用，node 防御的开关、池覆盖、策略、规则增 / 确认 / 撤销 / 删、豁免增删，后端只拦超长（≤200 字），空串放行、审计照写（`reason` 为空串）；前端标签「原因（选填，写进审计）」、hint「选填，最多 N 字」（`guard/logic.ts` 的 `reasonProblem`、`defense/rules.ts` 的 `buildRuleBody` / `buildWriteReason` / `buildPolicyBody`、`defense/logic.ts` 的 `buildSettingsBody` / `buildGroupBody`、`defense/exempt.ts`），假后端同口径。后端见 module-security-http.md「防御中心」与 module-node.md「防御开关与修改原因」。
  - 行末直接动作推到套餐（「编辑」+ ⋯）、优惠券（「详情」+ ⋯）、服务器（「详情」+ 条件主按钮 + ⋯），菜单里不再重复露出来的那一项；权限组卡片本来就是直接按钮，工单行本身就是动作，不加。写法同用户列表：`.rowActs` inline-flex + `.rowLink`（28 高、13px、≤639 隐藏）。
  - 空状态插图：kit 的 `EmptyArt({ module })` 画该模块在侧栏里的同一枚图标，交给 ui `Empty` 的 `icon` 槽；只用于「还没有 X」的首屏空状态（用户、套餐、订单、工单、礼品卡模板、公告、知识库、节点、服务器、权限组、支付渠道、钩子、审计），筛选不中、读取失败不加。后台 CSS 里不再写 `var(--x, #色值)` 这种回退（令牌总是有定义）。
- 导航分组与页签归属（2026-11-02 用户定，参考 Xboard 的后台骨架；全部功能保留，只挪位置；**已被上面 11-10 取代，留作背景**）：
  - **11-07 改版（用户定「按你建议来」，取代下面 11-02 的分组与防御、安全两个模块的说法）**：侧栏分组 仪表盘 / 日常（工单、用户、订单与收款、套餐）/ 运营（营销、公告与知识库）/ 网络与安全（节点与服务器、安全中心）/ 设置（系统设置、上线清单）。`defense` 模块已并入 `security`「安全中心」，6 个页签：请求防御 / 风险与案件 / 名单与来源 / 节点防御 / 日志 / 设置与开关。页签里的同类功能用页内分段切换（`modules.ts` 的 `SUBPAGES`，子页放地址里页签之后，如 `#/security/risk/behavior`；`subPageOf` 取当前子页，没给或不认识取第一项）；`screens/security/index.tsx` 按「页签/子页」分发到 `screens/guard`、`screens/defense`、`screens/security` 里原有的页面组件。帮助「?」键、页签徽标键也按这个写：`PAGE_HELP['security:risk/behavior']`（没有子页帮助时回落到页签），`guardBadges` 的页签数字挂在 `security:risk`、分段数字在 `subs`。旧地址 `/defense/*`、`/security/{trace,access,audit,switches}` 由 `LEGACY_TABS` 改写（值可带子页），守卫在 `admin.test.ts`；带查询串的内部链接要直接写新地址，跨模块改写会丢查询串。
  - 11-02 的分组（已过期，留作背景）：
  - 分组：（无标题）仪表盘 / 用户与客服（用户、工单、公告与知识库）/ 销售与财务（套餐、订单与收款、营销）/ 网络（节点与服务器、节点防御）/ 系统（系统设置、安全与运维）。分组与页签都登记在 `admin/modules.ts`。
  - 挪过位置的页签：佣金与提现 营销 → 订单与收款（`/billing/commission`，页面组件仍在 `screens/marketing/`，由 billing 引入）；注册防护 安全与运维 → 营销（`/marketing/protect`，原 tab 键 `signup` 与营销自己的 `signup` 重名，所以改键 `protect`）；主题与插槽 内容与外观 → 系统设置（`/system/theme`，系统设置模块原名「通知与插件」）。`content` 模块改名「公告与知识库」，只剩公告、知识库。
  - 旧地址由 `modules.ts` 的 `LEGACY_TABS` 在 `resolveRoute` 里改写（后面的路径段保留，外框再 replace 成规范地址），守卫在 `admin.test.ts`。以后再挪页签照这里登记，不要直接丢旧地址。
  - 节点与服务器的页签按上机器的顺序：服务器 → 节点 → 权限组 → 路由 → 订阅下发，模块默认落在服务器；安全与运维按 风控 → 溯源总览 → 访问日志 → 审计日志 → 降级开关，默认落在风控。
  - 侧栏徽标：订单与收款合并「超时未支付订单」与「提现待审核」两项（`tasks.ts` 的 `navBadges`）。

- 上线清单（`screens/setup/`，模块 `setup`，工作台分组，无页签）：读 `GET v1/dashboard/setup`，按必做 / 建议 / 可选分三组，每项给状态点、原因与「去设置」链接（`model.ts` 的 `itemPath` 用 `modulePath`，后端给了不认识的模块就不画链接）。仪表盘顶部的 `SetupHint` 在必做与建议还有没配好的项时出一行提示。查询键 `['admin','setup']`，没有实时事件，靠 `staleTime` 15 秒与窗口聚焦重取。

> 从 `screens-admin.md` 拆出，按路径单独加载，文字未改。
