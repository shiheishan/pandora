---
paths:
  - "panel/frontend/src/admin/screens/security/RiskTab*"
  - "panel/frontend/src/admin/screens/security/RingsView*"
  - "panel/frontend/src/admin/screens/security/rings*"
  - "panel/frontend/src/admin/screens/security/OverseasView*"
  - "panel/frontend/src/admin/screens/security/overseas*"
  - "panel/frontend/src/admin/screens/security/SwitchesTab*"
  - "panel/frontend/src/admin/screens/security/HomeOverview*"
  - "panel/frontend/src/admin/screens/security/home*"
  - "panel/frontend/src/admin/screens/security/risk.module.css"
---

# 后台 · 安全：风控、降级开关、首页防御概况

- 风控是三段筛选（待处理 / 已标记正常 / 全部，带计数）：待处理取默认列表，另两段取 `include_reviewed=1` 的列表再按有效的「标记正常」过滤（`clusterViews`），两个查询同时发；「标记正常」先确认再提交；成员不显示「最近出现」（后端没有）；成员行末尾「登录记录」链到访问日志的登录分段。三段筛选右侧有「按账号看：溯源总览 › 账号综合排行 →」（`#/security/trace?view=accounts`；风控只按 IP 聚，按账号不另做，10-21）。风控列表下方挂用户块的 `DevicePolicy`，「注册防护」页签挂 `SignupSecurity`（组件归 users/，这里只接线）。
- av4（样稿 admin-v4）：
  - 风控每个聚类一张卡：一行头部（IP、归属地、风险标签、账号数、「标记正常」「禁用账号…」）+ 成员行（四格：邮箱链接、状态、套餐、「登录记录」；手机分两行：邮箱 + 状态 / 套餐 + 登录记录），复核结论（如「已标记为正常，MM-DD 前不再提示」）在卡片最下一行；有效标记正常的卡整张淡显。
  - 降级开关：`Card flush` 里一项一行，暂停中整行 `--danger-soft` 底、开关 `Switch tone="danger"`（红）；缺行的开关不能切换。
  - 注册防护（`users/SignupForm.tsx` 的 security 段）：「人机验证」「注册限制」两节 `SectionTitle variant="group"`，每项一个 kit `SettingRow`（打开才展开配置）；「开启人机验证」= `captcha_provider !== ''`，关掉时前端记住上次选的服务，第一次打开默认 Turnstile；验证服务用 `RadioCards`；邮箱后缀是一行逗号分隔的文本框（11-25 起，离开输入框时规整、校验、去重后经 `auto.commit` 存成数组，上限 `EMAIL_SUFFIX_MAX`）；整页一个 `SaveBar`（提示「保存时要再验证一次身份」），只提交改过的字段。
- 设备策略「接近或超出上限的订阅」（`users/DevicePolicy.tsx`）点行直接按后端每行带的 `user_id` 打开用户抽屉的订阅页签（`GET v1/devices` 的 `user_id`，schema 里必填，`ops.test.ts` 守着），不再按邮箱搜一遍；用户已被删时抽屉自己提示找不到。
- 风控与防御页压短（2026-11-09 后台 UI 第 2 批）：风控一次画 20 张聚类卡，列表下「再显示 N 个（还有 M 个）」，换段从头数；每张卡先列 3 个成员，多的「展开其余 N 个账号」（全展开时整页八千多像素）。防御页各表的时间列（最近命中的请求、行为判定、案件与快照、名单）168 宽、`guard.module.css` 的 `.time` 不换行（150 宽时日期和时刻拆成两行）。
- 风控页的看法（2026-11-10 第 3 批，`RiskTab.tsx` 顶部 `Segmented`「风控看法」，地址 `?lens=`）：同源 IP（缺省，原来的聚类卡片与设备策略）/ 境外注册（`OverseasView.tsx`，数据层 `overseas.ts`）。境外注册：时间窗 7 / 30 / 90 天（缺省 30），概览四格（注册账号、境外注册、已转正与转正率、共用出口未计），按地区一行，名单分「全部 / 已转正 / 未转正」（前端过滤），列：账号（链到用户详情，`traceUserLabel`）、注册时间、注册 IP · 归属地（机房标签）、同 IP 注册、已用流量（没订阅写「没有订阅」）、转正。只看不拦，页面写明「只作线索，不改风险等级」。查询 `useOverseas`，不轮询、5 分钟新鲜。假后端 `overseasReport` 由注册审计现算（种子第 5、16、27、38 位在境外注册，`OVERSEAS_REG`；画像的 `registered_geo` / `registered_overseas` 同步改成按 GEO 现算）。
- 首页「防御概况」（2026-11-13，用户「做第 3 步」，`HomeOverview.tsx`，口径纯函数 `home.ts`）：只在「待处理」页签（安全中心缺省页）的待处理条下面画一张卡，窗口 24 小时 / 7 天（组件状态，不进地址）。四格都是链接：已拦下（已拦 + 给了假订阅）、要求先验证 → 访问日志「被拦截」分段；本应拦（只记录模式下才显示，或有数时）→ 防御 › 订阅；待确认告警 → 日志 › 告警。下面三栏（窄于 960 叠成一列）：为什么拦（两个范围的原因相加取前 5，链到防御 › 订阅）、被拦最多的账号、被拦最多的 IP（各前 5，点了打开溯源画像 `#/security/todo/trace?account=` / `?ip=`）。合计与原因读 `guard/overview`，排行读 `guard/top`，都 30 秒轮询。假后端 `guard.ts` 的 `topHits` 由事件种子现算。
- 每日额度与自动封禁（2026-11-10 第 2 批，后端见 panel-http.md 同名一节）：防御设置页「订阅防御」卡下面一张「拉取额度与自动封禁」卡：每日额度数字框（0 = 不限）+「自动临时封禁坏来源」`SettingRow`（打开才展开次数与时长两个框），默认都关；`logic.ts` 的 `settingsProblems` 与后端同文案。名单表多「有效期」列（`ruleExpiryText`：永久 / 已过期 / 某时到期），自动封禁的行备注前有「自动」标签；添加名单弹窗多「有效期」下拉（`EXPIRY_OPTIONS`：永久、1 小时、1 天、7 天、30 天）。原因 `daily_quota`、`auto_ban` 的中文名在 `REASON_LABEL`，审计 `guard.rule.auto_ban` 在 `ACTION_NAMES`。假后端 `dev/mock/admin/guard.ts` 同口径（种子带一条自动封禁）。
- 风控「关联团伙」看法（`?lens=rings`，`RingsView.tsx`，数据层 `rings.ts`，11-10 第 3 批 d）：说明一句（连线规则、共用出口、只作线索）、概览三格（团伙、涉及账号、共用出口未连线），每伙一张卡（沿用风控卡片样式）：人数、依据摘要（`linkSummary`，5 人以上红、3 人以上黄）、最近出现；每条连线一行（`linkText`：类型、IP、账号数，设备连线接 `deviceText`）；成员前 3 个，多的展开（邮箱链到用户详情、状态、注册时间、登录记录）。一次画 20 伙。假后端 `ringsReport` 由注册审计与 `DEVICE_PROBES` 种子现算（第 7、19、33 位连成一伙，第 40 位同款设备换 IP 不连）；与 Go 不同处：设备这一路不按 IP 上的账号数判共用出口（种子小）。

> 从 `screens-admin-security.md` 拆出，按路径单独加载，文字未改。
