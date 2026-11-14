---
paths:
  - "panel/frontend/src/admin/screens/security/**"
---

# 后台 · 安全与运维

- 日志第四分段「网关历史」（`#/security/logs/history`，`GatewayHistoryTab.tsx`）：按 kind/ip/user_id/anonymous/o 筛选分页，点行展开净化证据；顶部全档来源与身份汇总在空结果时仍显示，来源已记录不代表已核实访客。未关联分类只依据空 user_id 与来源类别，不声称缺凭据或用户已删除。只读历史，不并入实时告警和风险统计。回环写明「真实来源未记录」，防御事件行不为回环露一键加名单。页面说明放 `PAGE_HELP`，长证据强制换行。

- 11-10 第五批起模块叫「安全」，4 个页签：待处理 / 防御 / 名单 / 日志，分段与「高级」折叠见 screens-admin.md 第五批一条；本文件里的 `#/security/access`、`#/security/audit`、`#/security/trace`、`/security/switches`、`/security/risk` 等旧地址都由 `LEGACY_TABS` 改写到新地址（访问日志 `#/security/logs/access`、审计 `#/security/logs/audit`、来源排行 `#/security/logs/ranking`、风控分段 `#/security/todo/risk`（旧 `/security/risk` 落到待处理页的默认分段）、降级开关在 `#/security/protect/settings` 页下半），组件文件没动。原因（名单增删、设置保存）11-10 起选填。

- 「访问日志」是 audit_events 与订阅拉取日志的归并（安全事件流），不是 HTTP 访问日志：没有方法、路径、状态码与耗时，设计稿的列按契约换义；没有 total，只能按「这页满没满」翻更早。
- 这几张表都不在 SSE 监听里，「实时监控」是第一页 5 秒轮询（界面与代码注释都叫实时监控，不叫尾随）；只有降级开关按 `meta.topics` 接 `switches.changed`。
- 降级开关极性：`enabled` = 功能可用，设计稿的「开启『暂停…』」对应 `enabled=false`。进入降级时原因必填（数据库 CHECK，后端回 409 而不是 422），前端先拦；恢复时可选。
- 批量停用走 `suspended`（可恢复），已停用 / 已封禁 / 后台账号由后端跳过：结果按 `disabled` / `skipped` 汇总，一个都没停成时后端不写结论、前端缓存补丁也不写。
- 产品取舍：「订阅下发使用缓存」开关不做；字典不收 `ops.bulk_export` / `ops.reports` / `node.autoscale`（旧库残留的行按未知 code 显示、照后端极性可切）。
- 审计导出要 reauth，导出日期校验与后端 `auditExportRange` 同键同文案。
- 10-16 设计稿：审计日志「结果」单独一列（每行都有标签）；访问日志行里直接显示账号（`accessAccount`：本人邮箱 > 短用户 id；匿名的登录失败显示「匿名 · 试登 <被试邮箱>」，取后端 `target_user_id/email`；有 id 的账号是到用户详情的链接），后接「· 动作中文名」与代号小字，工具栏右侧显示本页条数与「清空筛选」。IP 格后接灰色小字「 · 归属地」（后端早有 `geo`，`logic.accessIpText`，正文字体，单行省略号；悬停再加网络类型，10-21 用户同意显示城市）。`user` 筛选是用户 UUID 时，工具条下一行写「只看 <邮箱> 的记录（含冲着这个账号的登录失败）」（`accessUserFilterLabel` 从本页行里找 `user_id` / `target_user_id` 的邮箱，找不到不显示）。
- 审计与访问日志的筛选、翻页都在地址上（`auditFromQuery` / `auditToQuery`：`q`、`action`、`actor`、`outcome`、`o`；`accessFromQuery` / `accessToQuery`：`view`、`ip`、`user`、`o`；`navigate` 用 replace），搜索框与动作前缀都是 `DebouncedInput`（停手 300ms 回写，地址变了跟着地址走；受地址直接控制的输入框会在 hashchange 前被还原，光标跳、输入法组字被打断）。用户详情「看登录记录 →」（`#/security/access?view=login&user=<id>`）、「看审计记录 →」（`#/security/audit?q=<用户 id>`）与风控成员行的「登录记录」靠这个深链；`paused` 仍是组件状态。
- 动作显示中文名：`logic.ts` 的 `ACTION_NAMES` 覆盖 Go 写进审计的全部代号（10-21 核过 181 个，同日随接口删掉 5 个复制节点、重下发、改组成员、订阅模板的动作，剩 176 个）外加访问日志的 `subscription.fetch`，`actionLabel` 查不到回退代号；Go 新增、改名、删除审计动作时同改这张表（单测查重复、代号格式、按代号排序；前后端对照守卫是 Go 侧 `panel/internal/module/audit/service/actions_frontend_test.go` 的 `TestAuditActionsMatchFrontend`，两边差一个都红，访问日志伪动作登记在它的 `frontendOnlyActions`）。对象类型中文名 `RESOURCE_TYPE_LABEL`（后端给了 `resource_label` 就显示它，否则 `objectLabel` 写「类型 · id 前 8 位」；Go 给用户、工单、套餐、套餐版本解析可读名，假后端 `labelOf` 同口径）；登录失败原因码 `reasonLabel`，在对象下面直接显示，不藏在悬停里。
- 审计搜索框占位 `AUDIT_SEARCH_PLACEHOLDER`（邮箱、动作代号或对象 ID）与 Go 搜索口径一致：邮箱命中操作人或「对象是这个用户」，名称搜不到，空结果的说明里写明。操作者类型只有库里的四种（`ACTOR_KINDS`：user / admin / system / anonymous），订阅拉取结果只有迁移 00017 的五种（`FETCH_RESULT`）。
- 访问日志行本身不可点，不加悬停底色（只有账号链接可点）。术语就地解释：表头与风险标签用 `TERM_HINT` 作 `title`，表头文字套 `.term`（点线下划线）；页面说明里同名 `{ term, text }` 条目口径一致。
- 风控是三段筛选（待处理 / 已标记正常 / 全部，带计数）：待处理取默认列表，另两段取 `include_reviewed=1` 的列表再按有效的「标记正常」过滤（`clusterViews`），两个查询同时发；「标记正常」先确认再提交；成员不显示「最近出现」（后端没有）；成员行末尾「登录记录」链到访问日志的登录分段。三段筛选右侧有「按账号看：溯源总览 › 账号综合排行 →」（`#/security/trace?view=accounts`；风控只按 IP 聚，按账号不另做，10-21）。风控列表下方挂用户块的 `DevicePolicy`，「注册防护」页签挂 `SignupSecurity`（组件归 users/，这里只接线）。
- 降级开关页没有顶部说明与只读横幅（说明在 `PAGE_HELP`）。没有关不掉的开关：00002 种的三个核心项（auth.login / subscription.renewal / client.config_sync）没有代码读取，迁移 00064 删去并取消 essential（10-21），`GET v1/switches` 每项只有 code、enabled、reason，按 code 升序。
- av4（样稿 admin-v4）：
  - 访问日志是亮底白框（不再是深色终端）：头部两行——第一行 `StatusDot`（监控中 / 已暂停 / 查看更早的记录）+ 说明 + 第一页的「暂停 / 继续」，第二行 `FilterTabs` 分段；事件行是 5 列 grid（时间、分类标签、结果、IP · 归属地（最宽 240）、账号 · 动作；时间列 104 放得下跨天的「MM-DD HH:mm:ss」），手机（≤639）分两行：时间、分类、结果、IP 一行，账号 · 动作占满第二行；页脚常显，「回到最新」第一页置灰。结果色档在 `logic.ts` 的 `accessTone`：成功绿、订阅拉取 `rate_limited` 黄、其余非成功红、无结果灰。
  - 风控每个聚类一张卡：一行头部（IP、归属地、风险标签、账号数、「标记正常」「禁用账号…」）+ 成员行（四格：邮箱链接、状态、套餐、「登录记录」；手机分两行：邮箱 + 状态 / 套餐 + 登录记录），复核结论（如「已标记为正常，MM-DD 前不再提示」）在卡片最下一行；有效标记正常的卡整张淡显。
  - 审计日志：点一行展开细节（10-21 用户同意，「只做 5 样」之外的例外）：后端列表每行带 `data`（库里原样的 JSON 对象，空回 `{}`；导出 CSV 不带），`audit-detail.ts` 的 `auditDetail` 拆成「改前 → 改后」（`before`/`after` 两个对象逐键；`X_before`/`X_after`、`before_X`/`after_X`、只有 `before_X` 而有 `X`；标量 `before` 配 `status`（identity 改账号状态，值译成正常 / 已停用等，只在这一对里译）或 `enabled`（降级开关）；`previous_end` → `period_end`）与其余键值，只有一边的 before / after 对象逐键列成「改前 · 键」；没变的键写「（没变）」淡显；键名中文表 `KEY_LABEL`，查不到显示原键（等宽），值：布尔是 / 否、ISO 时间按本地、标量数组顿号连、`reason` 走 `reasonLabel`。细节行最上一行补完整时间、动作代号、来源 IP、认证、对象 ID（手机上这几列收起）。行可 Tab 聚焦，Enter / 空格展开（ui `Table` 的 `expanded` + `onRowClick`，行带 `aria-expanded`），结果标签后有转向的箭头。
  - 审计日志：「导出」在页头 `PageActions`；表格 `Table boxed`，表尾一页时「共 N 条」、多页 `<Pager inline>`；手机上只留操作人与结果（其余列 `hideOnMobile`），动作 · 时间挪到操作人下一行、对象（`objectLabel`，「—」不显示）再下一行（全局类 `m-only`；10-21 测试员在手机上看不出改的是哪个套餐）。结果色档 `OUTCOME_TONE`：成功绿、失败红、拒绝黄、部分成功蓝。
  - 降级开关：`Card flush` 里一项一行，暂停中整行 `--danger-soft` 底、开关 `Switch tone="danger"`（红）；缺行的开关不能切换。
  - 注册防护（`users/SignupForm.tsx` 的 security 段）：「人机验证」「注册限制」两节 `SectionTitle variant="group"`，每项一个 kit `SettingRow`（打开才展开配置）；「开启人机验证」= `captcha_provider !== ''`，关掉时前端记住上次选的服务，第一次打开默认 Turnstile；验证服务用 `RadioCards`；邮箱后缀是 `TagInput`（上限 100，表单字段是数组）；整页一个 `SaveBar`（提示「保存时要再验证一次身份」），只提交改过的字段。
- 溯源总览（`TraceTab.tsx`，数据层 `trace.ts`，10-20）：
  - 初始排行取地址 `view`（`ips` / `subscribers` / `accounts` / `clients`，其余落 `ips`），之后切换只是组件状态、不回写地址。
  - 客户端排行（`clients`，11-10 第 3 批）：两张表「按客户端」「按返回结果」（次数带占比、失败、来源 IP、账号），中文名在 `trace.ts` 的 `clientFamilyLabel` / `fetchResultLabel`；选 30 天时不发请求，显示「客户端排行最多看 7 天」。假后端 `security-trace.ts` 的 `buildClients` 由拉取日志现算，两张表的次数之和都等于概览的拉取次数（`tests/mock-admin-security-trace.test.ts`）。
  - 时间窗 24h / 7d / 30d（`Segmented`，24h 不带 `window` 参数）；选 30d 时提示拉取日志只保留 31 天。概览与 IP 排行是同一个请求（`/v1/trace/ips`），订阅、账号两张排行只在切到时才发请求；都不在 SSE 里、不轮询，换窗口保留上一份数据（`placeholderData`）；整窗聚合较重，`staleTime` 5 分钟、关掉 `refetchOnWindowFocus`，工具条上手动「刷新」（`useRefreshTrace` 作废 `TRACE_KEY` 整组）。「失败」= 拉取结果不是 ok，含到期提示与被限流（页面说明里写明）。
  - IP 默认打码（后端给 `ip_masked` 与 `token`），点「显示」调 `/v1/trace/reveal`，每次都写审计，所以结果不进 react-query 缓存，只放组件状态；关联账号在单元格里展开，链接 `/users/list/<id>`，已注销显示 `traceUserLabel`（与 `userLabel` 同口径）。
  - 账号排行手机上只留「账号」「与他人共用 IP」两列，关联 IP 与登录次数挪到账号下一行（`m-only`；四列时账号列只剩一个字宽）。
  - 排序都是降序、由后端排（`SUB_SORTS` / `ACC_SORTS`，列 key 与 sort 值一致）；订阅排行的「地区数」只在本页内排（`sortByRegions`）。
  - schema 与 `identity/handler/trace.go` 的 DTO 逐键一致、全部必有；假后端在 `dev/mock/admin/security-trace.ts`，由审计行与拉取日志现算（与访问日志、审计页对得上，口径与不同处见 frontend-mock），校验文案与 Go 相同。
- 设备策略「接近或超出上限的订阅」（`users/DevicePolicy.tsx`）点行直接按后端每行带的 `user_id` 打开用户抽屉的订阅页签（`GET v1/devices` 的 `user_id`，schema 里必填，`ops.test.ts` 守着），不再按邮箱搜一遍；用户已被删时抽屉自己提示找不到。
- 风控与防御页压短（2026-11-09 后台 UI 第 2 批）：风控一次画 20 张聚类卡，列表下「再显示 N 个（还有 M 个）」，换段从头数；每张卡先列 3 个成员，多的「展开其余 N 个账号」（全展开时整页八千多像素）。防御页各表的时间列（最近命中的请求、行为判定、案件与快照、名单）168 宽、`guard.module.css` 的 `.time` 不换行（150 宽时日期和时刻拆成两行）。

- 告警、工作台与溯源深链（2026-11-10 第 1 批，对照订阅网关补齐）：
  - 日志页第三个分段「告警」（`#/security/logs/alerts`，`AlertsTab.tsx`；数据层 `alerts.ts` 只放 zod 与纯函数、`alertsQueries.ts` 放查询，外框只 import 后者的 `useAlertCount`，不把列表组件拉进外框分包）：待确认 / 全部（地址 `?state=all`、`?o=` 翻页），每条一张卡（级别标签、标题、最近一次时间〔悬停看第一次〕、「来源 · 节点 · 已触发 N 次」、正文、建议），「确认」与页头「全部确认」；查询挂 `alerts.changed`，计数另 60 秒兜底。假后端 `dev/mock/admin/alerts.ts`（五条种子，两条已确认），守卫 `tests/mock-admin-alerts.test.ts`。
  - 徽标：`guardBadges(attention, alerts)` 把待确认告警算进侧栏「安全」的数，落在「日志」页签与「告警」分段；`AttentionBar` 第一项「待确认告警 N 条」。
  - 工作台（`Workbench.tsx`）：安全模块每页页头一个「工作台 N」按钮（N = 待确认告警 + 待复核账号 + 处理中案件），点开右侧抽屉：最近 5 条待确认告警（就地确认、全部确认、看全部）与待处理五项（建议封禁、关注、案件、24 小时要求验证、24 小时本应拦截），每项链到处理页；抽屉打开才取列表。
  - 溯源深链：`#/security/todo/trace?ip=<IP>` / `?account=<用户 id>` 直接打开画像抽屉，`?q=` 预填并搜索（`behaviorLogic.ts` 的 `traceStartOf`，`SearchCard` 按查询串做 key 重挂）。⌘K 的「溯源」组靠它（见 frontend-shells.md）。后端搜索整串是 UUID 时按用户 id 找账号（`security/service/profile.go` 的 `Search`）。

- 风控页的看法（2026-11-10 第 3 批，`RiskTab.tsx` 顶部 `Segmented`「风控看法」，地址 `?lens=`）：同源 IP（缺省，原来的聚类卡片与设备策略）/ 境外注册（`OverseasView.tsx`，数据层 `overseas.ts`）。境外注册：时间窗 7 / 30 / 90 天（缺省 30），概览四格（注册账号、境外注册、已转正与转正率、共用出口未计），按地区一行，名单分「全部 / 已转正 / 未转正」（前端过滤），列：账号（链到用户详情，`traceUserLabel`）、注册时间、注册 IP · 归属地（机房标签）、同 IP 注册、已用流量（没订阅写「没有订阅」）、转正。只看不拦，页面写明「只作线索，不改风险等级」。查询 `useOverseas`，不轮询、5 分钟新鲜。假后端 `overseasReport` 由注册审计现算（种子第 5、16、27、38 位在境外注册，`OVERSEAS_REG`；画像的 `registered_geo` / `registered_overseas` 同步改成按 GEO 现算）。

- 首页「防御概况」（2026-11-13，用户「做第 3 步」，`HomeOverview.tsx`，口径纯函数 `home.ts`）：只在「待处理」页签（安全中心缺省页）的待处理条下面画一张卡，窗口 24 小时 / 7 天（组件状态，不进地址）。四格都是链接：已拦下（已拦 + 给了假订阅）、要求先验证 → 访问日志「被拦截」分段；本应拦（只记录模式下才显示，或有数时）→ 防御 › 订阅；待确认告警 → 日志 › 告警。下面三栏（窄于 960 叠成一列）：为什么拦（两个范围的原因相加取前 5，链到防御 › 订阅）、被拦最多的账号、被拦最多的 IP（各前 5，点了打开溯源画像 `#/security/todo/trace?account=` / `?ip=`）。合计与原因读 `guard/overview`，排行读 `guard/top`，都 30 秒轮询。假后端 `guard.ts` 的 `topHits` 由事件种子现算。
- 访问日志「被拦截」分段（2026-11-13，`ACCESS_VIEWS` 最后一项，地址 `view=blocked`）：防御中心真拦下的请求并进来（后端见 panel-http.md 同名一节）。分类标签「被拦截」，结果是处置（`FETCH_RESULT` 里的 已拦 / 给了假订阅 / 要求先验证，要求先验证是黄色），账号是令牌主人（认不出写「匿名」），动作后接「· 命中原因」（`guard/logic.ts` 的 `reasonLabel`）。「仅错误」也带上它们。防御页的拦截记录多「账号」列（链到溯源画像）。
- 访问日志工具（2026-11-10 第 3 批，`AccessTools.tsx`，对照订阅网关）：工具栏右端「导出」按当前分段与筛选取 `GET v1/access-log/export`（`logic.ts` 的 `accessExportQuery`：同 `accessQuery`、去掉分页；`api.requestRaw` + `saveFile`），最多 5000 条，后端记审计 `security.access_exported`。工具栏下一行「常用筛选」：预设是分段 + IP + 账号片段，存在 localStorage `pandora-admin-access-presets`（`access-presets.ts`，≤10 个、名字 ≤20 字、同名覆盖，脏数据丢掉；登记在 `tests/xss-sinks.test.ts`），点预设直接改地址。IP 格前有勾选框，勾选按 IP 记（同一 IP 的几行一起勾，轮询来的新行不丢，换筛选清空），勾了出 `BulkBar`「加入拦截名单 / 加入放行名单」，弹窗（`AddIpsDialog`：范围缺省订阅与网站、有效期拦截缺省 1 天、备注、原因选填）走防御名单的 `POST v1/guard/rules`，网段与自锁校验在后端。假后端 `dev/mock/admin/security.ts` 的 `accessExport` 与列表同一份筛选（`accessList(ctx, true)`）。

- 每日额度与自动封禁（2026-11-10 第 2 批，后端见 panel-http.md 同名一节）：防御设置页「订阅防御」卡下面一张「拉取额度与自动封禁」卡：每日额度数字框（0 = 不限）+「自动临时封禁坏来源」`SettingRow`（打开才展开次数与时长两个框），默认都关；`logic.ts` 的 `settingsProblems` 与后端同文案。名单表多「有效期」列（`ruleExpiryText`：永久 / 已过期 / 某时到期），自动封禁的行备注前有「自动」标签；添加名单弹窗多「有效期」下拉（`EXPIRY_OPTIONS`：永久、1 小时、1 天、7 天、30 天）。原因 `daily_quota`、`auto_ban` 的中文名在 `REASON_LABEL`，审计 `guard.rule.auto_ban` 在 `ACTION_NAMES`。假后端 `dev/mock/admin/guard.ts` 同口径（种子带一条自动封禁）。
- 风控「关联团伙」看法（`?lens=rings`，`RingsView.tsx`，数据层 `rings.ts`，11-10 第 3 批 d）：说明一句（连线规则、共用出口、只作线索）、概览三格（团伙、涉及账号、共用出口未连线），每伙一张卡（沿用风控卡片样式）：人数、依据摘要（`linkSummary`，5 人以上红、3 人以上黄）、最近出现；每条连线一行（`linkText`：类型、IP、账号数，设备连线接 `deviceText`）；成员前 3 个，多的展开（邮箱链到用户详情、状态、注册时间、登录记录）。一次画 20 伙。假后端 `ringsReport` 由注册审计与 `DEVICE_PROBES` 种子现算（第 7、19、33 位连成一伙，第 40 位同款设备换 IP 不连）；与 Go 不同处：设备这一路不按 IP 上的账号数判共用出口（种子小）。
