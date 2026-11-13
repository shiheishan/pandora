---
paths:
  - "panel/frontend/src/admin/kit/**"
---

# 后台 kit 与共用组件的用法

> 页面通用约定在 `screens-admin.md`。

- kit 组件（后台专用，`admin/kit/index.ts`，页面 `import { … } from '../../kit'`；样稿类名写在各组件注释里；index 只导出页面用到的，props 类型要用时再加，否则 knip 报未用导出）：
  - `DetailPage<T>({ back?: {href, label}, title, lead?, meta?, actions?, tabs?: {label, items: {value, label, badge?}[], value, onChange}, side?, stacked?, children })`：详情页骨架。返回链接 + 标题行（`lead` 是标题前的头像 / 地区码，`meta` 是标题下一行的状态、ID、复制按钮），右侧 `actions`；有 `side` 时两栏（右栏 300 宽、贴顶），窄于 960 变单栏。放进抽屉（工单里的用户 / 订单抽屉）时不给 `back`、给 `stacked`（不看视口一律单栏、右栏排到下面不吸顶）
  - `SideFacts({ label?, children })` + `SideFact({ label, children, action? })`：详情右栏的条目（dl）
  - `KvList({ boxed?, labelWidth = 120, children })` + `KvRow({ label, children, action?, muted? })`：左标签右值的键值行；`boxed` 装进带框盒子
  - `StatusDot({ tone: 'ok'|'warn'|'off'|'bad', children })`：带圆点的状态文字
  - `SectionTitle({ children, hint?, action?, variant?: 'block'|'group', as?: 'h2'|'h3' })`：块标题（block）/ 设置分组标题（group）
  - `Avatar({ text, size?: 'sm'|'lg' })`：首字头像
  - `useNow(intervalMs = 60_000): Date`：按间隔走的当前时刻；相对时间、等待时长、到期天数都用它，不在渲染里调 `Date.now()`（react-hooks/purity），不再各页自写
  - `Callout({ children, action? })`：灰底提示条；`DangerRow({ title, description?, actionLabel, onAction, busy?, disabled? })`：红框危险操作行；`CopyButton({ value, label })`：复制图标按钮（成功 toast「已复制」）
  - `SettingRow({ icon?, title, description?, checked, onChange, disabled?, tone?, children? })`：（图标 +）说明 + 开关的设置行，不传 `icon` 就不画图标列；`children` 是打开后展开的子设置
  - `RadioCards<T>({ label, options: {value, title, description?, disabled?}[], value, onChange, columns?: 2|3 })`：单选卡片（radiogroup，方向键跳过禁用项）
  - `TagInput({ label, values, onChange, max = 100, placeholder?, normalize?, validate?, hint?, disabled? })`：标签输入（回车、逗号、粘贴多行拆分，去重、上限）；纯函数 `splitTagInput` / `mergeTags` 在 `kit/tag-input.ts`，不经 `kit/index.ts` 导出（只有它自己和测试用）
  - `RowList({ label?, children })` + `Row({ lead?, title, meta?, extra?, value?, actions?, onClick?, align? })`：表格之外的逐行列表；给 `onClick` 整行可点（键盘 Enter / 空格），行里就不要再放按钮
  - `BulkBar({ count, onClear, children })` + `BulkAction({ onClick, disabled?, busy?, children })`：勾选后出现的墨色批量条，`count` 为 0 不渲染
  - `SaveBar({ dirty, onSave, onReset, busy?, message?, hint?, saveLabel?, resetLabel? })`：有未保存改动时吸底的保存条
  - `Fold({ title, hint?, open, onToggle, children })`：「高级」折叠组（`<details>`，受控）。少用的设置收进来，页面按「里面已配置就默认展开、校验没过强制展开」决定 `open`，免得生效的设置或错误藏起来；折叠时内容仍然挂载（只是看不见），草稿与进行中的任务不会丢；开合只由 `open` 决定（点标题行 `preventDefault` 后回调 `onToggle(!open)`），页面强制展开时点击无效，页面自己的 `onToggle` 也要在强制展开时忽略，免得错误消失后突然折叠。先例：防御设置页（`guard/GuardSettingsTab.tsx` 的高级设置）、系统设置›站点设置（`content/SiteTab.tsx`：用户端首页与客户端下载）、用户›批量运营（`users/BulkTab.tsx`：批量生成用户，有任务或校验错误时强制展开，`model.ts` 的 `generateForcedOpen`）
  - `PageActions({ children })` / `PageCount({ value })`：见上面「外框」
  - `StatusBanner({ tone, title, body?, action? })`：详情页顶部的状态横幅（一句话说现状 + 右边一个下一步，`action` 给 `href` 或 `onClick`），节点、服务器、用户详情共用；各页用自己的纯函数（`diagnose.ts` 的 `bannerOf`、`serverBanner.ts`、`userBanner.ts`）算内容，组件只管画
- 共用组件（都从 `ui/index.ts` 取）：
  - `Modal`：`size` 取 `'sm'|'md'|'lg'`（400 / 560 / 720）或 `ModalWidth` 数值（400、440、480、520、560、640、680、720、760），另有 `subtitle`、`headExtra`、`footerStart`、`tall`、`divided`、`bodyClassName`；结构是头 / 体 / 底，体内滚动
  - `Select`：自绘 listbox，props 与旧的原生版兼容，`onChange` 的 `e.target.value` 照旧可用；不要再往里塞 `<option>`
  - `FilterTabs`（带计数的筛选页签，`items: {value,label,count?}[]`）、`Toolbar` + `SearchField`（列表上方的筛选条，`SearchField` 必须给 `aria-label`）
  - `Button` 可给 `icon`（文字前 15px 图标，样稿「新建」的加号、详情页头操作的图标）
  - `Table`：列可设 `sortable`，配 `sort` / `onSortChange`；另有 `footer`、`stickyHeader`、`boxed`（装进带框盒子，样稿 `.box` 里的表）、`rowClassName(row)`；列可设 `hideBelow`（`narrow` 视口 ≤1699 隐藏、`tight` ≤1339 隐藏，列多的宽表在笔记本宽度让列用，先让 narrow 再让 tight；信息要仍在详情里），可设 `hideOnMobile`（≤639 整列隐藏，对应样稿 `.h-m`；有列收起的表在手机上撤掉 560 最小宽；另有 `fixedLayout`（任何宽度都用 `table-layout: fixed`：没写 width 的列吃掉剩余宽度，不换行的长串由格内省略号收住；自动布局下一个长邮箱就能把表撑出容器、把别的列挤到只剩一个字宽，11-07 在真后端上量到过：1280 宽表 1200 > 容器 967、套餐列 97），用户列表在用；表尾 `footer` 是 `min-height: 48` 而不是定高，窄屏分页器换行时跟着长高），手机上一律只留两三列、不靠横向滚动；收起列里要紧的信息补在留下的格里，用全局类 `m-only`（另起一行）/ `m-only-inline`（接在同一行），定义在 `styles/base.css`，对应样稿 `.m-only`，只在 ≤639 出现，不在模块 CSS 里各写一份；分页放进表尾用 `<Pager inline>`
  - `Card({ title?, subtitle?, extra?, footer?, tint?, flush? })`：头 48 高带底线、`footer` 是带顶线的底栏（说明 + 保存按钮）；表格、行列表放进去用 `flush`
  - `Button` 的 `variant="danger"` 在后台是红底白字（第四批起，与门户同）；图标按钮用 `IconButton({ label, icon, size?: 'md'|'sm'|'xs' })`（`label` 同时是 aria-label 与 title）
  - `Switch` 另有 `tone="danger"`（打开是红色，危险开关用）；`Checkbox`、`Tabs`、`Segmented`、`Tag`、`StatStrip` 的外观已按样稿，页面不要再覆盖它们的颜色与尺寸
