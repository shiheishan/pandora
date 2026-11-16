---
paths:
  - "panel/internal/module/subscription/service/domain*"
  - "panel/internal/module/subscription/service/link_base*"
  - "panel/internal/module/subscription/handler/domains*"
  - "panel/internal/module/subscription/handler/probe_frame*"
  - "panel/internal/module/subscription/repo/domains*"
  - "panel/internal/module/subscription/model/domains*"
---

# 订阅模块：订阅域名分组、打分与探测

- 订阅域名分组（三张表 `subscription_domain_groups`、`subscription_domains`、`subscription_domain_group_user_groups`，属本模块；取代 settings 的 `subscription.link_base_urls`）：
  - 选组：用户组分到的组 → 缺省组 → 都没有用当前主域名（`Delivery.siteBase` 读 settings 的 `SiteURL`；`service/domain_set.go` 的 `groupFor`、`domainGroupFor`）；只有缺省组时不查用户组
  - `MyLinks`、换链接组内按有效权重随机（`pickWeighted`，crypto/rand），有效权重 = 基础权重（1–100）× 分数；Surfboard 托管配置取组里基础权重最高的、同权重取前面的（`stableBaseURL`、`subscribeURLFor`）；过期提示的续费页与 Surfboard 的兜底同样用当前主域名（`siteBase`）
  - 分数在 Redis，每个域名一个 hash `subdom:score:<base_url>`（`service/domain_scores.go`），按访客地区分三级 field：全国 `*`、省 `<省>`、省+运营商 `<省>|<运营商>`；value `"<值四位小数>|<unix 毫秒>"`，每次写重设 key 的 TTL 7 天（不用 HEXPIRE）。**全国存绝对分**：6 小时半衰期向 1 衰减、夹在 [0.1, 3]（下限大于 0：任何域名都不会被压成 0；上限防独占）。**省存相对全国的偏移、省|运营商存相对省的偏移**：同样 6 小时半衰期、向 0 衰减。**写偏移时按上一级当前的读分夹**：在同一段 Lua、同一个 hash 里先把上一级衰减到 now 算出读分 p（上一级过期按 0 的口径不变），旧偏移先夹到 [0.1 − p, 3 − p] 去掉余量，再加这次的加减量、再夹一次；同一次写里先写上一级、下一级按更新后的上一级夹（`Apply` 的 field 按字典序，`*` 在前、省是省|运营商的前缀；探测脚本按从粗到细的顺序写）。Redis 不可用按基础权重，不让生成链接失败。旧的单 hash `subdom:score` 不迁移不兼容读，靠 TTL 消失
  - 分桶：地区来自 ip2region（`internal/pkg/geoip`，经可选端口 `UseGeo` 注入，不进 MissingPorts；没放数据文件时只用全国一级）。只认 `Country == "中国"`、省非空（≤32 字符、不含 `|` `*`）、不是机房/本机/内网的 IP；运营商规整成电信、联通、移动（铁通并入）、教育网、广电、其他 6 类（`service/domain_region.go`）。一次信号的加减量加在它写到的每一级上（地区不可用只写 `*`）：全国加在绝对分上，省、省|运营商加在偏移上。读：`Read` 收访客地区，对组内每个域名一次 pipeline HMGET 三个 field，读分逐级夹：读_省 = clamp(全国分 + 省偏移, 0.1, 3)，读_省|运营商 = clamp(读_省 + 省|运营商偏移, 0.1, 3)（`combineLevels`，与 Lua 的 `level_read` 同口径），再交 `pickWeighted`；全国分没有记录当 1、**不受新鲜度约束**；细分级 24 小时没写（`domainScoreFresh`）或解析不了，偏移当 0——读和写都这样（`apply_delta` 遇到过期偏移按 0 起步，过期的负偏移不会被一次新信号「复活」）。钉住的性质（单测 `domain_scores_test.go`、`domain_scores_scenario_test.go`）：任何一次成功信号都不会让该域名在任何地区读到的分数降低；单个凭据一小时内能让某地区读到的分数比上一级多出的不超过一次拉取信号 0.05。探测的 net 计数记的是请求的变动量，被夹掉的部分不计入分数，封顶只会更紧。生成链接（`linkBase`）按请求 IP 查一次归属地；Telegram /sub 的 IP 是 Telegram 服务器，自然只用全国分。后台 `AdminDomainConfig` 只读 `*`。为什么存偏移、为什么按上一级夹、被封后的降速见历史文档；要降得更快只能放宽失败方向的封顶或门槛，须用户确认
  - 已知限制：地区按 nginx 写的 X-Real-IP 判，部署只给 Cloudflare 一种真实 IP 还原（`update-cloudflare-realip.sh`）；订阅域名放在别的 CDN 或国内中转后面时细分级分桶失真（全国一级照常），代码不处理
  - 拉取信号：经**令牌主人所在组**的已登记域名（`hostBaseURL` + `groupHas`，Host 可伪造，别组的不算）到达的成功拉取 +0.05，按拉取者 IP 的地区记三级；同一凭据对同一域名每小时只记一次（进程内去重表，上限 5 万条），归属地在去重通过之后、锁外才查（不在每次拉取上查）；攒批按（域名, 省, 运营商）分桶，冲刷时同一域名各地区的信号在全国一级相加、同省各运营商的在省一级相加（`expandBuckets`）；进程内攒 10 秒一批写，不给拉取加往返。冲刷在下一次拉取或下一次读分数时顺带触发，没有定时任务；丢一批只影响增速
  - 探测信号（用户 10-14 重申「成功加权、失败降权、保留随机性」，失败信号是产品要求，只靠拉取给不出失败）：门户「我的套餐」页登录后 `POST /v1/sub-probe/ticket`（按账号每小时 6 次）领票据，隐藏 iframe 打开 `GET /v1/sub-probe/frame?t=`，探测页对本组每个域名 `GET <域名>/v1/sub-probe`（204，5 秒超时），再凭票据 `POST /v1/sub-probe/report`（`service/domain_probe.go`、`handler/probe_frame.go`）。成功 +0.1、失败 −0.3
    - 入口页 CSP 不含任何订阅域名，只多一个 `frame-src 'self'`（`app/portal_csp.go`），入口页也不读库；探测页的 CSP 按请求生成，connect-src 只有 `'self'` 与本人所在组的域名，脚本固定、按 sha256 放行，`frame-ancestors 'self'` 并去掉全局的 `X-Frame-Options`。不许用 `connect-src https:` 之类放宽
    - 票据：HMAC（主密钥 HKDF 用途串 `crypto.InfoHMACSubProbe`），5 分钟，绑账号 id 与所在组指纹（组 id + 组内域名按顺序，`groupFingerprint`）；探测页与上报都复核签名、过期、账号仍有**不是注册试用发的**生效订阅（`repo.HasLiveNonTrialSubscription`：口径同 `StateLive`，再排除 `subscription_trials.subscription_id` 里的订阅；试用订阅续费后 id 不变，仍不算）、当前组指纹一致，任一不符统一 401「探测票据无效或已过期」。没有这样的订阅或组里没域名时票据接口回空串，门户不开 iframe。票据与探测页读配置走 30 秒快照
    - 试用订阅不能领票据（否则开几个号就凑够门槛，防操纵形同虚设）；拉取信号不受此限
    - 票据一次性键 `subdom:probe:ticket:<nonce>` 的 TTL 固定为票据有效期 + 1 分钟（`probeTicketKeyTTL`，覆盖验签容许的 60 秒时钟偏差），不按本进程时钟算剩余时间
    - `/v1/sub-probe`（GET/HEAD）只在请求 Origin 恰好等于门户源（`PortalOrigin(ctx)`：当前主域名规整成浏览器的源形状，小写、去掉 https 的 `:443` 与 http 的 `:80`，不是 http(s) 或解析不了为空）时回 ACAO，`Vary: Origin`；CORS 中间件挂在限流前，429 也带 ACAO。探测页把 429 与 5xx 当「不计」，被 CSP 拦下（`securitypolicyviolation` 按 origin 精确比）也不计
    - 探测页自检门户源：探测页数据块带 `portal_origin`；门户源为空时服务端不列任何域名，脚本发现 `location.origin` 与 `portal_origin` 不一致时不探也不报
    - 防操纵（`service/domain_probe_scores.go`，一次上报一段 Lua）：票据一次性（`subdom:probe:ticket:<nonce>`）；账号×域名每 30 分钟最多记一次，成败都算（`subdom:probe:seen:`）；成功与失败对称：同一小时桶里全国一级 ≥3 个、省与省|运营商两级 ≥5 个（`probeMinReportersRegional`）不同账号报同一域名成功才加分、报失败才扣分，凑够的那一个起生效（`subdom:probe:ok:` / `subdom:probe:fail:` 两个上报人集合，固定小时桶）；每个域名每小时每一级探测净变动封顶 ±0.5（`subdom:probe:net:`）；只收票据所绑组里的域名。地区取上报请求的 IP（`ReportProbeResults` 从 `reqmeta` 取），一次上报对三级同时生效：seen 仍按账号×域名，ok/fail/net 按级别分开计（键 `subdom:probe:ok:<base>|<field>|<小时桶>` 等，`probeLevelName`）；不因分桶放宽防操纵。拉取信号不受这些限制，口径不变（已按令牌主人所在组、同一凭据每小时一次计）
    - 残余风险（串通账号压分或顶分、单凭据在安静地区顶分）的量级已评估并接受，见历史文档；要更强需要按付费额或账龄加权，属产品取舍，现在不做
  - 地址口径与 nginx 一致（`NormalizeBaseURL`）：只收 https + DNS 域名（至少两段、末段字母开头、≤253），不收 IP、localhost 与端口（`:443` 自动去掉）；库里 `subscription_domains.base_url` 的 CHECK 与它的输出同形（`https://` + 同一条域名正则、≤255，不带端口），改一边要同步另一边与 `tests/invariants.sql` 的 XB-SUBDOMAIN 段
  - 读整份配置（拉取快照、后台查看）时三条 SELECT 在同一个只读可重复读事务里：事务边界在 service（`service/domain_set.go` 的 `domainConfigRows`，`tx.Do` 里第一句 `repo.SetSnapshotReadOnly`），repo 的 `DomainConfig` 只读、不自己开事务；已在事务里（后台保存）直接用当前事务
  - 后台 `GET/PUT /subscription-domains`：整份替换，PUT 要近期重认证、写审计 `subscription.domains_changed`（域名不是秘密，前后整份记），先咨询锁 `LockDomainConfig` 再读旧值、没变化不写不审计（`service/domains.go`、`handler/domains.go`）；校验文案与假后端 `frontend/dev/mock/admin/subscription-domains.ts` 逐字一致
  - nginx 订阅域名上只放行拉取路径与 `= /v1/sub-probe`，其余 404（`deploy/render-nginx.sh`）；探测页、票据、上报只走门户主域名

> 从 `module-subscription.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-subscription.md`。
