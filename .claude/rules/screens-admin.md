---
paths:
  - "panel/frontend/src/admin/screens/**"
  - "panel/frontend/src/admin/kit/**"
---

# 后台页面通用约定

> kit 组件用法在 `screens-admin-kit.md`，防御模块页面在 `screens-admin-defense.md`，各按路径单独加载。
> 再按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 导航分组与页签归属（11-10 现行与 11-07 / 11-02 的历史分组）、上线清单 → `screens-admin-nav.md`（`admin/modules.ts`、`nav-icons.ts`、`screens/index.ts`、`screens/security/index.tsx`、`screens/setup/**`）
> - 系统设置的页签、简单设置改完即存 → `screens-admin-autosave.md`（`admin/kit/*utosave*`、`screens/system/**`）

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

- 快捷键文案按系统写（2026-11-09 后台 UI 第 3 批）：`admin/shortcut.ts` 的 `paletteShortcut`（⌘K / Ctrl K）与 `submitShortcut`（工单回复框 ⌘↵ / Ctrl+Enter）按 `navigator.platform` 判苹果设备，按键处理两种都认；新加快捷键提示也走这里，不写死 ⌘。
