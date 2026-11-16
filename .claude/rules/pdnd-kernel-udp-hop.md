---
paths:
  - "pdnd/kernel/hysteria2_hop*"
---

# Hysteria2 跳跃包装生命周期

- 聚合连接（`newHysteria2HopPacketConn`）拥有主端口与全部额外端口；启动被拒、启动失败或关闭时必须释放聚合连接，不能只关主 socket。任一额外端口 bind 失败整体失败，额外端口上限 64。
- 取包等待聚合 channel 时，`SetReadDeadline` 必须唤醒已有读取者；更新、清除截止同样通知所有读取者，底层读循环不设置读取截止，避免过期重试空转（共用 `hopReceive`）。守卫 `hysteria2_hop_lifecycle_test.go`。
- Linux 上全是 UDP socket 时用 `hysteria2HopBatchConn`（`hysteria2_hop_linux.go`，第二批 11-11）：实现 quic-go 认的 OOBCapablePacketConn 加 ReadBatch，每个 socket 一个 recvmmsg 读循环，保留每包 OOB 与 Flags；`SyscallConn` 只开放 `Control` 且对每个 socket 执行（quic-go 设的 ECN 接收、DF、packet-info、缓冲因此落到全部端口），`Read` / `Write` 报错；回包选路不变（客户端地址 → 最近交给 QUIC 的包的端口，未知走主端口），GSO 整条消息走同一 socket。混淆层经 `batchUDPConn` 接口包在它外面。其余平台用逐包的 `hysteria2HopPacketConn`。守卫 `hysteria2_hop_batch_linux_test.go`（各端口批量收、OOB、回包端口、三种场景下各端口 socket 选项与主端口一致）与 `TestHysteria2SalamanderBulkTCPAndUDP/hop`。远端性能闸门未跑，不得当成性能验收完成。

> 从 `pdnd-kernel-udp.md` 拆出，按路径单独加载，文字未改。
