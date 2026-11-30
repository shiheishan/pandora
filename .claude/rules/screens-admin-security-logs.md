---
paths:
  - "panel/frontend/src/admin/screens/security/AuditTab*"
  - "panel/frontend/src/admin/screens/security/AccessTab*"
  - "panel/frontend/src/admin/screens/security/AccessTools*"
  - "panel/frontend/src/admin/screens/security/access-presets*"
  - "panel/frontend/src/admin/screens/security/audit-detail*"
  - "panel/frontend/src/admin/screens/security/AlertsTab*"
  - "panel/frontend/src/admin/screens/security/alerts*"
  - "panel/frontend/src/admin/screens/security/GatewayHistory*"
  - "panel/frontend/src/admin/screens/security/gateway-history*"
  - "panel/frontend/src/admin/screens/security/RequestLookup*"
  - "panel/frontend/src/admin/screens/security/request-lookup*"
  - "panel/frontend/src/admin/screens/security/Workbench*"
  - "panel/frontend/src/admin/screens/security/DebouncedInput*"
---

# 后台 · 安全：日志、告警、工作台

- 「网关历史」顶部可粘贴完整请求号，已提交的合法全号回写 `?request_id=`；查号时不挂载全档列表，不混用历史分页或上一个编号的结果。网关处置和订阅服务端结果分列；多行独立展示、超出上限明示。凭据编号不是令牌，订阅属主不是使用者。清空回到原有归档筛选；展开的网关记录及 `RequestNumber` 组件有全号时可直接跳到查询。
- 日志第四分段「网关历史」（`#/security/logs/history`，`GatewayHistoryTab.tsx`）：按 kind/ip/user_id/anonymous/o 筛选分页，点行展开净化证据；顶部全档来源与身份汇总在空结果时仍显示，来源已记录不代表已核实访客。未关联分类只依据空 user_id 与来源类别，不声称缺凭据或用户已删除。只读历史，不并入实时告警和风险统计。回环写明「真实来源未记录」，防御事件行不为回环露一键加名单。页面说明放 `PAGE_HELP`，长证据强制换行。
- 10-16 设计稿：审计日志「结果」单独一列（每行都有标签）；访问日志行里直接显示账号（`accessAccount`：本人邮箱 > 短用户 id；匿名的登录失败显示「匿名 · 试登 <被试邮箱>」，取后端 `target_user_id/email`；有 id 的账号是到用户详情的链接），后接「· 动作中文名」与代号小字，工具栏右侧显示本页条数与「清空筛选」。IP 格后接灰色小字「 · 归属地」（后端早有 `geo`，`logic.accessIpText`，正文字体，单行省略号；悬停再加网络类型，10-21 用户同意显示城市）。`user` 筛选是用户 UUID 时，工具条下一行写「只看 <邮箱> 的记录（含冲着这个账号的登录失败）」（`accessUserFilterLabel` 从本页行里找 `user_id` / `target_user_id` 的邮箱，找不到不显示）。
- 审计与访问日志的筛选、翻页都在地址上（`auditFromQuery` / `auditToQuery`：`q`、`action`、`actor`、`outcome`、`o`；`accessFromQuery` / `accessToQuery`：`view`、`ip`、`user`、`o`；`navigate` 用 replace），搜索框与动作前缀都是 `DebouncedInput`（停手 300ms 回写，地址变了跟着地址走；受地址直接控制的输入框会在 hashchange 前被还原，光标跳、输入法组字被打断）。用户详情「看登录记录 →」（`#/security/access?view=login&user=<id>`）、「看审计记录 →」（`#/security/audit?q=<用户 id>`）与风控成员行的「登录记录」靠这个深链；`paused` 仍是组件状态。
- 动作显示中文名：`logic.ts` 的 `ACTION_NAMES` 覆盖 Go 写进审计的全部代号（10-21 核过 181 个，同日随接口删掉 5 个复制节点、重下发、改组成员、订阅模板的动作，剩 176 个）外加访问日志的 `subscription.fetch`，`actionLabel` 查不到回退代号；Go 新增、改名、删除审计动作时同改这张表（单测查重复、代号格式、按代号排序；前后端对照守卫是 Go 侧 `panel/internal/module/audit/service/actions_frontend_test.go` 的 `TestAuditActionsMatchFrontend`，两边差一个都红，访问日志伪动作登记在它的 `frontendOnlyActions`）。对象类型中文名 `RESOURCE_TYPE_LABEL`（后端给了 `resource_label` 就显示它，否则 `objectLabel` 写「类型 · id 前 8 位」；Go 给用户、工单、套餐、套餐版本解析可读名，假后端 `labelOf` 同口径）；登录失败原因码 `reasonLabel`，在对象下面直接显示，不藏在悬停里。
- 审计搜索框占位 `AUDIT_SEARCH_PLACEHOLDER`（邮箱、动作代号或对象 ID）与 Go 搜索口径一致：邮箱命中操作人或「对象是这个用户」，名称搜不到，空结果的说明里写明。操作者类型只有库里的四种（`ACTOR_KINDS`：user / admin / system / anonymous），订阅拉取结果只有迁移 00017 的五种（`FETCH_RESULT`）。
- 访问日志行本身不可点，不加悬停底色；账号链接、IP 勾选和请求编号各自独立。列表用末八位提示，审计与网关历史点行看全号，其余仅展开该条编号；尾号相同不证明请求相同，无号不暗示交付结果。术语就地解释：表头与风险标签用 `TERM_HINT` 作 `title`，表头文字套 `.term`（点线下划线）；页面说明里同名 `{ term, text }` 条目口径一致。
- av4（样稿 admin-v4）：
  - 访问日志是亮底白框（不再是深色终端）：头部两行——第一行 `StatusDot`（监控中 / 已暂停 / 查看更早的记录）+ 说明 + 第一页的「暂停 / 继续」，第二行 `FilterTabs` 分段；事件行是 5 列 grid（时间、分类标签、结果、IP · 归属地（最宽 240）、账号 · 动作；时间列 104 放得下跨天的「MM-DD HH:mm:ss」），手机（≤639）分两行：时间、分类、结果、IP 一行，账号 · 动作占满第二行；页脚常显，「回到最新」第一页置灰。结果色档在 `logic.ts` 的 `accessTone`：成功绿、订阅拉取 `rate_limited` 黄、其余非成功红、无结果灰。
  - 审计日志：点一行展开细节（10-21 用户同意，「只做 5 样」之外的例外）：后端列表每行带 `data`（库里原样的 JSON 对象，空回 `{}`；导出 CSV 不带），`audit-detail.ts` 的 `auditDetail` 拆成「改前 → 改后」（`before`/`after` 两个对象逐键；`X_before`/`X_after`、`before_X`/`after_X`、只有 `before_X` 而有 `X`；标量 `before` 配 `status`（identity 改账号状态，值译成正常 / 已停用等，只在这一对里译）或 `enabled`（降级开关）；`previous_end` → `period_end`）与其余键值，只有一边的 before / after 对象逐键列成「改前 · 键」；没变的键写「（没变）」淡显；键名中文表 `KEY_LABEL`，查不到显示原键（等宽），值：布尔是 / 否、ISO 时间按本地、标量数组顿号连、`reason` 走 `reasonLabel`。细节行最上一行补完整时间、动作代号、来源 IP、认证、对象 ID（手机上这几列收起）。行可 Tab 聚焦，Enter / 空格展开（ui `Table` 的 `expanded` + `onRowClick`，行带 `aria-expanded`），结果标签后有转向的箭头。
  - 审计日志：「导出」在页头 `PageActions`；表格 `Table boxed`，表尾一页时「共 N 条」、多页 `<Pager inline>`；手机上只留操作人与结果（其余列 `hideOnMobile`），动作 · 时间挪到操作人下一行、对象（`objectLabel`，「—」不显示）再下一行（全局类 `m-only`；10-21 测试员在手机上看不出改的是哪个套餐）。结果色档 `OUTCOME_TONE`：成功绿、失败红、拒绝黄、部分成功蓝。
- 告警、工作台与溯源深链（2026-11-10 第 1 批，对照订阅网关补齐）：
  - 日志页第三个分段「告警」（`#/security/logs/alerts`，`AlertsTab.tsx`；数据层 `alerts.ts` 只放 zod 与纯函数、`alertsQueries.ts` 放查询，外框只 import 后者的 `useAlertCount`，不把列表组件拉进外框分包）：待确认 / 全部（地址 `?state=all`、`?o=` 翻页），一页取 100 条后按「来源 + 标题 + 节点」折成一组（`alerts.ts` 的 `groupAlerts`，同一问题持续触发时一分钟一条；只折本页内的，跨页不合并，真正的去重在后端），每组一张卡（级别标签、标题、最近一次时间〔悬停看第一次〕、「来源 · 节点 · 已触发 N 次」、正文、建议），「确认」（组内多条时「确认这 N 条」，`useAckAlertGroup` 逐条发、每次 10 条并发）与页头「全部确认」；查询挂 `alerts.changed`，计数另 60 秒兜底。假后端 `dev/mock/admin/alerts.ts`（五条种子，两条已确认），守卫 `tests/mock-admin-alerts.test.ts`。
  - 徽标：`guardBadges(attention, alerts)` 把待确认告警算进侧栏「安全」的数，落在「日志」页签与「告警」分段；`AttentionBar` 第一项「待确认告警 N 条」。
  - 工作台（`Workbench.tsx`）：安全模块每页页头一个「工作台 N」按钮（N = 待确认告警 + 待复核账号 + 处理中案件），点开右侧抽屉：最近 5 条待确认告警（就地确认、全部确认、看全部）与待处理五项（建议封禁、关注、案件、24 小时要求验证、24 小时本应拦截），每项链到处理页；抽屉打开才取列表。
  - 溯源深链：`#/security/todo/trace?ip=<IP>` / `?account=<用户 id>` 直接打开画像抽屉，`?q=` 预填并搜索（`behaviorLogic.ts` 的 `traceStartOf`，`SearchCard` 按查询串做 key 重挂）。⌘K 的「溯源」组靠它（见 frontend-shells.md）。后端搜索整串是 UUID 时按用户 id 找账号（`security/service/profile.go` 的 `Search`）。
- 访问日志「被拦截」分段（2026-11-13，`ACCESS_VIEWS` 最后一项，地址 `view=blocked`）：防御中心真拦下的请求并进来（后端见 panel-http.md 同名一节）。分类标签「被拦截」，结果是处置（`FETCH_RESULT` 里的 已拦 / 给了假订阅 / 要求先验证，要求先验证是黄色），账号是令牌主人（认不出写「匿名」），动作后接「· 命中原因」（`guard/logic.ts` 的 `reasonLabel`）。「仅错误」也带上它们。防御页的拦截记录多「账号」列（链到溯源画像）。
- 访问日志工具（2026-11-10 第 3 批，`AccessTools.tsx`，对照订阅网关）：工具栏右端「导出」按当前分段与筛选取 `GET v1/access-log/export`（`logic.ts` 的 `accessExportQuery`：同 `accessQuery`、去掉分页；`api.requestRaw` + `saveFile`），最多 5000 条，后端记审计 `security.access_exported`。工具栏下一行「常用筛选」：预设是分段 + IP + 账号片段，存在 localStorage `pandora-admin-access-presets`（`access-presets.ts`，≤10 个、名字 ≤20 字、同名覆盖，脏数据丢掉；登记在 `tests/xss-sinks.test.ts`），点预设直接改地址。IP 格前有勾选框，勾选按 IP 记（同一 IP 的几行一起勾，轮询来的新行不丢，换筛选清空），勾了出 `BulkBar`「加入拦截名单 / 加入放行名单」，弹窗（`AddIpsDialog`：范围缺省订阅与网站、有效期拦截缺省 1 天、备注、原因选填）走防御名单的 `POST v1/guard/rules`，网段与自锁校验在后端。假后端 `dev/mock/admin/security.ts` 的 `accessExport` 与列表同一份筛选（`accessList(ctx, true)`）。

> 从 `screens-admin-security.md` 拆出，按路径单独加载，文字未改。

- 规则审计（pdnd 批 1e，`AuditRulesView.tsx`、`audit-rules.ts`）：日志页「高级」折叠里的一面（`ADVANCED_PANES` 的 `security:logs` → `audit-rules`，地址 `#/security/logs/audit-rules`）。读 `GET v1/guard/audit-rules?days=`（1/7/30/90），每个审计名一行：命中次数、涉及订阅、命中最多的账号（链到用户详情）。只有名字和次数，没有访问目标；帮助在 `page-help.ts` 的 `security:logs/audit-rules`。用户详情「节点访问」页签下方另有「规则审计」表（`GET v1/users/:id/audit-hits?days=`，跟随页签的时间范围）。
