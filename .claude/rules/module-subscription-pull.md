---
paths:
  - "panel/internal/module/subscription/service/pull*"
  - "panel/internal/module/subscription/service/fetch*"
  - "panel/internal/module/subscription/service/trace_*"
  - "panel/internal/module/subscription/service/plan_names*"
  - "panel/internal/module/subscription/handler/subscribe*"
  - "panel/internal/module/subscription/repo/fetch*"
  - "panel/internal/module/subscription/repo/trace_*"
---

# 订阅模块：订阅拉取（`GET /:prefix/:token`）

- 认证不缓存；前缀进程内 `atomic.Pointer` 缓存，不对就不查库（`service/pull.go`）
- 除「令牌有效、可救回」外一律 `ErrPullDenied` → handler 伪装 404；过期回 200 + `render.RenderExpired`（`service/pull.go`、`handler/subscribe.go`）
- 凭据可用：`active`，或已吊销但 `grace_until` 仍晚于 now；换链接 `rotateLocked` 吊销时 `grace` 传 nil、立即失效（`service/pull.go`、`service/rotate.go`）
- 令牌按 `token_hash` 查库后再 `hmac.Equal`；短于 16 字符不查库（`service/pull.go`）
- 凭据每小时拉取上限是 settings 的 `subscription.fetch_limit_per_hour`（缺省 60、1–10000），拉取经 `SubscriptionDelivery` 每次现读，改了立即生效；后台在订阅附加设置卡改（`GET/POST v1/settings/subscription` 的 `fetch_limit_per_hour`，部分更新）。
- 成功/过期提示才占凭据每小时限流；未认证失败按来源 IP HMAC 采样落库（`service/pull.go`、`service/fetchlog.go`）；私有 DoH（订阅令牌与站点级密钥两条通道）的认证失败行 `format` 写 `doh`（`FetchViaDoH`，迁移 00177），拉取与导入页的失败行 format 为空
- 给 identity 溯源总览的读（`service/trace_reads.go`，实现 identity 的 `TraceFetches` 端口）：`TraceFetchIPs`、`TraceFetchUsers` 各一条 SQL，都先在原表窄聚合，后面的 CTE 从窄聚合派生，不物化整窗原始行；只补查（Limit = 0）时共用 IP 那一步的 CTE `other` 必须 `MATERIALIZED`；按明文补查的 IP 规范写法后用 `InfoHMACSubAudit` 算哈希（与审计盐不同，两路只按明文合并）；排序列只从 repo 白名单取。`pandora_app` 语句超时 15 秒，拉取日志到约 150 万行量级前改按日汇总表，不加 ip_hash 索引（拉取是最热的写路径）
- 永久（订阅上的 `permanent` 列；期末仍落远期哨兵，`PermanentFor` 按价格定、不再按期末猜）对客户端不显示年份：`Subscription-Userinfo` 不写 `expire`（`expireUnix`），信息节点「套餐到期」走渲染层的零值「长期有效」（`shownEnd`），导入页写「长期有效」（`expireText`）；这三个函数都收 `PullRow.Permanent`。守卫：`pull_test.go` 的 `TestUserinfoOf`。
- `Profile-Update-Interval`：正常 12 小时，过期 1 小时；续费页 `renewalPageURL`（`service/pull.go`）
- 条件请求（11-11 写，11-28 上线）：`PullResult.ETag` 是配置正文的弱校验值（`etagOf` = `W/"sha256hex"`）。只有配置内容参与哈希：开着信息节点时关掉信息节点再渲染一遍取哈希（剩余流量、到期随时间变，参与哈希 304 永不命中）；节点、规则、伪装域名、私有 DoH、协议前缀、水印都在正文里，配置一变 ETag 就变。过期提示也带 ETag。内鬼组假线路按账号固定，ETag 同样稳定，与真订阅同形。`etagMatches` 按 RFC 9110：逗号分隔、`*` 恒匹配、两侧去 `W/` 再比（守卫 `service/pull_etag_test.go`、`TestPullETagStableAcrossTrafficChanges`）。
- 304 不绕过任何检查：认证、限流、拉取日志（发送字节记 0）、设备与域名打分照常；`Subscription-Userinfo` 等响应头按本次实时数据下发。`Cache-Control: private, no-cache, must-revalidate`。伪装 404 与蜜罐不写 ETag。
- 查询参数：`target`/`flag`/`type` 选格式（`subscribeTarget`）；`types` 按协议过滤、`filter` 按名字关键字过滤（`render.ParseTypes`/`ParseKeywords`，口径照 Xboard）（`handler/subscribe.go`）
- 订阅附加设置（信息节点、协议前缀）与订阅域名分组在拉取侧走进程内快照，30 秒过期只是兜底（`service/pull_extras.go`）：附加设置由 settings 在提交后经 `SubscriptionExtrasListener` 回调 `SubscriptionExtrasChanged`，本进程保存订阅域名后同样调 `invalidate()`（代号加一并清空，失效前开始的重读读完也不写回；读时与当前代号比对）。重读失败时有旧快照就沿用、打 Warn、5 秒后再试，没有旧快照才让拉取失败；若请求 context 已取消且错误链含 `context.Canceled`，则直接返回，不沿用旧快照、不延长重试窗口；请求到期（deadline）与其他依赖故障仍沿用旧快照。
- 信息节点的「距下次重置」用 `PullByTokenHash` 里同一行配额顺带取的 `traffic_period_end`（`PullRow.TrafficPeriodEnd`），不另查库；`Subscription-Userinfo` 的总量 = 这一行的上限 + 送的量（`bonus_value`，不限量的行按 0）
- 拉取信号、域名选组见 `module-subscription-domains.md`；配置名与套餐名缓存见 `module-subscription-links.md`；分销订阅的第一次使用激活见 `module-subscription-reseller.md`。

> 从 `module-subscription.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-subscription.md`。

## 内鬼组假订阅（2026-11-21，未发布）
- `deliverableNodes` 是真线路下发的唯一咽喉（拉取与私有 DoH 同走）：账号在内鬼组（`InsiderGroup.IsInsiderAccount`，security 实现，`UseInsiderGroup` 注入、`MissingPorts` 列 `InsiderGroup`）时，把真线路交给 `render.FakeNodes(种子=账号)` 克隆：名字、协议、端口、倍率、标签与非秘密写法照旧；Host 换同前两段假 IP 或换主域名的假域名（同后缀）；口令、公钥、短 ID、指纹等同长度同编码换假值；`private_key` 等只服务端的键丢弃；含真地址的字符串（SNI、Host 头）换成假地址；ECH 换掉。同账号同线路结果恒定（种子哈希）。
- `Pull` 另把 `row.ProxyUUID` 换成 `render.FakeProxyUUID`；配置名、userinfo、拉取日志、限流全走原路，用户页面不变。私有 DoH 因 Host 是假的命不中伪装域名表。
- 克隆只读入参（线路可能被缓存共享）。守卫：`render/fake_test.go`（同输入同输出、名称/端口/倍率不变、11 种格式里真地址与真密钥与真代理 UUID 一个字不出）、`service/insider_group_pg_test.go`（组内账号拿假线路、组外不变、换身份后旧链接仍有效）。新增格式或 Node 字段要同步看 `fakeSecretKeys` 是否漏了新的秘密键。
