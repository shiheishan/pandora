# pdnd 主机网络检测与调优（设计稿，2026-11-19，未开工）

用户 2026-11-19 提出：新机装 pdnd 时就检测本机网络，落地机也包括，MTU 一并考虑，最好做成 pdnd 自带功能。这份稿只定方向与边界，开工前再由用户确认顺序。

## 目标与不做什么

- 目标：每台装了 pdnd 的机器，面板上能看到它的网络基线（拥塞算法、缓冲区、MTU、重传率），并在管理员允许时按角色（入口 / 落地 / 通用）应用一组只含网络的调优；效果用前后实测证明，不凭"参数看起来更大"。
- 不做：默认改整机内存与调度参数（`vm.*`、THP、`kernel.sched_*`、句柄上限）；强改网卡 MTU；装机时不问就改；未经同机前后对比就全量推广；Windows / macOS / 客户端形态（`pdnd/hostnet` 是客户端 socket 绑定，与本稿无关）。

## 现状（已核对代码）

- 心跳已带 `HostMetrics`（`proto/pandora/node/v1/node.proto`，采集在 `pdnd/panel/heartbeat_metrics.go`，入账在 `node/service/metrics.go`，按服务器一份）。新增网络基线走同一条路，不另开通道。
- 安装脚本模板在 `fleet/service/pdnd_dist.go`，由面板渲染。
- 面板侧目前没有任何网络参数的采集或建议；线下临时手段是 ny-zhaji-any 在入口机装完 pdnd 后跑一次 `entry-tune.sh`（已开 bbr 则不动）。本功能落地后撤掉它。

## 分层

1. **检测（只读，pdnd，仅 Linux）**：新增包 `pdnd/hostprobe`（build tag linux，其他平台返回 partial）。读取：
   - `net.ipv4.tcp_congestion_control`、`net.core.default_qdisc`、`rmem_max/wmem_max`、`tcp_rmem/wmem`、`tcp_fastopen`、`tcp_mtu_probing`、`tcp_slow_start_after_idle`；
   - 默认路由网卡及其 MTU（`/sys/class/net/<if>/mtu`）；
   - `/proc/net/snmp` 的 `RetransSegs / OutSegs`，上报时用两次采样的差值算重传千分比，不用开机累计；
   - 内存总量（用来估缓冲上限）。
2. **上报**：`Heartbeat` 加一个可选字段 `HostNet`（只加字段，旧面板忽略、旧节点不带都兼容）。参数变化立刻带，否则每 10 分钟带一次，不是每 30 秒。
3. **存储**：node 模块属主，一张表 `server_net_profile`（每台服务器一行，当前值 + 更新时间；goose 迁移带 Down），不存历史，历史用既有指标曲线思路另议。重传率另进指标表（一列整数千分比）。
4. **建议（面板，规则在 service 里）**：按角色出结论列表，不放节点端，便于改规则不发节点。初版规则：
   - 拥塞算法不是 bbr 或队列不是 fq；
   - `rmem_max/wmem_max` 小于按内存与角色估的下限（入口机跨洲链路按 100Mbps × 250ms ≈ 3MB 起算，默认建议 16–64MB，小内存机封顶）；
   - 网卡 MTU 大于 1500 且 `tcp_mtu_probing=0`（推测的卡顿线索，见下）；
   - 重传千分比持续高于阈值（阈值开工后用实测定，不拍脑袋）。
5. **应用（默认关，管理员点才做）**：面板下发"应用网络调优"，pdnd 只写 `/etc/sysctl.d/99-pandora-net.conf`（网络类键，带角色与时间注释），`sysctl -p` 即时生效，不重启；应用前把旧值存 `/var/lib/pandora/net-backup.json`，提供"还原"。已经是目标值的键不动。安装脚本的 `PDND_TUNE=1` 开关等价于装完立即应用一次，默认不带。
6. **MTU 策略**：不改网卡 MTU。先开 `tcp_mtu_probing=1`（遇黑洞自动探测）；是否需要把默认路由的 MTU 钳到 1500，要先在有问题的入口机上实测路径 MTU，再决定做不做，不预先做。

## 面板展示

服务器详情加「网络」卡：基线表格 + 建议徽标 + "应用调优 / 还原"按钮（有权限的管理员）。列表页只显示一个状态点（正常 / 有建议 / 未上报）。不新开页面。

## 验收

- 单元：`hostprobe` 用夹具目录读 `/proc`、`/sys`，缺项返回 partial；规则函数用表驱动测试；迁移 Up/Down 往返。
- 一台入口机、一台落地机做前后对比：吞吐、首字节、重传千分比，达标才放量；对比用同一脚本、3 轮取中位数。
- 应用与还原各做一次真实演练，还原后参数与备份一致。
- 公开仓库不含真实 IP、域名；夹具虚构。

## 未决（开工前要先查清）

- 面板到 pdnd 是否已有下发动作的通道（现有配置下发是否能承载"应用 / 还原"），没有就加一条最小的 gRPC 动作，要走 proto 兼容规则。
- pdnd 服务是否以 root 运行（决定能否写 `/etc/sysctl.d`）；非 root 就只检测、建议，不应用。
- 三台入口机 NIC MTU 9001 与卡顿的关系是推测，先做路径 MTU 实测（只读，不依赖本功能）。

## 分期

- P0：在一台入口机手动实测路径 MTU 与重传（不改产品代码）。
- P1：`hostprobe` + 心跳字段 + 表 + 详情页只读展示。
- P2：建议规则。
- P3：应用 / 还原（下发通道）。
- P4：安装 `PDND_TUNE` 开关；撤掉 ny-zhaji-any 里的 `entry-tune.sh`。
