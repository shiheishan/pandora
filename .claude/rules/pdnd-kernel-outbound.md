---
paths:
  - "pdnd/outbound/**"
---

# NativeCore 数据面：出站的域名解析（`outbound/resolver.go`）

- 直连出站与 hy2 / TUIC UDP 中继的域名目标都经 `outbound.SystemResolver()`（进程级一份 `CachedResolver`，包住 `net.DefaultResolver`），不要在别处直接调 `net.DefaultResolver.LookupNetIP`：缓存要全进程共享才有意义。`NewDirect` 的 resolver 传 nil 即是它；抽成 `Resolver` 接口只为测试换假的。
- 它做的是 mihomo / sing-box / xray 的 DNS 缓存同一件事：正向缓存 `dnsPositiveTTL`（1 分钟，标准库不交出记录 TTL，按固定时长）、负向缓存 `dnsNegativeTTL`（5 秒）、同键（network|host）并发合并成一次上游解析、上游解析自带总超时 `dnsLookupTimeout`（5 秒，不等 resolv.conf 的 5s×2）、上游失败时 `dnsStaleFor`（10 分钟）内沿用过期结果并在负向 TTL 内不再问上游（DNS 挂掉时常去的站点照连、新连接不必每条都等满超时）。条目上限 `dnsMaxEntries`（8192），满了先清过期、再随手淘汰 1/8。
- 等待者的 ctx 只管它自己等多久：上游解析用 `context.WithoutCancel` 另起超时，一个客户端中途离开不会让同名等待的其他连接跟着失败。返回的切片是副本。守卫 `outbound/resolver_test.go`。

> 从 `pdnd-kernel.md` 拆出，按路径单独加载，文字未改。
