---
paths:
  - "panel/internal/module/security/service/behavior*"
  - "panel/internal/module/security/service/cases*"
  - "panel/internal/module/security/service/verdicts*"
  - "panel/internal/module/security/service/profile*"
  - "panel/internal/module/security/service/simulate*"
  - "panel/internal/module/security/service/trace_mark*"
  - "panel/internal/module/security/service/evidence*"
  - "panel/internal/module/security/service/node_side*"
  - "panel/internal/module/security/service/login_source*"
  - "panel/internal/module/security/handler/behavior*"
  - "panel/internal/module/security/handler/profile*"
  - "panel/internal/module/security/handler/node_side*"
  - "panel/internal/module/security/repo/behavior*"
  - "panel/internal/module/security/repo/cases*"
  - "panel/internal/module/security/repo/login_sources*"
  - "panel/internal/module/security/model/behavior*"
---

# 防御中心：行为判定、案件、溯源、水印、节点侧、登录与注册来源

## 防御中心：行为判定、案件、溯源、水印（2026-11-03，迁移 00089）
- 接口（都在 `security/handler/behavior.go`、`profile.go`）：`POST guard/simulate`（拿表单里的设置重放最近 ≤14 天拉取日志，令牌名单不参与）、`GET guard/attention`、`GET guard/behavior/rules`、`GET guard/verdicts`、`POST guard/verdicts/:user_id/review`、`GET guard/pull-history/:user_id`、`GET|POST guard/cases`、`GET|PATCH guard/cases/:id`（PATCH 带 revision 防覆盖）、`POST guard/cases/:id/snapshots`、`GET guard/cases/:id/diff`、`POST guard/cases/:id/suspend|restore`（重认证）、`GET guard/search`、`GET guard/profile/ip`（只看 7 天：拉取日志没有 ip_hash 索引，不加）、`GET guard/profile/account/:user_id`、`POST guard/trace-mark`（重认证，写审计 `guard.trace_mark`，只记命中的账号）。
- 行为判定是定时任务按拉取日志算：11 条规则（`service/behavior_rules.go`，另 5 条里 2 条已在 V-76 做成「入口」家族，其余 3 条做不了或已由节点家族近似，原因写在文件头），只标记「关注 / 建议封禁」，不自动封号；复核为误报 30 天内不再算待处理。案件快照 `guard_case_snapshots` 有 SHA-256，追加写（BEFORE UPDATE 触发器 `deny_mutation`）。
- 11-24 加第 12 条 `browser_ua_datacenter_pull`（客户端家族，15 分，非强证据）：近 7 天成功拉取里浏览器标识（`uaPoints` = ua_browser，已知订阅客户端不算）且来源为把握 high 的机房 / 云厂商 / Tor / 扫描器 ≥ 3 次；住宅或中把握来源不命中。
- 猜链接：同一来源 10 分钟内试了 `sub_enum_limit` 个不存在的令牌就命中 `token_enum`（进程内计数，订阅 handler 未认证失败时 `NoteDenied` 上报）。
- 订阅水印：`guard_settings.sub_watermark`；标记 = `pdwm-` + HMAC(`InfoHMACSubWatermark`, 凭据 id) 的 base32，嵌法见 `module-subscription.md`。订阅 service 经可选端口 `Watermarker`（guard 的 `WatermarkOn`，读快照）决定是否加；查人经 guard 的 `MarkTracer`（`app/adapters.go` 的 `guardMarks` 包订阅的 `MarkOwners`，一条 SQL 取全部凭据再比对，只给后台用）。

## 防御中心：节点侧（V-73，2026-11-04）
- `security/service/node_side.go` 的可选端口 `NodeSide`（`UseNodeSide`，app 的 `guard_node.go` 适配 node 的 `UserDefense` / `DeviceHolders` / `AccountUsage` / `RuleFacts` 与 subscription 的 `OwnersBySubscription` / `ByUser`；没装配时画像不带节点侧、节点类规则不跑，不算 MissingPorts）。IP 画像多 `node`（该来源在节点防御层的现状 + 用过它的账号），账号画像多 `node`（每日设备数/节点数/流量、各节点、拉取来源里被节点防御层记过的）；没数据为 null，读失败只记警告。
- 行为规则多三条「节点」家族（都不是强证据，进不了「建议封禁」）：`node_multi_device`（20 分）、`node_shared_device`（10 分）、`node_scanner_link`（30 分）。作业读不到节点侧事实就整轮放弃重试，避免把已有的节点类命中当过期清掉。

## 防御中心：登录与注册来源、「入口」两条规则（V-76，2026-11-04，迁移 00092）
- 门户登录成功（`auth.Service.Login`，只 public 域）与注册成功（`identity.CompleteRegistration`）经可选端口 `auth.LoginObserver` / `identity.RegistrationObserver` 通知 guard（`app/guard_node.go` 的 `guardSources`），`guard.NoteAccountSource` 在内存里用 `IPClassifier` 把 ctx 里的来源 IP 归类，**只存归类结果**（ASN、国家、网络性质、是否大陆、次数、首末次，表 `guard_login_sources`），不存 IP 也不存哈希；热路径只动进程内缓冲（≤2000 键），`Run` 每 10 秒落库，每账号最多留 8 个来源（新来源超出丢弃），保留 90 天。认不出（无 ASN 且无国家）的不记。
- 两条规则都不是强证据（`login_source_rules.go`）：`foreign_paid_no_activity_48h`（25 分：境外注册 + 已付款〔order 的 `PaidUsers`，口径同 `HasPaidOrder`，经 `UsePaid` 注入，没接就不跑〕+ 开通 ≥ 48 小时 + 近 7 天无成功拉取 + 流量 0）、`entry_ip_change_subscription_correlation`（15 分：近 7 天登录来源国家与成功拉取来源国家没有交集，拉取 ≥ 3 次，只算认得出国家的；拉订阅经代理时也会命中，所以分低）。只对功能上线之后的登录与注册生效，没有回填。读不到登录来源或付费状态时规则作业整轮放弃重试（同节点侧事实）。
- 账号画像多 `logins`（登录与注册来源列表，没有 IP）。

## 分销订阅单独判定（2026-11-20，迁移 00161）
- 分销商（`subscriptions.reseller`）卖出的订阅按订阅各算各的：拉取行带 `Reseller` 与 `SubscriptionID`，`RunBehavior` 把它们分到 `bySub`，规则同零售（`evalAccount`），结果落 `guard_sub_rule_hits` / `guard_sub_verdicts`（外键级联删除，复核标记按订阅记、跨轮保留）；不并进分销商账号，也不进「共用 IP」的统计。
- 分销商账号本身不再被汇总判定：`AccountFacts` 排除分销订阅，作业里分销商账号一律算「已重算」，上线前的旧命中与判定下一轮清掉；节点侧事实（设备、流量是所有客户合在一起的）也不拿来判分销商账号。
- 接口 `GET guard/reseller-verdicts`、`POST guard/reseller-verdicts/:subscription_id/review`（读与复核，只要登录，复核写审计 `guard.verdict_mark`，对象类型 subscription）；后台「行为判定」页多一张「分销订阅」卡。待处理角标暂不含分销订阅。

> 从 `module-security-http.md` 拆出，按路径单独加载，文字未改。
