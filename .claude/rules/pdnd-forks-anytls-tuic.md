---
paths:
  - "pdnd/internal/nativewire/anytls/**"
  - "pdnd/internal/nativewire/tuic/**"
---

# pdnd fork：anytls、tuic 在基点之上的改动（合上游时要保住）

- anytls 2026-11-14 Fless 复用补强（开发中）：client.go 的认证/目标头写入响应请求取消，不让未入池认证卡住；ServiceConfig 增可选 MaxIncomingStreams / StreamHeaderTimeout，Session.MaxIncomingStreams 在创建子流 goroutine 之前判限额，超限关闭会话。0 保留原 AnyTLS 行为，Fless 显式启用256流/10秒目标头；不改AnyTLS帧和cmdFIN，Fless目标确认及半关闭封在子流内。会话池清理改为可取消ticker，Close等待清理任务退出，避免关闭后仍睡30秒；不改变会话回收间隔或wire。守卫 client_cancel_test.go、session/limit_test.go、session/client_lifecycle_test.go。
- anytls 11-15 数据竞争修复（`session/stream.go`、`client.go`）：上游 `CreateStream` 在流登记进会话之后才写 `dieHook`，`Read`/`Write` 无锁读 `dieErr`，会话并发关闭（`closeLocally`）时两处都是数据竞争（Fless 多子流 race 测试撞出）。改为 `dieMu` 保护死亡状态与钩子、`dieErr` 原子读，`setDieHook` 遇到已结束的流立即执行钩子。行为不变：对端 cmdFIN 先到时本地 `Close` 仍返回 `net.ErrClosed`（与上游一致，调用方按正常收尾处理）。合上游时保住；守卫 kernel `TestFless*` 的 race 运行。
- anytls：8da0e00（超 64KB 拆帧、控制帧 deadline）；其中 `stream.go` 的 FIN 与 dieHook 顺序、`util/version.go` 版本串是从 v0.0.13 手工同步的，不是整体升到 v0.0.13。ad189f58（`service.go` 子流目标地址读不出时回 cmdSYNACK 中性失败再关流，上游直接 return、流滞留到会话结束；失败文字与 kernel 的 `errAnyTLSStreamRefused` 同一句）；新增 `service_test.go`。

- tuic：74d7256、c8b3871、b525f86、1acb247、5daa37c；新增 `idle.go`。1281aac（认证前不放大：`MaxIncomingStreams` / `MaxIncomingUniStreams` 由 1<<60 改为 1024；认证完成前单向流在 `loopUniStreams` 里逐条只读 2 字节头、认证流当场校验、Packet / Dissociate 流暂存到认证后再起 goroutine，双向流认证后才 Accept；单向流头按字节读、不再借 32KB 缓冲）；新增 `preauth_test.go`。同一提交顺带消掉上游的并发认证 panic（两条认证流各起 goroutine、都过「未认证」检查，第二次 `close(authDone)` 即 panic；回归用例 `kernel/quic_dualauth_test.go` 的 `TestTUICConcurrentDualAuthDoesNotPanic`）。91b6eec 加认证前暂存上限 `preAuthMaxParkedUniStreams`（64，超出即关连接；读完 FIN 的暂存流不再占流额度，不设上限会涨到认证超时）。 9b28a93（认证失败「unknown user」不再带 UUID：用户 UUID 就是口令；守卫 `authlog_test.go`）。合上游时 `service.go` 的 `loopUniStreams`、`handleUniStream`、`loopStreams` 冲突要保住这几点。

> 从 `pdnd-forks.md` 拆出，按路径单独加载，文字未改。
