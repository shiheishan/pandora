---
paths:
  - "panel/internal/module/subscription/**"
---

# 订阅模块（状态、交付、拉取、续费）

## 状态口径（全仓库只认这里）
- 库里 `status` 只有 `active` / `expired`（`service/types.go`）；产品上的「能不能续费、叠加、换套餐」用 `StateAt` → `StateLive` / `StateRevivable` / `StateEnded`，关窗只看 `renewal_closed_at`（`service/state.go`）
- `State.AcceptsChange()` 是可续费、可叠加、可变更的唯一判定（`Renew`、`Stack`、`Extend`、`ChangePlan`、order 侧下单前都应对齐）
- 「当前订阅」：`SummariesByUsers` / `ByUser` 里 `currentIndex`（生效优先 → 到期晚 → 创建晚）（`service/read.go`、`service/state.go`）；后台别另写一套
- `status` 转换表只在 `CanTransition`（`active↔expired`）；关窗只写 `renewal_closed_at`、不经 `transition`（`service/state.go` 注释）

## 谁能连、能拉哪些线（与 node 分工）
- 节点名单：`Service.ServingSubscriptions` + `repo.ServingSubscriptions`（生效且未耗尽流量：本期窗口里没有 `remaining <= 0` 的限额行，remaining 含送的量；一次性套餐流量用完后订阅仍 active 但不进名单；账号、套餐绑池、池用户组不在这里判）（`service/serving.go`）；结果带 `PlanID`，node 按套餐取线路（catalog `PlanPools`）
- 管理员订阅拿全部在线节点（2026-10-29，`service/admin_nodes.go`）：管理员名单归 auth，经 `AdminDirectory` 端口（`UseAdmins`，auth 的 `AdminIDs` 实现，在 `MissingPorts` 里）每次现取，不读 `admins` 表。`ServingSubscriptions` 给每份订阅带 `Admin`，并把管理员的订阅从「流量用尽移出名单」里豁免（`repo.ServingSubscriptions(ctx, now, adminIDs)` 的条件 `s.user_id IN ? OR NOT EXISTS …`；状态与到期照常判）；拉取时 `NodeQuery.Admin` 由 `isAdmin(row.UserID)` 填，读名单失败拉取就失败、不降级成普通用户。节点侧口径见 `module-node.md`；授予/取消管理员的名单纪元由 auth 经 identity `NotifyRosterChanged` 推进
- 订阅里的线路列表：`NodeSource.DeliverableNodes` 由 node 实现（`node/service/node_source.go`），`NodeQuery` 带 `PlanID`（线路池按套餐绑定），subscription 经 `UseNodeSource` 注入；没装配拉取/预览回 `ErrDeliveryUnavailable`（503）（`service/nodes.go`、`service/pull.go`）
- `DeliverableNodes` 的结果按（套餐版本, 用户组）在 node 进程内缓存 5 秒、被所有命中者共享：拉取与预览只读不改返回的切片和 `Config`（`node/service/delivery_cache.go`）
- 拉取路径先判主人 `identity` 账号 `active`、再调 `DeliverableNodes`，用户组取自同一次 `Owners.Get`（`identitysvc.User.UserGroupID`），不另读；门户预览 `MyNodes` 还要求 `StateLive` + 有效凭据，只给名称、协议、倍率（节点标签只在后台用，门户不显示，用户 2026-10-14 定）（`service/pull.go`、`service/nodes_preview.go`）
- 池用户组限定：node 侧只有 `poolAdmits`（`node/service/delivery.go`）；默认组（`user_group_id` 为空）进不了限定了组的池
- 没划进池的节点不服务任何人（fail closed）；心跳超时、运行异常不在 SQL 里硬删，线路侧用 `preferFresh` 分层（`node/service/delivery.go`）
- 影响名单的事实变了：写路径里调 `notifyRoster` → 提交后 `RosterNotifier.SubscriptionsChanged`（node 注册）（`service/service.go`、`service/rotate.go`）；换备注名 `SetMyLabel` **不**通知名单

## 订阅拉取（`GET /:prefix/:token`）
- 认证不缓存；前缀进程内 `atomic.Pointer` 缓存，不对就不查库（`service/pull.go`）
- 除「令牌有效、可救回」外一律 `ErrPullDenied` → handler 伪装 404；过期回 200 + `render.RenderExpired`（`service/pull.go`、`handler/subscribe.go`）
- 凭据可用：`active`，或已吊销但 `grace_until` 仍晚于 now；换链接 `rotateLocked` 吊销时 `grace` 传 nil、立即失效（`service/pull.go`、`service/rotate.go`）
- 令牌按 `token_hash` 查库后再 `hmac.Equal`；短于 16 字符不查库（`service/pull.go`）
- 凭据每小时拉取上限是 settings 的 `subscription.fetch_limit_per_hour`（缺省 60、1–10000），拉取经 `SubscriptionDelivery` 每次现读，改了立即生效；后台在订阅附加设置卡改（`GET/POST v1/settings/subscription` 的 `fetch_limit_per_hour`，部分更新）。
- 每个用户手里还算一份的订阅数 `HeldCountsByUser`（`service/user_caps.go`、`repo/user_caps.go`，一条 SQL：`renewal_closed_at IS NULL`，即 `StateLive` 加 `StateRevivable`；能续回的也算一份是用户 10-20 的产品决定）给 order 查每人订阅数上限用。别和按套餐计数的 `LiveSubscriptionCounts`（`service/report_reads.go`，catalog 用）混了。
- 成功/过期提示才占凭据每小时限流；未认证失败按来源 IP HMAC 采样落库（`service/pull.go`、`service/fetchlog.go`）
- 给 identity 溯源总览的读（`service/trace_reads.go`，实现 identity 的 `TraceFetches` 端口，10-20）：`TraceFetchIPs` 按来源 IP、`TraceFetchUsers` 按用户聚合拉取日志，各一条 SQL，走 `subscription_fetch_log_time_idx (fetched_at)`，都先在原表窄聚合（按 IP 的是 (ip_hash, ua_hash, user_id)，按用户的先按 (credential_id, ip_hash, ua_hash, ua_family) 不连表分组、再连凭据并到用户），后面的 CTE 从窄聚合派生，不物化整窗原始行；`TraceFetchUsers` 只补查（Limit = 0）时先取这些用户的凭据、走 `subscription_fetch_log_cred_idx`，共用 IP 再按这些 ip_hash 过滤同窗口别人的拉取，这一步的 CTE `other` 必须 `MATERIALIZED`（只引用一次会被内联进 EXISTS，拉取表没有 ip_hash 索引，每个 IP 全表扫，30 天实测 24 分钟）；按明文补查的 IP 在这里规范写法后用 `InfoHMACSubAudit` 算哈希（与审计盐不同，两路只按明文合并）；排序列只从 repo 白名单取。30 天窗口约等于整张表（保留 31 天）的扫描。10-20 在性能测试机（PG 按生产 drop-in 限 512MB、work_mem 4MB）实测 400 万拉取行、30 天窗口中位数：按 IP 10.3 秒、按用户 6–6.4 秒、只补查 3.4 秒；7 天都在 1.2 秒内、24 小时 0.25 秒内（`ops-local/netcup-perf/trace-explain-20261020/`）。按 Profile-Update-Interval 12 小时，1 万用户约 150 万行；`pandora_app` 语句超时 15 秒，到这个量级前改按日汇总表，不加 ip_hash 索引（拉取是最热的写路径）
- `Profile-Update-Interval`：正常 12 小时，过期 1 小时；续费页 `renewalPageURL`（`service/pull.go`）
- 查询参数：`target`/`flag`/`type` 选格式（`subscribeTarget`）；`types` 按协议过滤、`filter` 按名字关键字过滤（`render.ParseTypes`/`ParseKeywords`，口径照 Xboard）（`handler/subscribe.go`）
- 订阅附加设置（信息节点、协议前缀，settings 的 `subscription.info_nodes` 等）与订阅域名分组（本模块的表）在拉取侧走进程内快照，30 秒过期（`service/pull_extras.go`）；附加设置由 settings 在提交后经 `SubscriptionExtrasListener` 回调 `SubscriptionExtrasChanged`（`pullExtras.invalidate`：代号加一并清空，失效前开始的重读读完也不写回），本进程保存订阅域名后同样调 `invalidate()`；快照里记着读库前的代号，读时与当前代号比对（`fresh`），所以即使在「比完代号、写回之前」失效、旧内容被写了回去，也会作废重读。30 秒只是兜底。重读失败时有旧快照就沿用、打 Warn、5 秒后再试，没有旧快照才让拉取失败；若请求 context 已取消且错误链含 `context.Canceled`，则直接返回，不沿用旧快照、不延长重试窗口；请求到期（deadline）与其他依赖故障仍沿用旧快照。
- 信息节点的「距下次重置」用 `PullByTokenHash` 里同一行配额顺带取的 `traffic_period_end`（`PullRow.TrafficPeriodEnd`），不另查库；`Subscription-Userinfo` 的总量 = 这一行的上限 + 送的量（`bonus_value`，不限量的行按 0）
- 订阅域名分组（迁移 00048，三张表 `subscription_domain_groups`、`subscription_domains`、`subscription_domain_group_user_groups`，属本模块；用户 10-14 定，取代 settings 的 `subscription.link_base_urls`）：
  - 选组：用户组分到的组 → 缺省组 → 都没有用当前主域名（`Delivery.siteBase` 读 settings 的 `SiteURL`；`service/domain_set.go` 的 `groupFor`、`domainGroupFor`）；只有缺省组时不查用户组
  - `MyLinks`、换链接组内按有效权重随机（`pickWeighted`，crypto/rand），有效权重 = 基础权重（1–100）× 分数；Surfboard 托管配置取组里基础权重最高的、同权重取前面的（`stableBaseURL`、`subscribeURLFor`）；过期提示的续费页与 Surfboard 的兜底同样用当前主域名（`siteBase`）
  - 分数在 Redis，每个域名一个 hash `subdom:score:<base_url>`（`service/domain_scores.go`），按访客地区分三级 field：全国 `*`、省 `<省>`、省+运营商 `<省>|<运营商>`；value `"<值四位小数>|<unix 毫秒>"`，每次写重设 key 的 TTL 7 天（不用 HEXPIRE）。**全国存绝对分**：6 小时半衰期向 1 衰减、夹在 [0.1, 3]（下限大于 0：任何域名都不会被压成 0；上限防独占）。**省存相对全国的偏移、省|运营商存相对省的偏移**（10-20 审查阻塞 1 返工）：同样 6 小时半衰期、向 0 衰减。**写偏移时按上一级当前的读分夹**（10-20 复审阻塞 1）：在同一段 Lua、同一个 hash 里先把上一级衰减到 now 算出读分 p（上一级过期按 0 的口径不变），旧偏移先夹到 [0.1 − p, 3 − p] 去掉余量，再加这次的加减量、再夹一次；同一次写里先写上一级、下一级按更新后的上一级夹（`Apply` 的 field 按字典序，`*` 在前、省是省|运营商的前缀；探测脚本按从粗到细的顺序写）。Redis 不可用按基础权重，不让生成链接失败。旧的单 hash `subdom:score` 不迁移不兼容读（10-20），靠 TTL 消失
  - 分桶（10-20，某省某运营商失败只降那一桶）：地区来自 ip2region（`internal/pkg/geoip`，经可选端口 `UseGeo` 注入，不进 MissingPorts；没放数据文件时只用全国一级）。只认 `Country == "中国"`、省非空（≤32 字符、不含 `|` `*`）、不是机房/本机/内网的 IP；运营商规整成电信、联通、移动（铁通并入）、教育网、广电、其他 6 类（`service/domain_region.go`）。一次信号的加减量加在它写到的每一级上（地区不可用只写 `*`）：全国加在绝对分上，省、省|运营商加在偏移上。读：`Read` 收访客地区，对组内每个域名一次 pipeline HMGET 三个 field，读分逐级夹：读_省 = clamp(全国分 + 省偏移, 0.1, 3)，读_省|运营商 = clamp(读_省 + 省|运营商偏移, 0.1, 3)（`combineLevels`，与 Lua 的 `level_read` 同口径），再交 `pickWeighted`；全国分没有记录当 1、**不受新鲜度约束**（与分桶前一致，24 小时没写也照常按衰减后的值算）；细分级 24 小时没写（`domainScoreFresh`）或解析不了，偏移当 0——读和写都这样（`apply_delta` 遇到过期偏移按 0 起步，过期的负偏移不会被一次新信号「复活」）。为什么存偏移不存绝对分：存绝对分时稀疏的细分桶从中性分 1 起步、按域名各自回落，一次本地成功能把某域名在当地从全国的 3 拉到约 1.05，有本地数据的输给没数据的，单个凭据还能绕开探测门槛改写当地的分；存偏移后同组域名在任何地区都按全国分同一口径比，细分级只在上面加减。由此钉住的性质（单测见 `domain_scores_test.go`）：任何一次成功信号都不会让该域名在任何地区读到的分数降低；单个凭据一小时内能让某地区读到的分数比上一级多出的不超过一次拉取信号 0.05（拉取只加不减，稳态每级不超过 0.05 / (1 − 0.5^(1/6)) ≈ 0.46）。为什么偏移要按上一级的读分夹（复审阻塞 1）：偏移各自夹 ±2.9、读分最后才夹时，细分级会攒下看不见的余量——拉取多的省把省偏移顶到 +2.9 后，某个运营商封了这个域名，省|运营商偏移压到 −2.9 读分也还是 3；全省被封要 4–5 小时才开始降。按上一级夹之后，同一个省里别的运营商的拉取只能把省一级顶到 3、不留余量，被封那个运营商的失败直接落在读分上（单测 `domain_scores_scenario_test.go`：全国 3、广东联通每小时 50 个凭据拉取、广东电信 5 个账号报失败，广东电信每轮都降、第 2 小时 ≤ 2，广东联通每批拉取冲刷后回到 3（某次失败与下一批拉取之间省一级会短暂下探，这是省一级聚合本来的行为）；全省被封第 1 小时内就降）。全国分向 1、偏移向 0 用同一个半衰期，「读分 − 1」在两次写之间按同一系数缩，写入时在界内之后就一直在界内；余量只会在上一级被别处拉高时短暂出现（别的省把全国分拉高，或同省别的运营商把省一级拉高），读分逐级夹所以看不见，那一级下一次写入先夹旧值就去掉。被封后的降速（持续有 ≥5 个账号上报时）：约 2 小时降到 2 以下、约 5 小时到 1、约 9 小时到下限；上报不足 5 个账号的小运营商更慢。要更快只能放宽失败方向的封顶或门槛，代价是串通账号压分同比加快（10-20 维持现状，交用户确认）。探测的 net 计数记的是请求的变动量，被夹掉的部分不计入分数，封顶只会更紧。生成链接（`linkBase`）按请求 IP 查一次归属地；Telegram /sub 的 IP 是 Telegram 服务器，自然只用全国分。后台 `AdminDomainConfig` 只读 `*`
  - 已知限制（10-20 审查建议 1）：地区按 nginx 写的 X-Real-IP 判。部署只给一种真实 IP 还原：Cloudflare（`update-cloudflare-realip.sh` 写官方回源网段、`real_ip_header CF-Connecting-IP`；10-21 删了容器版，它的 `PANDORA_REALIP_FROM` 一并没了）。订阅域名放在别的 CDN 或国内中转后面、没按上面配时，记到的是边缘节点的地址：国内 CDN 节点在 ip2region 里的运营商常写成电信、联通而不是机房，会被当成住宅、记进边缘节点所在的省与运营商，分桶失真（只影响细分级，全国一级照常）。代码不处理，在 Cloudflare 后面的部署按 README「部署」跑 `update-cloudflare-realip.sh`
  - 拉取信号：经**令牌主人所在组**的已登记域名（`hostBaseURL` + `groupHas`，Host 可伪造，别组的不算）到达的成功拉取 +0.05，按拉取者 IP 的地区记三级；同一凭据对同一域名每小时只记一次（进程内去重表，上限 5 万条），归属地在去重通过之后、锁外才查（不在每次拉取上查）；攒批按（域名, 省, 运营商）分桶，冲刷时同一域名各地区的信号在全国一级相加、同省各运营商的在省一级相加，全国加在绝对分上，省与省|运营商加在偏移上（`expandBuckets`）；进程内攒 10 秒一批写，不给拉取加往返。冲刷在下一次拉取或下一次读分数（生成链接、后台查看）时顺带触发，没有定时任务，低流量时会滞后到那时；丢一批只影响增速
  - 探测信号（用户 10-14 重申「成功加权、失败降权、保留随机性」，失败信号是产品要求，只靠拉取给不出失败）：门户「我的套餐」页登录后 `POST /v1/sub-probe/ticket`（按账号每小时 6 次）领票据，隐藏 iframe 打开 `GET /v1/sub-probe/frame?t=`，探测页对本组每个域名 `GET <域名>/v1/sub-probe`（204，5 秒超时），再凭票据 `POST /v1/sub-probe/report`（`service/domain_probe.go`、`handler/probe_frame.go`）。成功 +0.1、失败 −0.3
    - 为何用独立探测页：门户入口页对匿名访客一样，CSP 列订阅域名就公开了只给某些组的域名、能从门户反查订阅域名（审查 10-14 应改 1 方案三）。入口页 CSP 不含任何订阅域名，只多一个 `frame-src 'self'`（`app/portal_csp.go`），入口页也不读库；探测页的 CSP 按请求生成，connect-src 只有 `'self'` 与本人所在组的域名，脚本固定、按 sha256 放行，`frame-ancestors 'self'` 并去掉全局的 `X-Frame-Options`。不许用 `connect-src https:` 之类放宽
    - 票据：HMAC（主密钥 HKDF 用途串 `crypto.InfoHMACSubProbe`），5 分钟，绑账号 id 与所在组指纹（组 id + 组内域名按顺序，`groupFingerprint`）；探测页与上报都复核签名、过期、账号仍有**不是注册试用发的**生效订阅（`repo.HasLiveNonTrialSubscription`：口径同 `StateLive`，再排除 `subscription_trials.subscription_id` 里的订阅；试用订阅续费后 id 不变，仍不算）、当前组指纹一致，任一不符统一 401「探测票据无效或已过期」。没有这样的订阅或组里没域名时票据接口回空串，门户不开 iframe。票据与探测页读配置走 30 秒快照
    - 为何排除试用（审查 10-14 应改 1）：注册试用人人一注册就有、不花钱，若试用也能领票据，开几个号就凑够「3 个不同账号」，防操纵形同虚设；要求非试用订阅，凑人数的成本就是几份付费订阅。拉取信号不受此限（它要真实拉取，且封顶见下）
    - 票据一次性键 `subdom:probe:ticket:<nonce>` 的 TTL 固定为票据有效期 + 1 分钟（`probeTicketKeyTTL`，覆盖验签容许的 60 秒时钟偏差），不按本进程时钟算剩余时间：多进程时钟有偏差时也不会在键过期后、票据还有效时留出重放窗口
    - `/v1/sub-probe`（GET/HEAD）只在请求 Origin 恰好等于门户源（`PortalOrigin(ctx)`：当前主域名规整成浏览器的源形状，小写、去掉 https 的 `:443` 与 http 的 `:80`，不是 http(s) 或解析不了为空）时回 ACAO，`Vary: Origin`；CORS 中间件挂在限流前，429 也带 ACAO。探测页把 429 与 5xx 当「不计」，被 CSP 拦下（`securitypolicyviolation` 按 origin 精确比）也不计
    - 探测页自检门户源（审查 10-14 建议 2）：探测页数据块带 `portal_origin`；门户源为空时服务端不列任何域名，脚本发现 `location.origin` 与 `portal_origin` 不一致时不探也不报。原因：主域名配错、改主域名期间经旧域名或别的主机名打开门户时，订阅域名的 CORS 只认门户源，探出来全是「失败」，报上去会冤枉所有域名
    - 防操纵（应改 3，`service/domain_probe_scores.go`，一次上报一段 Lua）：票据一次性（`subdom:probe:ticket:<nonce>`）；账号×域名每 30 分钟最多记一次，成败都算（`subdom:probe:seen:`）；成功与失败对称：同一小时桶里全国一级 ≥3 个、省与省|运营商两级 ≥5 个（`probeMinReportersRegional`，10-20 审查应改 1：小桶里能抵消的真实拉取少，细分级门槛更高）不同账号报同一域名成功才加分、报失败才扣分，凑够的那一个起生效（`subdom:probe:ok:` / `subdom:probe:fail:` 两个上报人集合，固定小时桶）——成功也要多人，是为了防单个账号长期把某域名顶高、把用户引向被监控的域名（主 Agent 10-14 定）；每个域名每小时每一级探测净变动封顶 ±0.5（`subdom:probe:net:`）；只收票据所绑组里的域名。地区取上报请求的 IP（上报者的地区，`ReportProbeResults` 从 `reqmeta` 取），一次上报对三级同时生效：seen 仍按账号×域名，ok/fail/net 按级别分开计（键 `subdom:probe:ok:<base>|<field>|<小时桶>` 等，`probeLevelName`），封顶三级都是 ±0.5/h，门槛全国 3、细分级 5（10-20 定：不因分桶放宽防操纵）。细分级加减在偏移上，所以细分级的封顶就是「相对上一级每小时最多偏 0.5」；三级都凑够人数时，某省某运营商的访客读到的分数一小时最多动 ±1.5（全国、省、省|运营商各 0.5）。拉取信号不受这些限制，口径不变（它是真实流量，已按令牌主人所在组、同一凭据每小时一次计）
    - 残余风险的量级（审查 10-14 建议 1，接受的前提）：同组 3 个持非试用生效订阅的账号串通，每人每 30 分钟报一次，每小时最多 4 次生效——报失败可把一个域名一直压在下限 0.1（−0.5/h 封顶，远大于向 1 回归的约 0.1/h），报成功（+0.4/h）可把它顶在上限 3；拉取信号的平衡点约为 1 + 0.43k（k 为每小时经该域名拉取的不同凭据数，试用凭据也算），约 5 个凭据就能顶到 3。影响只限这一组的域名、只改相对权重：分数夹在 [0.1, 3]，被压的域名仍按 0.1 倍权重出现，被顶的域名在两个等权域名的组里最多分到 3/4，不会独占也不会被删；真实用户的成功/失败上报与拉取会抵消一部分。要更强需要按付费额或账龄加权，属产品取舍，现在不做。分桶后（10-20 审查应改 1 按真实量级重写）：细分级的抵消力量远小于全国——同地区真实拉取每个凭据每小时只给那里的偏移 +0.05，小省小运营商每小时可能只有几个凭据，压不过 −0.5/h 的探测封顶，所以细分级门槛提到 5 个账号。残余风险：同组 5 个持非试用生效订阅的账号串通，用目标省、目标运营商的住宅 IP 持续报失败，几个小时能把某域名在那个省|运营商（及那个省）压到下限 0.1；这 5 个账号同时也满足全国一级的门槛，全国一级的影响与改前 3 个账号的情形相同（−0.5/h 封顶、被全国拉取抵消），不额外波及别的省与别的运营商。报成功同理可把某域名在当地顶到 3。拉取一侧（10-20 复审建议 1）：拉取不受探测门槛约束，而且对当地访客三级都加，单个凭据稳态下每级约 +0.46（0.05 / (1 − 0.5^(1/6))），省|运营商访客累计比全国高约 0.92；在一个安静的省|运营商里约 2 个凭据就能把某域名在当地一直顶在 3（全国一级约 5 个）。这和「拉取是真实流量、不设门槛」的既定口径一致，属于接受的风险：只能加分、不能压分，影响只在那个省、那个运营商，且要真的经该域名拉到订阅
  - 地址口径与 nginx 一致（`NormalizeBaseURL`）：只收 https + DNS 域名（至少两段、末段字母开头、≤253），不收 IP、localhost 与端口（`:443` 自动去掉）；库里 `subscription_domains.base_url` 的 CHECK 与它的输出同形（`https://` + 同一条域名正则、≤255，不带端口），改一边要同步另一边与 `tests/invariants.sql` 的 XB-SUBDOMAIN 段
  - 读整份配置（拉取快照、后台查看）时三条 SELECT 在同一个只读可重复读事务里：事务边界在 service（`service/domain_set.go` 的 `domainConfigRows`，`tx.Do` 里第一句 `repo.SetSnapshotReadOnly`），repo 的 `DomainConfig` 只读、不自己开事务；已在事务里（后台保存）直接用当前事务
  - 后台 `GET/PUT /subscription-domains`：整份替换，PUT 要近期重认证、写审计 `subscription.domains_changed`（域名不是秘密，前后整份记），先咨询锁 `LockDomainConfig` 再读旧值、没变化不写不审计（`service/domains.go`、`handler/domains.go`）；校验文案与假后端 `frontend/dev/mock/admin/subscription-domains.ts` 逐字一致
  - nginx 订阅域名上只放行拉取路径与 `= /v1/sub-probe`，其余 404（`deploy/render-nginx.sh`）；探测页、票据、上报只走门户主域名
- 后台订阅模板接口（列表、详情、保存、恢复缺省、预览）与流量重置记录接口（`/traffic-resets`、`/traffic-resets/stats`、`/users/:id/traffic-resets`）10-21 删掉（前端不调，用户同意按对齐核对清理）。没有写入口之后，拉取侧读 `subscription_templates` 覆盖内置模板的路径与表一起删掉（迁移 00068），订阅一律用内置模板。重置日志 `traffic_reset_logs` 照写，`ResetsUsed` 照读；它只剩 `traffic_reset_logs_sub_idx` 一个索引（`PaidResetCounts` 用，00068 删了按用户、按原因、按时间的三个），以后加按别的列读的 SQL 要连索引一起加

## 链接、换链、备注
- 门户链接列表：`MyLinks` 列续费窗口没关的订阅（过期可救回仍列，`Expired` 只读）（`service/links.go`）
- 门户换链：仅 `StateLive`；过期回 `ErrRotateWhileExpired`（`service/rotate.go`）
- `rotateLocked`：吊销凭据、签新凭据、`RotateProxyUUID`、事件 `link_rotated`、审计、`notifyRoster`（`service/rotate.go`）
- 门户限频：`handler/delivery.go` 的 `rotateRules`（间隔 10 分钟、每份 24h 5 次、账号 24h 20 次）；后台 `AdminRotate` 不限频、原因选填（≤200 字，11-10 起；后台改订阅的原因一律选填，`cleanText` 的 `minReasonRunes = 0`，没填审计里没有 reason）
- 后台换链接通知属主（用户 10-21 定）：`AdminRotate` 在同一事务里调 `LinkNotifier.LinkRotatedByAdmin`（`service/link_notify.go`，app 适配到 notify 的 `NotifyLinkRotated`，模板 `subscription.link_rotated`），返回错误时换链接一起回滚；门户 `MyRotate` 不通知。加时长、加流量、重置流量不通知。`LinkNotifier` 在 `MissingPorts` 里
- 备注名：`NormalizeLabel`（`service/label.go`），配置名 `render.ProfileName`（`render/profile.go`，「站点名 · 备注名」，没起名只有站点名，不带套餐名，2026-11-09）；路由 `sub_rename` 每分钟 10 次（`handler/handler.go`）
- 复制订阅链接的审计（2026-11-04，替代 ez-theme 的 `plugin/audit/sub-copy`）：门户复制按钮成功后调 `POST v1/me/subscriptions/:id/link-copied`（`handler/public.go` 的 `linkCopied`，204，按账号每分钟 20 次 `sub_link_copied`），`Service.NoteLinkCopied` 只认本人的份（别人的、不存在的都回 404）并写审计 `subscription.link_copied`（`ActionLinkCopied`，不带链接与令牌，来源 IP 与 UA 由审计层统一附带）。前端 `common/subscriptions.ts` 的 `useReportLinkCopied`，复制的四处（我的套餐、LinkBox、导入页两处）成功后上报，失败不打扰用户；主题（skin）不做这件事。守卫：`service/link_copied_pg_test.go`（本人上报记一条且不含令牌、别人的份与不存在的回 404 不写审计、未登录 401）。

## 到期与续费窗口
- `RenewalWindow` = 30 天（`service/types.go`）；`ExpireDue`：到期改 `expired`（不动凭据）→ 满窗写 `renewal_closed_at` 并吊销凭据（`service/expire.go`）
- 两类套餐（catalog `Plan.Kind`）加订阅套餐的流量重置方式（`Plan.TrafficReset`，00070）：流量「主行」落在哪一行一律按套餐判断（`trafficPeriod(plan)`：一次性 → total，订阅 + `month` → month，其余订阅 → cycle），开通、换套餐、叠加、续费重建配额前先 `withPlanTraffic` 把版本里跟着套餐走的那条流量定义（cycle、total，以及按月重置套餐的 month）的 period 改对，不信版本里存的 period；非按月重置的套餐上 day / month 是独立滚动窗口，原样保留（都改成 cycle 会折成多条同周期定义、建配额撞唯一键）。按月重置的订阅套餐没有 cycle 流量行：主行是从开通日起算的 month 行，订阅本身仍按价格档（季、年）计费到期（`service/internal.go`）
- 期末 `PeriodEndFor`：订阅按周期；一次性有天数 = 起点 + N 天，永久 = 远期哨兵（`IsPermanent` 判断，50 年以上）（`service/period.go`）
- 续费 `Renew`：只许订阅套餐（一次性回 `ErrRenewOneTime`）；提前续接 `RenewalBase`，版本与配额不动，新周期开始时由配额滚动切到套餐当前版本；过期恢复当场切到当前版本并 `rebuildQuotas`（清已用与送的量）（`service/renew.go`、`service/plan_change.go`）
- 叠加 `Stack`：只许一次性套餐、同一个套餐（版本须属于它）；total 行上限加上新版本的流量（饱和加，新版本不限就置不限），已用与送的量不动、不写重置日志；期末 `StackEnd`（原来永久就不变、新价永久则永久、否则 max(原到期, now) + N 天）；版本切到下单时的当前版本；已过期没停用的恢复成 active；事件 `renewed`（payload `mode: stack`）（`service/stack.go`）
- 换套餐 `ChangePlan` 可以跨类型，周期从现在起按新价重开，`rebuildQuotas` 按新版本重建（`service/plan_change.go`）
- 延期 `Extend`：救回折算 cycle 上限、走过到期日重对齐 day/month（`service/extend.go`）；按月重置套餐的主行是 month 行，所以救回不按天数折算流量（每月一份与天数无关），只在订阅走过到期日时随 month 行重新起算、清已用并记重置日志
- 开通 `Provision`：按套餐类型与流量重置方式建 cycle、month 或 total 流量行（`service/provision.go`）；注册试用 `GrantSignupTrial` 与它共用 `provisionAt`（指定起止），不建订单、不计佣，每人终身一次（`subscription_trials` 主键，只追加），套餐不可用时记日志跳过（`service/trial.go`）
- 试用标记（P13，用户 10-21 定）：门户 `MySubscriptions` 按本人一次 `repo.TrialSubscriptionIDs`（按 `subscription_trials.user_id` 主键）填 `IsTrial`，DTO `is_trial`；不放进 `summarize`，免得 order、giftcard 的 `ByUser` 每次多一条 SQL（`service/portal.go`、`repo/trials.go`）。后台用户详情、用户列表经 `AdminSubs`（`service/admin_reads.go`）整页一次 `TrialSubscriptionIDs` 批量填 identity `AdminSub.IsTrial`（DTO `is_trial`，列表与详情同一入口）
- 注销账号 `CloseUserSubscriptions`：identity 在注销事务里调，生效中的改 expired（到期截到现在）、关续费窗口、吊销全部凭据，提交后通知名单（`service/close.go`）
- 后台直接改：`AdminSetPeriodEnd` 只改生效中的到期时刻（晚于现在、10 年内，不折算流量），`AdminSetQuotaLimit` 按「指标 + 周期」改一行当期上限（0–10 TiB 或不限，下个周期滚动按套餐当前版本重设）；原因选填（≤500 字），各写一条订阅事件（`period_end_set` / `quota_limit_set`，状态不变）与审计，并推实时变更（`service/admin_edit.go`）
- 后台终止订阅 `AdminTerminate`（2026-11-08，`service/terminate.go`，`POST /v1/subscriptions/:id/terminate`，原因选填 ≤200 字（11-10 起），审计 `subscription.terminated_by_admin`）：生效中的改 expired（到期截到现在）、关续费窗口、吊销该份全部凭据（原因 `admin_terminated`）、提交后通知名单；记录与账本都留，不退款，不动用户账号；已终止（expired 且窗口已关）回 409 `ErrAlreadyTerminated`。没有物理删除订阅：订阅被订单、礼品卡、流量账引用（用户 2026-11-08 选「终止并留存」）。
- 后台换套餐 `AdminChangePlan`（2026-11-11，`service/admin_plan.go`，`POST /v1/subscriptions/:id/change-plan`，body `{plan_id}`，只要登录、无幂等、无原因（用户定：不弹认证、不填原因，系统写原因「管理员调整：套餐 A→B」）；审计 `subscription.plan_changed_by_admin` 记前后套餐 id 与名字、版本、价格档、设备覆盖，事件 `plan_changed`（payload `source: admin`））：只换 `plan_id` 与 `plan_version_id`（目标套餐的当前版本），**到期、周期、状态、配额行（上限、已用、送的量）都不动**，不建订单、不动余额，用户端不显示任何「调整过」的字样。目标须已发布（`CurrentVersionID` 非空）、与现在的套餐同类型且同流量重置方式（配额行的周期形状要对得上，否则 422 `plan_id`）；同一个套餐 409、已停用（`StateEnded`）409。价格档 `price_id` 换成目标套餐里同周期（`interval` + `interval_count`）的在售档，没有就置空（续费时用户自己选档）。设备数原来跟随套餐（`device_limit` 为空）且新旧版本的 `max_devices` 不同时，把旧值写成覆盖（旧套餐不限写 0），生效台数不变。线路（套餐绑池）立即按新套餐，`notifyRoster`；限速与下个周期的流量上限按新套餐（第 2 步的长期覆盖做完后由覆盖接管）。旧套餐上的待付续费 / 升级单走现有结算检查。守卫 `service/admin_plan_pg_test.go`、`handler/handler_test.go` 的 `TestAdminChangePlan`。
- 后台改订阅（改到期、改上限、加时长、加流量、重置流量、改设备数、换套餐、换链接、终止）一律经 `lockForAdmin` / `rejectDeletedOwner`：先不加锁读出属主，经 identity 的 `IsDeleted`（给用户行加共享锁）拒已注销账号 409，再锁订阅行（`service/internal.go`）。给 order/giftcard 的写方法（Provision、Renew、Extend 等）不在这里判断：注销时待付订单已在同一事务里取消，order、giftcard 在各自事务开头判断。

## 送流量
- `GrantBonus`（`service/bonus.go`）：礼品卡、后台「加流量」（`AdminGrantTraffic`，同一事务、审计 `traffic_granted`）、盲盒奖品共用，加到流量配额行的 `bonus_value`（饱和加）：订阅套餐加在本周期 cycle 行（按月重置的套餐是本月 month 行；滚动时清零，当期有效），一次性加在 total 行（一直有效）；主行的周期末已过但还没滚时回 `ErrBonusPeriodSwitching`（加上去会被紧接着的滚动清掉）；只许 `StateLive`（否则 `ErrNotActive`），没有限额流量行回 `ErrUnlimited`；不写事件与审计（调用方写），提交后通知名单
- `remaining`（生成列）= `limit_value + bonus_value − consumed`：扣量、名单、拉取总量、流量提醒都按它；换套餐与过期恢复重建配额时清零

## 流量重置
- 付费重置次数 `ResetsUsed`（`service/resets_used.go`）：数 `traffic_reset_logs` 里 reason = order 的不同订单号，订阅套餐从本周期 cycle 行起点（按月重置的套餐从本月 month 行起点，所以次数上限是每月；`resetSince(plan, sub, qs)`）、一次性从 total 行起点起数；order 建重置单时与 `Plan.ResetLimit` 比，摘要里也带 `ResetsUsed`、`ResetLimit`、`ResetPrice`
- 后台手动、礼品卡、用户购买（xb-order #32）共用 `ResetTraffic`（`service/reset.go`）：只清生效中订阅全部流量配额行的已用量，每行一条 `traffic_reset_logs`，提交后通知名单；原因 `manual`（ActorID 必填）、`gift_card`、`order`（`ResetOrder`，UserID 必填校验归属，备注写订单号，由 order 履约流量重置单时调）。`TrafficReset.At` 非零时按它判生效（order 结算传结算时刻），零值用自己的时钟

## 配额滚动
- `RollQuotas`：第一遍后 `QuotaRollsRemain`，有则隔 `rollQuotaRetryDelay` 再滚一遍（`service/quota_roll.go`）
- 滚动清零 `consumed` 与 `bonus_value`；订阅套餐的 cycle 行滚进新周期时把订阅的 `plan_version_id` 切到套餐当前版本（`SwitchPlanVersions`，只改仍是旧版本的行），上限按新版本写；版本里没有这一行的定义就不动上限（一次性套餐遗留的 cycle 行照滚、不切版本）
- 按月重置的订阅套餐（`plans.traffic_reset = month`）的流量 month 行与 cycle 行同样跟版本走：滚进新月时上限按套餐当前版本的 month 定义写、并带动订阅切版本，日志原因记 `cycle_roll`。判断在 `rollTargets` 返回的 `follow` map（按配额行 id：行是 cycle，或是流量 month 行且所属套餐是按月重置的订阅套餐）；别的套餐上的 day / month 行仍是独立窗口，不刷新上限、不带动切版本（`TestMonthRowOnCyclePlanDoesNotFollowVersionPG`）。守卫：`service/month_reset_pg_test.go`
- 周期起止只在 `period.go` 算，repo 只筛到期行
- 门户要看得出「下期会变」（P4，用户 10-21 定）：`summaryOf` 给每份算 `Usage`（锁定版本的流量定义、生效设备上限、限速，`usageOf`）与 `NextUsage`（`nextUsageOf`：只有订阅套餐、没停用、`plan.CurrentVersionID` 非空且不是锁定版本、三项里至少一项不同才有，口径同上面滚动切版本；一次性恒为 nil）；目标版本与锁定版本在 `summarize` 里同一次 `VersionsByIDs` 读，不加 SQL。门户 DTO `usage` / `next_usage`（`service/read.go`、`handler/dto.go`）

## 锁序
- 给 order/giftcard 的写方法在 `s.tx.Do` 内自己 `lockOwned`（FOR NO KEY UPDATE）；调用方先锁订单再调 subscription（`service/service.go` 包注释）
- 用户行与订阅行同在一个事务里时，一律先用户行、后订阅行：identity 先 `LockUser`（FOR NO KEY UPDATE）再调 `CloseUserSubscriptions`（注销）、`GrantSignupTrial`（注册）；subscription 自己从不显式锁 users 行（后台写入口经 `IsDeleted` 加的共享锁也排在锁订阅行之前），同一用户的多份订阅按 id 升序 `lockOwned`（`close.go`）。

## 数据巡检（2026-10-20）
- `service/integrity.go` / `repo/integrity.go`：`CheckExpireOverdue`（到期早于 now − `IntegrityGrace`（10 分钟）仍 active，走 `subscriptions_active_end_idx`）与 `CheckCloseOverdue`（expired、`renewal_closed_at` 为空、到期早于 now − `RenewalWindow` − 宽限，走 `subscriptions_expired_open_idx`），由 report:integrity 每 30 分钟调（规则见 `module-report-audit.md`「数据巡检」）。改到期扫描 `subscription:expire` 的节奏或单轮上限时，同步宽限与运维手册第 16 章。

## 私有 DoH（`<订阅链接>/dns-query`，2026-11-03）
- 路由 `GET|POST /:prefix/:token/dns-query`（`handler/handler.go` 的 `RegisterRoot`，处理在 `handler/subscribe.go` 的 `doh`，RFC 8484 的 `?dns=` 与 POST 报文）：令牌就是订阅令牌，不另发密钥，换链接即吊销；认证与拉取共用 `Service.authenticate`（前缀、令牌、凭据、订阅状态、主人账号，失败都 `ErrPullDenied` 并按来源采样记日志），线路共用 `deliverableNodes`。**订阅已过期也不答**（`verdict != pullLive` 回 `ErrPullDenied`）。
- 失败一律回 `httpx.NoRoute`（与别的三段路径落到引擎 NoRoute 的响应同形），**不回订阅的伪装页**：否则探测者能分出这条路径存在。限流 429、分发没装配 503、DNS 报文不合法 400 例外。请求已被客户端取消（ctx 已取消且错误链含 `context.Canceled`）时，这条路径与订阅拉取的失败日志降为 Debug，响应不变；其余失败仍记 ERROR（`handler/subscribe.go`）。
- 只回答这份订阅自己线路对应的伪装域名（`ResolveDoH` 用 `deliverableNodes` 的 `Host` 经伪装域名表反查）：别的套餐的入口地址不会泄露，查别的名字回 NXDOMAIN；只有 A 记录（AAAA 与其它类型回空答案 NOERROR），TTL 600 秒（`dohTTL`，也是改入口 IP 后的生效时间；大于内置模板自动选择的 300 秒测速间隔，测速时解析结果总是热的）；每份凭据每小时默认 1800 次（`sub_doh`，配置 `subscription.doh_limit_per_hour` 可调，1–1000000；多人共用一份凭据时要调大，2026-11-04 七七云共用令牌一小时 1.3 万次被限流），IP 与网段另有 `sub_doh_ip`、`sub_doh_net`。DNS 报文处理是纯函数 `answerCover`（`service/doh_dns.go`，用 `golang.org/x/net/dns/dnsmessage`）。
- 伪装域名表进程内快照 30 秒（`coverCache`，刷新失败沿用旧快照，从没成功过才报错）；拉取时 `dohURLFor` 拼 DoH 地址：配了 `subscription.doh_base_url`（配置文件或 `PANDORA_SUBSCRIPTION_DOH_BASE_URL`，只收 `https://主机[:端口]`）就用它加 `/<前缀>/<令牌>/dns-query`，订阅文件里不出现面板与订阅域名；没配沿用订阅链接的域名（这时订阅域名的 nginx 要放行这条路径，`deploy/render-nginx.sh`）。专用 DoH 域名放在别的机器上时，那台机器的 nginx 只转发这一条路径回面板，并把客户端真实 IP 经 X-Forwarded-For 带回，面板这边的 nginx 对那台机器的地址 `set_real_ip_from`，限流才按真实客户端算。
- 测试：`service/covers_pg_test.go`（拉取写伪装域名与 DoH 地址、DoH 回答、认证失败、不泄露别的地址）、`service/doh_dns_test.go`、`handler/doh_test.go`（含「失败与路径不存在同形」）。端到端用 mihomo 真连测过（dns 段原样、DoH 路径与令牌、解析到桩地址）。
- 备用解析（2026-11-09，用户要求沿用七七云旧模板里的四路：当前域名、国内备案域名、德国明文 udp/tcp）：配置 `subscription.doh_backup_base_urls`（备用私有 DoH 的 https 前缀，转发到同一个面板，订阅令牌通用，每份订阅拼成 `<前缀>/<订阅前缀>/<令牌>/dns-query`，`dohBackupURLsFor`）与 `subscription.dns_backup_servers`（`udp://主机:端口`、`tcp://主机:端口`，不认令牌、只答伪装域名的 DNS，`dnsBackupsFor`），都空就和以前逐字节一致。Clash Meta 的伪装域名解析列表是 主 DoH → 备用 DoH → 明文 DNS（mihomo 并发问、先答先用），Stash 的 `proxy-server-nameserver` 只带主 DoH 与备用 DoH（文档只写了 DoH），sing-box 与 Loon 仍只用主 DoH。明文备用没有认证，谁拿到订阅都能问到伪装域名对应的入口 IP，这是旧模板就有的取舍；它的答案要和伪装域名表手动对齐。校验在 `config/validate.go`（`validDNSBackup`）。守卫：`render/clash_cover_test.go` 的 `TestCoverBackupNameservers`、`service/doh_backup_test.go`、`config/dns_backup_test.go`。

## 订阅导入页（浏览器打开订阅链接，2026-11-03）
- `GET /:prefix/:token` 在没带 `target`/`flag`/`type` 且是浏览器导航（`Sec-Fetch-Dest: document` + `navigate`，或 `Accept` 含 text/html 且 UA 以 Mozilla/ 开头）、UA 认不出是订阅客户端（`render.UAFamily == "other"`）时，回导入页而不是配置文件（`handler/subscribe.go` 的 `importPage`、判断 `handler/import_page.go` 的 `wantsImportPage`）。订阅客户端、curl、带 `?target=` 的请求照旧拿配置文件。先过 guard 与限流，所以防御中心照样管得到它。
- 认证走同一套 `authenticate`，失败一律伪装 404；**不渲染节点、不占凭据拉取限流额度、不写拉取日志**（混进去会让在线设备、来源数、溯源失真）。过期可救回的也给页面，显示「已到期」与续费入口。内容：站点名、套餐、已用/总量、到期日（站点时区）、按设备（自动判，可切）列 App 的一键导入深链（写法与门户 `clients.ts` 一致，改一边同步另一边）、复制链接。订阅链接用 `subscribeURLFor`（与门户复制到的同域名口径）。
- 页面单文件：样式与脚本内联，页内 `<meta>` CSP 按每请求随机 nonce 放行（`default-src 'none'`，`connect-src 'self'` 给上报用，**禁内联 style 属性**，进度条宽度由脚本经 CSSOM 设）；节点内容与名字经 `html/template` 转义，脚本用 `textContent` 建节点。`Cache-Control: no-store`、`Referrer-Policy: no-referrer`。
- 统计（`service/import_stats.go`）：Redis 按天哈希 `sub:import:<站点时区日期>`，字段 `view:<设备>`、`copy`、`open:<app>`，TTL 40 天；`UseImportStats(redis)` 可选端口（不进 MissingPorts，不接就不统计）。打开次数在服务端记；点击由页面 `sendBeacon` 报 `POST /:prefix/:token/e`（正文 `copy` 或 `open:<app>`，只核前缀与令牌长度，不查库，事件名白名单，按 IP 每分钟 30 次，任何情况回 204）。后台读 `GET /v1/subscription-import-stats?days=1..30`（`handler/import_stats.go`）。**订阅域名的 nginx 要放行这条 POST**（`render-nginx.sh` 的 `/e$` location，只放 POST、正文 128 字节）。

## 订阅水印（2026-11-03）
- `render/watermark.go`：Clash 系、Stash、Surge、Surfboard 在第一行之后加一行 `# pdwm-…` 注释（Surge 托管头必须留第一行），sing-box 在 outbounds 里加一个没人引用的 direct、标记当 tag；URI 列表、Loon、Quantumult X、SIP008 不加（要加只能塞假节点，用户看得到）。标记按凭据 id 固定，换链接后变。
- `service/watermark.go`：`UseWatermark`（可选端口，不进 MissingPorts）、`applyWatermark` 在 `Pull` 渲染之后、记日志之前；`MarkOwners(ctx, text)` 提取文本里的标记并查回凭据（含已吊销的，`Revoked`）。

## 旧版订阅地址兼容（V-77，2026-11-04，迁入 Xboard 用户用）
- `GET /api/v1/client/subscribe?token=<令牌>`（`handler/legacy.go`，挂在订阅根路由上）：Xboard 的旧订阅链接。迁入的凭据保留原令牌，入口只补上配置的路径前缀（`Service.PathPrefix`）与 `token` 路由参数，之后与 `/:prefix/:token` 完全同一条链（防御中心、限流、拉取、伪装 404）；没有 token 或超过 128 字符回伪装 404。`flag`、`target`、`type` 查询参数照旧当客户端类型。`domainrole.Classify` 把这条路径归为订阅类（订阅域名与官网域名分开时只在订阅域名上有）。用户原来的订阅网关把请求转发到面板的回环地址即可；`render-nginx.sh` 生成的订阅域名块还没放行这条路径（线上面板走共享 nginx 与回环转发，不经它），要用时同批补。迁移结束后连同兼容代码一起删除。
- 迁入订阅（`service/import.go` 的 `ImportSubscription`，`pandora import-xboard` 用）：沿用旧令牌（`Provision.importToken`，不对外）、不保留旧代理 uuid；价格快照 0 元；订阅套餐必须带到期时间（没有回 `ErrNeedExpiry`，工具列出让人处理），一次性套餐没有到期 = 永久；流量上限与已用按旧系统写，按月重置的套餐把本月窗口对齐旧系统的下次重置；已过期当场转 `expired`。迁入账号是 identity 的 `ImportUser`（邮箱视为已验证，只带 bcrypt 旧口令）。命令在 `app/import_xboard.go`：整批一个事务，默认演练后回滚，`--apply` 才提交，按邮箱判重。迁移结束后连同旧订阅地址兼容一起删。

## 旧链接仍被拉取的归因（V-80，2026-11-05，迁移 00100）
- 拉取日志 `result` 新增 `revoked`：凭据已吊销、过了宽限期的旧链接仍被拉取。`authenticate` 里 `found` 且凭据状态是 `revoked` 的拒绝，调 `recordRevoked`（带凭据与订阅落一行 `revoked`），其余拒绝（前缀不对、令牌不存在、订阅已停用等）仍是匿名 `not_found`。对外响应不变（伪装 404）；`subscription_fetch_log_cred_shape` 不用改（revoked 不是 not_found，必须带凭据与订阅）。
- 采样：每个（凭据，来源）每小时 1 行、全局每小时 ≤500 行（`revoked` 采样器，`revokedSampleWindow` / `revokedSamplesPerWindow`），旧链接被扫描器刷不满日志；窗口内丢的条数只记 Warn。
- 读口不用改：按 `result = 'ok'` 的统计不含它，`result <> 'ok'` 的失败统计与按凭据的明细会带上它（后台访问明细把 `revoked` 显示为「旧链接仍被拉取」）；只看用户画像/拉取记录就能认出「这个人重置过链接，旧链接还在被谁拉」。不给用户本人看。
- 回滚：Down 以 NOT VALID 加回旧 CHECK（已写入的 revoked 行改不掉），回滚代码前别回滚迁移。
- 订阅 `filter` 参数与 Xboard 同口径（2026-11-05）：关键字（`|`、`,`、`｜` 分隔，≤20 字，小写化）命中节点名子串，或等于节点的某个标签（整串相等，按小写比；`render.Node.Tags` 由 node 的 `DeliveryNodeRow.Tags` 带出，只用于过滤，不写进任何订阅格式；`render/request.go` 的 `nodeMatches`）。标签仍只在后台编辑，订阅与门户不显示（用户 10-14 定的口径没变）。守卫：`render/request_test.go` 的 `TestFilterNodesMatchesNameOrTag`。
- 管理员自己的订阅链接（2026-11-05，用户：「管理员直接在后台显示订阅链接」）：`RegisterAdmin` 多挂一条 `GET /v1/me/subscription-links`（与门户同一个 handler，按登录主体取本人名下的订阅，不写查看审计）；后台账号菜单「我的订阅」（`admin/MySubscriptionDialog.tsx`，不缓存）显示并复制；账号名下没有订阅时提示去「用户」里开通一份。管理员订阅拿全部在线节点（含只给管理员用的权限组 boos）。
- 后台复制别人的订阅链接 `POST /v1/subscriptions/:id/reveal`（2026-11-08，用户定）：不要求重新认证（后台已无此机制），原因选填（≤200 字，没填审计记「后台复制订阅链接」），审计 `link_revealed_by_admin` 照写（链接本身不进审计）；换链接 `rotate` 的原因 11-10 起也选填（≤200 字）。
