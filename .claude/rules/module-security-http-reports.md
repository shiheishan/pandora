---
paths:
  - "panel/internal/module/security/service/gateway_history*"
  - "panel/internal/module/security/service/probe*"
  - "panel/internal/module/security/service/block_report*"
  - "panel/internal/module/security/service/event_owners*"
  - "panel/internal/module/security/service/top_hits*"
  - "panel/internal/module/security/service/autoban*"
  - "panel/internal/module/security/handler/gateway_history*"
  - "panel/internal/module/security/handler/probe*"
  - "panel/internal/module/security/handler/top_hits*"
  - "panel/internal/module/security/repo/gateway_history*"
  - "panel/internal/module/security/repo/probe*"
  - "panel/internal/module/security/repo/top_hits*"
  - "panel/internal/module/security/model/gateway_history*"
---

# 防御中心：网关历史、探测路径、拦截报告、排行、每日额度与自动封禁

## 网关历史归档
- `guard_gateway_history`（00155）归 security，只保存净化后的七七云历史；证据加密、只追加、按来源编号幂等，同编号内容不同拒绝覆盖。历史不参与实时统计、评分、名单或自动封禁；用户彻底删除会清其已关联归档。`user_id` 外键是 RESTRICT（00156）：只追加表不能用 SET NULL / CASCADE，外键动作会触发语句级 `deny_mutation`，连带任何删用户都失败。
- `GET v1/guard/gateway-history` 只要后台登录，收 kind/ip/user_id/anonymous/limit/offset，返回 rows/total/summary；summary 是全档四类来源、关联/未关联记录数与去重账号数，不受筛选和分页影响。anonymous 只收 all/loopback/private/unknown/identity_unknown（最后一类=未关联但来源已记录），都要求 user_id IS NULL；这是现状分类，不推断原始匿名原因。行带原始时间、身份（可空）、来源质量、摘要、解封证据与内容 SHA256。导入与按批次撤回仅本机 `admin gateway-history`，不开放 HTTP 写口；撤回函数登记运行角色白名单。
- `source_id` 标识归档记录，`user_id` 是原记录关联的账号，可空的 `request_id` 才用于核对请求。导入的编号规范成小写；无编号时沿用旧摘要字节，后台响应显式返回 `request_id: null`，不按时间、IP 或尾号补号。网关放行不等于订阅已生成或客户端已收到。
- 后台只读 `GET v1/guard/request-lookup?request_id=<完整 UUID>`：两来源独立按小写全号精确读取，各返回最近 20 条与 `has_more`，不做全档计数。只从匹配归档的证据提取明确的白名单 `action`；缺失或不识别回 `null`，不回传自由文本、摘要或原始证据。拉取由 subscription 读凭据属主、订阅份/凭据编号、家族、格式、结果和运维标记，不解封原始 UA/IP 或令牌。任一来源读取失败整次报错；只比全号，不按 IP、属主、尾号或时间补配，不认定身份和送达。
- 回环保留原记录但不进入来源命中排行与拉取行为关联，IP 画像拒绝用回环关联账号；不得因此豁免限流或鉴权，运维仍只认 Ops 标记。

## 防御中心：探测路径（V-75，2026-11-04，迁移 00091）
- 公开引擎（public）的 NoRoute 先调 `guard.NoteProbe(ctx, ip, ua, path)` 再回统一 404（`serve.go`，只记公开引擎；域名分工拦下的请求不记）。`security/service/probe.go`：路径净化 `sanitizeProbePath`（令牌形状的段换 `***`、≤6 段、≤128 字符、非 ASCII 换 `?`）、UA 归成固定类别（工具关键词 / browser / empty / other），热路径只动进程内缓冲（≤2000 键）和一次 Redis PFADD（键 `guard:probe:<日>:<哈希>`，72 小时过期，不存 IP），`Run` 每 10 秒 `flushProbes` 落 `guard_probe_daily`（每天最多 500 个新 (路径, 类别)，超出丢弃并记 Warn），每小时清 30 天前的行。
- 订阅入口 `/:prefix/:token` 吃掉所有两段 GET 路径：失败时第一段不是 12 位十六进制（不是订阅前缀）的，`noteDenied` 改记探测路径、不再算猜令牌；是订阅前缀形状的仍走猜链接检测。
- `GET v1/guard/probes?days=1..30`（只读，登录即可）：合计次数、客户端类别占比、前 100 个路径（次数、来源数〔单日最大值，估算〕、类别分布、最近一次）。只统计，不进判定、不自动封。

## 防御中心：拦截报告（2026-11-13，迁移 00151；用户「按方案做」，参考别家订阅网关的「管理员 IP 黑名单拦截」通知）
- 开关 `guard_settings.block_report`（缺省关，防御设置「拉取额度与自动封禁」卡里一行）。拦截模式下名单类原因（`token_deny` / `ip_deny` / `auto_ban` / `ua_deny`，`blockReportReasons`）拦下一次带令牌的订阅拉取时，热路径只非阻塞入队（`noteBlockHit`，队列 128）；`Run` 每 10 秒 `processBlockReports`：一趟最多查 `blockReportBatch`（10）个，其余这趟丢掉（扫描器用随机令牌刷也打不满库）。
- 一次报告（`service/block_report.go` 的 `reportBlock`）：先 `EXISTS guard:brep:<哈希前 16>:<来源网络>`（报过的不再查库）→ 经可选端口 `BlockedSubs`（app 的 `guardBlockedSubs` → subscription 的 `BlockedTokenOwner`，与拉取同一条 `PullByTokenHash`，凭据有效或宽限内、订阅生效或可救回才算）→ `SETNX` 同一键 6 小时（令牌无效不写键）→ 邮箱（`UserDirectory`）、归属地（`GeoLookup`）、网络类型（`IPClassifier`）、同令牌 24 小时来源数（`guard:tip:` 的 HLL）、近 7 天拉取（`FetchByUser`，≤2000 行）→ `blockReportAlert` 纯函数出告警：标题「名单拦下了有效订阅」、`Server` 是命中原因（如「IP 黑名单」，告警卡上显示成「订阅防御 · IP 黑名单」）、正文含结论、邮箱打码（`maskEmail`）、套餐、剩余流量、到期、令牌指纹（哈希前 12）、来源与归属、客户端、风险分（`score`）、近 7 天成功 / 失败 / 来源数 / 最近成功；建议按 `blockVerdict`（家宽或手机且别处正常在用 → 疑似误拦；机房 / 扫描器 / 来源 ≥10 → 疑似外泄；分数 ≥60 → 高风险；其余「已拦下」）。级别 warn，`Trace` 是 `account=<用户 id>`。只报告，不改拦截、不封号；监控模式不报。
- 没接 `UseBlockedSubs` 时开关打开也不出（可选端口，不进 MissingPorts）。守卫 `service/block_report_test.go`（只报一次、关着 / 只记录 / 令牌无效 / 没被拦都不报、一趟只查 10 个、结论分档、正文不带令牌与完整邮箱）。

## 防御中心：订阅链接预览与空 UA 拒收（2026-11-26 起做预警，2026-11-29 用户改「只拦截、只记录，不进告警不发 TG」）
- 只对订阅拉取路由（`/:prefix/:token` 与旧地址兼容）生效：handler 调 `CheckPull`；私有 DoH 调 `Check`，不看下面三条（DoH 客户端多不带 UA，5d85a81e6 曾因此误拦 DoH 约 15 分钟）。守卫里新加按 UA 判的原因，先确认订阅范围下的全部路由。
- 订阅拉取、带令牌、不在 IP / 令牌放行名单：UA 为空（去空白后）判 `empty_ua`；UA 命中聊天 / 社交软件链接预览表（`ua_kind.go` 的 `previewUAs`：微信、QQ、钉钉、飞书、Telegram 等）且不在 UA 放行名单判 `link_preview`。两者都在名单类之后、来源网络之前，enforce 下回伪装 404，监控模式只记「本应拦」；只写一条拦截事件，**不出告警、不发 Telegram、不进拦截报告、不进自动临时封禁**。`simulate.go` 同口径（有账号的拉取行）。
- 脚本 / 命令行 / 爬虫 UA（`scriptUAs`）照常放行，只记一条观察事件 `script_ua`（detail 写工具名），不预警。
- 识别顺序：预览表 → 真客户端表（`clientUAs`，带 okhttp / java 库名也不算脚本）→ 脚本表；浏览器与没见过的 UA 不记。UA 可伪造：伪装成预览或空 UA 只会让自己拉不到，所以可以拒收。新增平台只改 `previewUAs`，片段要够长，别用 `signal`、`zoom` 这类短词。
- 11-29 查过：近 7 天订阅拉取里空 UA 没有一次成功（全是已吊销 / 不存在 / 出错）；拉取日志不记 DoH 的成功请求，DoH 认证失败（已吊销、不存在）与拉取同一条路径、也落拉取日志，自迁移 00177 起这些行 `format = 'doh'`（拉取的失败行 format 为空），更早的行仍要按 `request_id` 对 serve.log 的路由（`/:prefix/:token/dns-query`）区分；评估 UA 类拒收的影响要另看 serve.log 里 `dns-query` 路由的状态码。守卫 `ua_kind_test.go`。

## 防御中心：拦截记录标账号、访问日志「被拦截」分段（2026-11-13，迁移 00152；用户「拦截/告警/谁被封」「先做 1 和 2」）
- 拦截记录（`GET guard/events`、IP 画像里的事件）每行多 `user_id`（可空）与 `email`：`service/event_owners.go` 的 `fillOwners` 按令牌哈希经 `BlockedSubs.TokenOwners`（subscription 的 `TokenOwners`，含已吊销的凭据，一条 SQL 走 `token_hash` 唯一索引）认主人，再经 `UserDirectory.Emails` 补邮箱；一页最多两条 SQL，尽力而为，读失败只记 Warn。前端 `guard/ScopeView.tsx` 的「账号」列链到 `#/security/todo/trace?account=`，认不出照旧显示令牌指纹。
- 访问日志并进防御中心**真拦下**的请求（`hitVerdicts`：blocked / honeypot / challenged；只记录与「本应拦」不算）：identity 的必需端口 `AccessBlocks`（app 的 `accessBlocksAdapter` → security `HitEvents`）。行的分类 `blocked`、动作 `guard.<范围>`（前端 `ACTION_NAMES` 有，Go 守卫的 `frontendOnlyActions` 登记了这两个伪动作）、结果是处置、`reason` 是命中原因（DTO `reason`，omitempty）。全部与「仅错误」（outcome=error）带上它，其余结果与分段不查。按账号筛时先经 `BlockedSubs.TokenHashesByUsers` 取账号名下全部令牌哈希（≤2000），再按 `token_hash` 查（`guard_events_token_idx`，00152）；网站范围的拦截没有令牌，按账号筛不出来。假后端 `security.ts` 经 `setGuardHitSource` 由 `guard.ts` 登记数据。守卫 `security/service/hit_events_pg_test.go`、`identity/service/ops_access_blocked_pg_test.go`、`tests/mock-admin-security.test.ts`。

## 防御中心：首页两张排行（2026-11-13，用户「做第 3 步」）
- `GET v1/guard/top?hours=1..720`（缺省 24，只要登录，`handler/top_hits.go`）：被拦最多的来源 IP（带归属地）与账号，各前 10，外加认不出主人的令牌命中条数 `unknown_token_hits`。读 `guard_events`（窗口走 `guard_events_at_idx`，两条 GROUP BY），算「命中规则」的处置（`rankVerdicts`：本应拦 / 已拦 / 本应给假订阅 / 给了假订阅 / 要求验证，观察不算，与总览「命中」同口径）；次数是事件条数，同一来源一分钟内重复只算一条。账号排行先取前 500 个令牌（`topTokenScan`）经 `BlockedSubs.TokenOwners` 认主人再按人合并（`tokens` = 被拦过的链接数），认主人、补邮箱失败只记 Warn。合计与原因不在这里，前端用现成的 `guard/overview`。守卫 `service/top_hits_pg_test.go`、`tests/mock-admin-guard-top.test.ts`。

## 防御中心：每日拉取额度与自动临时封禁（2026-11-10 第 2 批，迁移 00127）
- 用户定「开关不开，不然会误杀很多人」：`guard_settings.sub_daily_pull_limit`（0 = 不限，缺省 0）与 `auto_ban`（缺省关）默认都不生效；`auto_ban_hits`（5–10000，缺省 30）、`auto_ban_minutes`（5–43200，缺省 60）保存时填 0 补缺省（`withBanDefaults`）。
- 每日额度（`service/autoban.go` 的 `dailyPulls`）：只管订阅，同一令牌北京时间一天的拉取在 Redis `guard:daily:<yyyymmdd>:<哈希前 32 位>` 上 INCR（26 小时过期），超了原因 `daily_quota`，按处置方式记或拦；排在猜链接之后、按来源限流之前，只数还没被前面拦下的；令牌 / IP 放行整体豁免；Redis 不可用时不计不拦。配置模拟按「账号 × 北京日」近似（日志里没有令牌）。
- 自动临时封禁：只管订阅。热路径只计数（进程内 `banTracker`，按 `sourceNet`，10 分钟窗口，≤20000 个来源）。坏请求 = `NoteDenied`（不存在 / 失效的令牌）加命中 `token_enum` / `rate_ip` / `ua_deny` / `scanner_ip` / `score_block`（`autoBanCounts`；每日额度与机房来源不算）。到阈值非阻塞入队（256），`Run` 每 10 秒 `processBans` 后台处理 ≤20 个：放行名单里的不封、7 天内拉成功过（`FetchByIP` 有 ok / expired）的不封，否则 `repo.UpsertAutoBan` 写 `guard_rules`（ip、deny、subscription、`source='auto'`、`expires_at`）；已有自动封禁只把到期往后推，已有手加的同一条不动。审计 `guard.rule.auto_ban`，告警中心每天一条 `guard-autoban:<日>`（提示级）。监控模式下也写名单（名单在监控模式只记「本应拦」）。快照里自动封禁单独一个集合，命中原因 `auto_ban`。
- 名单有效期：`guard_rules.expires_at`（空 = 永久）与 `source`（manual / auto；CHECK：auto 只能是带到期的 IP 拦截，到期必须晚于 created_at）。`POST guard/rules` 多收 `expires_minutes`（0–525600，0 = 永久）；`GET guard/rules` 每行多 `expires_at`、`source`。快照（`AllRules(now)`）只读没到期的，`Run` 每小时 `PurgeExpiredRules` 删到期的。迁移 Down 先删带到期的行再删列（否则它们会变成永久规则）。

> 从 `module-security-http.md` 拆出，按路径单独加载，文字未改。
