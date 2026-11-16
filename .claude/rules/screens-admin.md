---
paths:
  - "panel/frontend/src/admin/screens/**"
  - "panel/frontend/src/admin/kit/**"
---

# 后台页面通用约定

> kit 组件用法在 `screens-admin-kit.md`，防御模块页面在 `screens-admin-defense.md`，各按路径单独加载。

- 页面只改自己模块目录。`admin/screens/index.ts` 的 `SCREENS` 登记表：新建模块在这里登记，其余情况不动；后台权限只分有和没有，页面不按权限隐藏入口或按钮，新模块只在 `admin/modules.ts` 的 `MODULES` 登记（见 frontend-shells.md）。
- 页面内接口回 404 统一显示「不存在或已删除」（`ui/QueryView`），不提权限。
- 选中项、筛选、搜索、分页、抽屉标签都放在地址上（`rest` 路径段 + 查询串），刷新、分享、前进后退要落在同一处；改地址用 `core/router` 的 `navigate` / `href`，筛选类回写用 `replace`。
- 「打开某一条」的地址被外框引用，改路径时同步改外框：`/users/list/<用户id>`、`/billing/orders/<订单id>`、`/nodes/nodes/<节点id>`（⌘K 实体搜索，`admin/entity-search.ts`），再加 `/tickets/<工单id>`、`/nodes/servers/<服务器id>`、`/plans/<套餐id>`（实时事件，`admin/events.ts`）
- 模块内分层沿用：schemas（zod）→ queries / api（查询键前缀，写后按前缀整体失效）→ logic / model（纯函数，配单测）→ 组件；新逻辑放进纯函数层并补测试，组件只负责摆放。
- zod schema 按 Go 实际编码写严：无 omitempty 的字段必填，指针字段 nullable，omitempty 字段 optional，nil 切片 nullable 后归一成 `[]`；后端恒回的字段不要为它写降级分支，也不要为了「兼容」放宽 schema。
- 各模块的 schema（`schemas.ts` / `api.ts`）同时被 `panel/frontend/tests/mock-admin-<模块>.test.ts`（核对 dev 假后端）与 `tests/smoke/`（对真实网关冒烟）引用，改 schema 要连这两处一起跑、一起改。
- 写失败一律走 `admin/actions.ts` 的 `useFailure`，带幂等键的写把 `intent` 一并交进去；自己先处理某些 4xx（如 409 标到表单）的分支，在 catch 开头用 `endsIntent` 定键的去留。reauth 由外框常驻对话框接管，取消时静默，页面不另写。
- 幂等键一次用户意图一把（`useIntentKey().keyFor(指纹)`），改了请求体自然换新键；没挂幂等中间件的接口不带键。
- 跨模块共用的东西改之前先看引用方：
  - `billing/schemas.ts` 的订单列表行也是用户详情「最近订单」的形状（`users/api.ts` 从这里取）
  - `users/model.ts` 的 `ORDER_STATUS_VIEW` / `orderWhat` / `parseYuan` 与 `plans/model.ts` 的周期文案被订单页复用
  - `plans/api.ts` 的 `planOptionsKey` 给用户、内容两个模块各自查套餐目录，挂在 `PK` 下，套餐页写后一并失效
  - `users/api.ts` 的 `useUserGroups` 被套餐页（可见用户组）借用
- 10-16 起按设计稿显示效果还原：设计稿没显示的功能前后端一起删，安全项保留（见 redesign-2026-10-16.md）。
- 外框（样稿 admin-v4，详见 frontend-shells.md）：外框画页头——20px 标题（模块名）+ 可选计数 + 「?」帮助 + 操作插槽，下面是页签栏。「?」在标题行右侧（手机隐藏），读 `admin/page-help.ts` 的 `PAGE_HELP`，键是 `模块:页签`（没有页签的模块用模块名）。新页面或改页签时在那里补一条（`{label, sections:[{title, ordered?, items}]}`，items 是字符串或 `{term, text}`），`admin.test.ts` 核对每个键都落在真实页面上。
  - 页头按钮用 kit 的 `PageActions`（portal 进外框插槽，手机上外框自动换到顶栏右侧；按钮可随页签变：按 `tab` 决定渲染哪些），标题后的数字用 `PageCount value={n}`。页面不要自己再画模块标题。
  - 详情页（打开某一条）用 kit 的 `DetailPage`，并在 `admin/modules.ts` 的 `DETAIL_ROUTES` 登记（`isDetailRoute(module, tab, rest)`：登记的「模块:页签」且 rest 非空才算详情；现有 `users:list`、`billing:orders`、`nodes:nodes`、`nodes:servers`、`plans`）。详情模式下外框不画页头和页签栏，返回链接、标题、操作、详情页签都由 `DetailPage` 画。没登记的路径 rest 非空也照常画页头（如路由页把 rest 当范围用）。
  - 全幅模式：`MODULES` 上的 `fullBleed: true`（只有工单）——外框不画页头和页签栏、内容区无边距不限宽，页面拿到一块 `height: 100vh`（窄屏减去 52 顶栏）的纵向 flex 容器，自己画栏头铺满。
  - 自画页头：`ownHead: true`（只有仪表盘）——外框不画标题行，页面自己画问候语与「?」（可直接用 `admin/PageHelp.tsx` 的 `PageHelpTip` + `pageHelp('dash', null)`）。
- `admin/modules.ts` 的 `PENDING_TABS` 是「还没按新设计做出来」的页签，外壳给它们显示空状态；页面接好后从集合里删掉那一项。套餐模块没有页签，详情路径是 `/plans/<id>`（详情整页的页签接在后面：`/plans/<id>/<prices|pools|versions>`）。
- 颜色（2026-11-10 第四批换皮，样稿 admin-v5）：后台品牌色是深蓝 `--brand` #2b4ea2，`--accent` = `--brand` 给主按钮、链接、聚焦环、页签下划线、批量条；`--brand-soft` + `--brand-ink` 是「当前 / 选中」的一对（侧栏当前项、`FilterTabs` 选中、勾选行用 `--brand-tint`），`--info` 只给「进行中」与图表；成功 / 警告 / 危险用 `--ok` / `--warn` / `--danger` 及其 `-soft` / `-line`，状态标签（`Tag` ok / warn / danger / info）自带圆点。页面写颜色优先用角色令牌 `--accent` / `--link`，要当前态写 `--brand-soft` / `--brand-ink`，不写色值。层次：页面 `--bg`（冷灰）、卡片 `--surface`（白，一层细线阴影）、悬停 `--surface-2`、选中 `--surface-3`；线 `--border` / `--border-strong` / `--border-hover`；圆角 `--radius-tag` 6 / `-sm` 7 / `-md` 10 / `-lg` 10（卡片）/ `-xl` 14（弹窗）/ `-pill`。深色组是按同一色相自配的（样稿只有浅色）。
- 金额只有人民币：`formatMoney(minor)` 只收一个参数；带币种的两参写法是过渡用的 `@deprecated` 重载，改到哪个模块就去掉哪里的第二个参数，全部改完删重载。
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
- 系统设置的页签（2026-11-03 起）：站点设置（`content/SiteTab.tsx`：站点名 / 时区 / 主域名 / 搜索收录、用户端首页、客户端下载）→ 主题与插槽（`content/ThemeTab.tsx`：主题、前端插槽）→ 通知渠道 → 邮件模板 → Webhook 钩子；默认落在站点设置。原来「主题与插槽」一页把站点设置、首页、下载、主题、插槽五类塞在一个长页里，页签名只对得上最后两块。上线清单里站点名、主域名两项链到 `/system/site`（Go 的 `setup.go` 与假后端 `dev/mock/admin/setup.ts`）；旧地址 `/system/theme` 照常打开主题页，`/content/theme` 仍由 `LEGACY_TABS` 改写到它。
- 上线清单（`screens/setup/`，模块 `setup`，工作台分组，无页签）：读 `GET v1/dashboard/setup`，按必做 / 建议 / 可选分三组，每项给状态点、原因与「去设置」链接（`model.ts` 的 `itemPath` 用 `modulePath`，后端给了不认识的模块就不画链接）。仪表盘顶部的 `SetupHint` 在必做与建议还有没配好的项时出一行提示。查询键 `['admin','setup']`，没有实时事件，靠 `staleTime` 15 秒与窗口聚焦重取。

- 简单设置「改完即存」（2026-11-04，用户定）：后台设置页的普通项不再要「保存」按钮——文本框失焦或按 Enter 存、Esc 还原，开关与下拉选中即存。用 kit 的 `useAutoSave({ saved, build, send, fail })`（核心是框架无关的 `kit/autosave.ts` 的 `AutoSaver`，配单测）：`build(候选表单, 已保存表单)` 复用页面原有的请求体构造函数，只提交真正改了的键，本地校验不过只在字段下标错、不发请求，没改动返回 null；`text(key, errorKey?)` / `toggle(key)`（ui 的 Switch）/ `row(key)`（kit 的 SettingRow）/ `pick(key)`（Select）/ `commit(keys, patch)`（RadioCards、TagInput 这类自己调）给出控件属性。请求串行排队，保存中的那个控件禁用并在标签行右侧显示「保存中…」「已保存」（`ui/Field` 的 `status`，Input / TextArea / Select 都能传），成功不弹 Toast；失败：422 带 fields 的文本保留输入并标错，其余（含开关）回滚显示值并 Toast。`send` 要等缓存刷新完再返回（`await invalidate()`）。
  - 2026-11-04 对照 Xboard 后台（其设置页除主题外全部失焦即存，含 SMTP、令牌、域名）后，用户定「一样」：站点主域名、人机验证密钥、SMTP、Telegram 令牌也改完即存。仍保留保存按钮（或确认流程）的：涉钱（返佣比例与金额、购买限制、支付回调前缀与渠道）、全网节点防御开关（要写原因、有确认框）、整组列表（首页常见问题、客户端下载、订阅域名与模板）、弹窗里的工单设置。新做的设置项：普通项与密钥、域名用 `useAutoSave`，涉钱与整组列表留按钮。
  - 有先后依赖的项（开人机验证要先有密钥、开 Telegram 要先有 Bot 用户名）：把相关键放进同一次提交（`commit(键组, patch)`，键组里没改的键自动跳过），`build` 在前置没齐时返回 `errors`（草稿保留，不发请求），填齐后离开输入框时一并保存。`dirty` 表示还有没存下去的内容，「发送测试」这类要用已保存配置的按钮据此禁用。
- 快捷键文案按系统写（2026-11-09 后台 UI 第 3 批）：`admin/shortcut.ts` 的 `paletteShortcut`（⌘K / Ctrl K）与 `submitShortcut`（工单回复框 ⌘↵ / Ctrl+Enter）按 `navigator.platform` 判苹果设备，按键处理两种都认；新加快捷键提示也走这里，不写死 ⌘。
