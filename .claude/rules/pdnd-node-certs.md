---
paths:
  - "pdnd/certs/**"
  - "pdnd/node/certs*"
  - "pdnd/acme_config.go"
---

# 节点自动申请入站证书

> 从 `pdnd-node-panel.md` 拆出的小节，文字未改。其余规则在 `pdnd-node-panel.md`；完整原文见 `docs/rules-history/`。

## 自动申请入站证书（pdnd/certs、node/certs.go、acme_config.go）

产品规则与用户文档见 `docs/node-certificates.md` 第 1 节；排障见 `panel/deploy/RUNBOOK.md` 11.5。

- `certs.Manager` 用 lego v5 向 Let's Encrypt 申请（缺省 HTTP-01，本机 80 端口；配置文档带 `cert_challenge=dns` 时走 DNS-01，见下；IP 标识符带 `shortlived` 档，续期带 ARI 的 replaces），单 goroutine `Run` 逐件办：
  申请 / 续期 > 7 天闲置回收 > 每 6 小时查 ARI。失败退避 15 分钟起翻倍到 4 小时（±10%），`rate_limited` 按 Retry-After，80 被占每 5 分钟。
  原因码表在 `certs/reason.go`，面板前端 `runtime.ts` 的 `certReasonText` 与 RUNBOOK 11.5 跟着它改。
- 落盘 `<cache_dir>/acme/`（目录 0700、文件 0600，原子写）：`account.json` 与 `certs/<规整后的标识符>/`（`meta.json` 与 `bundle.pem`；私钥在前、证书链在后合成一个文件一次 rename，续期中途被杀不留不配对的一对）。账户无邮箱、注册即同意订户协议。
  回收在锁内复核「仍闲置满 7 天」再删；注册账户期间被 `Purge`（gen 变了）就不挂回账户、删掉写回的 account.json。
  读盘的证书冷启动即可用；`Certificate` 只做原子读（写时复制的 map），内核握手路径上不加锁。
- 编排（`node/certs.go`）：每次 ServerConfig（与冷启动的缓存）先把全部 acme 标识符整体交给 `Want`，不论这次能不能装上；
  装之前 `certPrecheck`：证书没到返回 `*core.CertPendingError`、不碰内核，走坏版本台账（日志只打 Info「等证书申请下来再装入站」，首次申请必经、不算故障；申请失败由 Manager 打 Warn）；`Updates()` 一到，因这个标识符 cert_pending 的节点立刻重装。
  `Want` 的集合 = 本次下发的标识符 ∪ 正在服务的旧版本的标识符（换标识符时新证书没到前旧证书不被回收），装上新版本后再同步一次。冷启动缓存装不上也记进坏版本台账，证书一到即装、不等面板。
  在服务的证书过期报 DEGRADED `cert_expired`。Tombstone 时 `Purge` 删掉账户与全部证书。node 包只认 `CertManager` 接口，不 import `certs` 与 `kernel`。
- 装配（`main.go`）：内核 `SetCertSource` 与 `node.Options.Certs` 在冷启动之前就位；Manager 建不起来只记错，手填证书的节点照常服务。
  config.json 的 `acme` 段（`directory_url` 只收 https、`http_port`、`ca_file`）只给验收与测试，生产不写。Hello 声明 `cert_acme_v1`。
- DNS-01（`certs/dnsproviders.go`、`dnswant.go`）：`core.InboundCertWant` 从配置文档取 `cert_challenge` / `dns_provider` / `dns_env`，经 `CertManager.Want([]core.CertWant)` 交给 Manager；内置 16 家托管商（带云 SDK 的 Route 53、Azure DNS、Google Cloud DNS、华为云、Linode 2026-11-03 已删，二进制小约 14 MB，只有一种构建）（lego provider，注册表键与面板 `protocol.DNSProviders` 一致，节点端测试 `certs/dnsproviders_names_test.go` 读 `dnsProviders` 的声明写法，别改）。
  Hello 的 features 追加 `dns_providers_v1` 加每家 `dns:<正名>`（`panel.DNSProviderFeatures`）；面板 `session_dns.go` 解析后，下发了节点端二进制不含的托管商配置时记一条 WARN（配置照发，由节点端拒绝）。
  没有 `dns_providers_v1` 标记的旧版节点端清单未知，面板不据此判断不支持。`pandora-native --build-info` 打印 `{"version","dns_providers":[...]}`。
  凭据**只在内存**：申请期间由 `withDNSEnv` 串行设为进程环境变量（lego 的 provider 从环境读），结束后还原；不落盘、不进心跳、错误详情里值被抹成 `***`（`scrubSecrets`）。变量名不合规 → `dns_config_invalid`；托管商写记录失败或等待时限内不可见 → `dns_provider_failed`（`dnsIssueError`）。
  DNS 配置变了（`sameDNS`）立刻清退避重试；IP 标识符拒绝走 DNS-01；同一 Manager 里 HTTP-01 与 DNS-01 的件可并存。面板「不下发证书」的口径不变：下发的是**托管商凭据**，不是证书或私钥，私钥仍只在节点机。
- 测试：`certs/` 用进程内 pebble + 假 DNS（`testca_test.go`；DNS-01 用 `dns_test.go` 的假托管商把 TXT 写进假 DNS），不联网；`node/certs_test.go` 用 fake 管理器。
