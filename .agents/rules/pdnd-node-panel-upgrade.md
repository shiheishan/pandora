---
globs:
  - "pdnd/upgrade/**"
  - "pdnd/upgrade_cmd.go"
  - "pdnd/node/upgrade*.go"
  - "pdnd/release/signmanifest/**"
  - "pdnd/release/pandora-native*.service"
  - "pdnd/release/pandora-native-upgrade.path"
  - "pdnd/main.go"
  - "panel/internal/module/fleet/service/pdnd_install.sh.tmpl"
---

# 节点端与面板 · 在线升级

通道总述与分层在 `pdnd-node-panel.md`。

## 在线升级（pdnd/upgrade、upgrade_cmd.go、node/upgrade.go）

两块共用的规格（文件格式、原因码、路径、能力名）以 `docs/architecture.md` 11.6 为准；面板侧在 `panel/internal/module/node/`。

- 信任根是二进制里 `go:embed` 的 `upgrade/keys/*.pub`：面板给的清单、签名、地址都只当搬运工。节点进程与 root 助手各验一遍（`upgrade.Check`：验签 → 解析 → 本机架构 → serial），
  助手用的是**已安装的 root 属主二进制自己的**公钥与 buildSerial。`keys/` 里没有 `.pub` = 一切升级 `signature_invalid`。
- `main.buildSerial` 由 `panel/deploy/build-release.sh` 以 `-X` 注入（提交时间）；缺省 `"0"` 是 dev 构建，不声明能力、助手也拒绝。
  `upgrade_v1` 只在四项都满足时声明（`upgradeEnv.upgradeUnsupported`）：serial > 0、内置公钥非空、二进制就是 `/usr/local/bin/pandora-native`、装了 `/etc/systemd/system/pandora-native-upgrade.path`。
- 节点进程（`upgrade.Agent`）只写 `/var/lib/pandora-native/upgrade/`：下载只走 https（`upgrade.allow_http` 只给验收），不跟随降到 http 的跳转，一次 5 分钟、128 MiB；
  日志与回报里的地址去掉查询串。`next.tmp` 核过摘要才 rename，`request` 最后写；失败时暂存件都清掉，只留没下完的二进制。`request` 或 `applying` 已在 = `busy`。
- 断点续传（`upgrade/download.go`，12-20：慢线路上一台机器每次卡满 5 分钟、每次重试又从零下）：5 分钟没下完时，到手的字节留在 `next.part`，`next.part.json` 记它属于哪个目标（清单里本机架构的摘要）、服务器给的强 ETag、是原文还是 gzip 表示。面板按退避再发同一个目标时带 `Range` 与 `If-Range` 接着下，206 就追加，200（面板上的内容或压缩结果换了）就从头来。节点端自己写 `Accept-Encoding: gzip`、落盘的是面板发来的原样字节（Transport 不再透明解压），下完后解压到 `next.tmp` 再核摘要：按 gzip 表示续传的流量约是按原文的 1/3。
  半截不是信任依据，拼出来的文件照样要过清单摘要。清掉重来的情况：换了目标、记录读不出、没有强 ETag、206 接不上、416、解压失败、摘要不符、经通道退回；面板一时的 5xx、429 与连不上不清。失败详情里写「已下多少字节」，分得出是没收到响应还是传到一半。
  这是节点进程的逻辑，从装着这版的机器再升级时才生效；一键安装的重置（`pandora_reset_upgrade`）不删半截，留着也只在同一个目标再来时用上。面板那边的契约是 `handler/pdnd_dist.go` 的强 ETag 与 `http.ServeContent`，守卫 `TestPdndBinaryGzipRange`；节点端守卫 `TestAgentStageResumesInterruptedDownload`、`TestAgentStageResumeFallsBack`。
- root 助手（`upgrade-apply`，`upgrade.Helper`）：单元平时跑装着的二进制，工作区有 `applying`（被打断要续做）且 `.prev` 可执行时改跑 `.prev`——续做时装着的是还没确认的新版，它一启动就崩的话回退跑不起来（10-21 真机测出）。所以续做与回退的逻辑以旧版为准：新版里对续做、回退的修复要到再下一次升级才生效。不收参数，路径全用固定值，不信 request 里的任何路径。暂存目录一律经 `os.Root`；每个文件 Lstat 只认普通文件、大小上限、
  `O_NOFOLLOW|O_NONBLOCK` 打开后 `SameFile` 核对、链接数必须为 1（防硬链接），先拷进 root 0700 工作区 `/var/lib/pandora-native-upgrade/` 再验，验过的那份才装。
  工作区 `applying` 记 installing / installed / rolling_back，被打断后按当前二进制摘要续做；只补一次确认窗口（`Resumed`），回退不来回循环；记录最后删。
  换装前给更早的 `.prev` 留硬链接 `.prev.keep`；普通升级没装成、二进制已是换装前那一版时 `finish` 放回它（摘要、修改时间不变），原来没有的删掉换装时拷的那份；先删工作区记录再放回（记录还在时 path 单元改跑 `.prev` 续做），两步之间被打断由下次助手启动的 `settleKeep` 收拾。否则 `.prev` 与现装相同，自检报 `invalid`，面板判 `backup_invalid`：12-19 之前的面板连下一次升级也挡，之后只拦退回（module-fleet.md「收敛」），这台仍然退不回去（守卫 `TestHelper_RollbackKeepsMachineUpgradeable`）。这是助手的逻辑，从装着这版的机器再升级时才生效。
  重启前必须写成暂存 `applying` 并删掉旧 `healthy`（`prepareMarker`）：写不了就不重启、直接装回 `.prev`，结局 `apply_failed`（否则新进程写不出 healthy、面板却在新 Hello 上记成功、随后必然回退）。删不掉暂存 `request` 时报错退出，免得 path 单元空转。
  节点安装器重跑时先停助手、清掉工作区与暂存件（`pandora_reset_upgrade`，`result` 留着），免得续做把 `.prev` 装回来盖掉新装的版本。
- 编排（`node/upgrade.go`）：只有本条流 Welcome 协商到 `upgrade_v1` 才接指令；暂存在 goroutine 里跑，结局经 `upgradeDone` 回主循环，主循环仍单 goroutine 无锁。
  同时只许一次。Welcome 时写 `healthy`（`applying` 的目标摘要等于自己的 binary_sha256 才写）；Hello 带上的 `last_upgrade` 内容一致才删结果文件；内务节拍把结果报出去后删。
  成功不写结果文件：面板看新 Hello 的 binary_sha256。`LastUpgrade()` 在会话 goroutine 里调，只读文件。
- 经通道退回（`revert_v1`，计划「节点升级重新设计」第 3 步，xiaobai 12-10 批准：只回上一次在线升级之前的那一版、限 48 小时）：`Agent.Revert` 预检后写带 `revert` 的 `request`，复用 path 单元，不加单元；助手 `helper_revert.go` 的检查是权威：`.prev` 是普通文件、与现在不同、修改时间在 `RevertWindow`（48 小时）内、不等于工作区 `reverted` 记的摘要（刚退回时换下来的那一版，防两版来回翻）。检查过了先写 `reverted`（写不上就拒绝：没有它，退回成功后再写一条 revert 请求就能把新版翻回来），再把现在的二进制拷成 `.prev`、`.new` 换成二进制（`swapReverted`），于是确认超时的 rollback 照旧可用；换装失败或在换装前被打断时，`.new` 是旧版唯一的一份，失败路径把它放回 `.prev`、续做把换装做完，不交给 `finish` 删掉。确认超时装回新版后 `.prev` 与现在相同，不能再经通道退，只能重跑接入命令。正常升级成功删掉 `reverted`，`finish` 与 `removeWorkArtifacts` 都不删（坏 request 不能借清空工作区绕过）。拒绝一律 FAILED + `apply_failed`。
- 热升级与上一代（`reload.go`、`drain_limits.go`、`upgrade.Agent.Draining`）：交接后上一代留着排空，手里连续 1 秒没有流才退，这期间运行中的进程以「上一代仍有连接」拒绝再交接。排空有两档时限（xiaobai 12-20 定，照 Amp runner「挂满一天后没有进行中的工作就重启」，取代 12-14 的「排空没有时限」；起因是 12-19 升级后 12 台的上一代 20 多小时没退，手里只剩一条推送心跳或几条被客户端复用的会话）：
  - 满 24 小时，上一代把转发的空闲回收收紧到 5 分钟（`tightenRelayIdle`），只剩心跳的长连接断开、由客户端重连到新一代，一直在传的不动。已在转发的连接在各自下一次计时到点时才按新值判（`core/relay.go` 的 `onTimer` 每次取进程当前值），最晚再过原来的空闲时间；`connection_idle_seconds` 配成 0 的进程已有连接没有计时，只对新开的流生效。这是上一代的逻辑，装着这版的进程成为上一代时才有。
  - 满 72 小时，新一代关掉控制通道（`watchOld`），上一代照「控制通道断开」走停机流程：等 `shutdown_drain_seconds` 后强关剩下的连接再退出。写在新一代，所以对没有这段逻辑的旧版上一代同样生效。
  - 客户端复用的外层会话从交接起就关（xiaobai 12-20 同意要做）：AnyTLS 会话、Hysteria2 / TUIC 的 QUIC 连接、sing-mux 与 VLESS / VMess mux 的复用连接，里面没有在途的流、UDP 会话也没有收发，这样满 `drainLimits.outerIdle`（10 秒）上一代就关掉它（`drainOld` 每拍调 `NativeCore.CloseIdleOuter`，表在 `kernel/outer_idle.go`），客户端下一个请求重连到新一代；在传的流不动。起因是 12-19 那批里，上一代手里是被客户端一直复用的 anytls、hysteria2 会话，整台机器很难同时空下来。
    - 代价躲不掉：关的那一刻客户端正好在这条会话上开流，那个请求失败（协议里没有「别再用这条」的信号，参考客户端开流失败不重试），窗口约一个往返。取值按真客户端实测（`kernel` 包里的一次性测量，不在仓库：sing-anytls、sing-quic 的 hy2 / tuic、mihomo v1.19.34、Xray mux、sing-mux 客户端，中间加 100 / 300 毫秒往返，连续请求、长尾停顿）：空了就关时 12–26% 的请求失败；按每关一次撞上一个失败算，2–3 秒档 3–15%，5 秒档 1.5–7%，10 秒档 0.4–1.6%（各协议合计关 521 次失败 5 次，占请求不到 0.05%），区间两端分别是 100 与 300 毫秒往返。失败只来自这个往返窗口，各协议同样时序下的数字几乎相同。再长只是迁移更慢：anytls 客户端自己会关空了 30 秒的会话。
    - 不做的：Juicity（dae 与官方客户端用的库不看连接被关，要等下一次在死连接上开流失败才换，实测每关一条多 1.2–1.5 个失败请求，与空多久无关）；走 HTTP/2 的承载（Naive、gRPC、h2 的 XHTTP）已有 75 秒空闲 GOAWAY（`inboundHTTPIdleTimeout`），迁移在用连接要另做排空时的 GOAWAY，要逐个客户端核对重试，未做。HY3 的 TCP 回落不带 QUIC 连接，不登记。
    - 这是上一代的逻辑：装着这一版的进程成为上一代时才有，从装着这一版的机器再升级时才生效。守卫见 pdnd-kernel 规则文件「外层会话表」；`drainOld` 的接线没有单独的用例，`UPGRADE_DRILL=drain` 只有 VLESS TCP，不复用会话。
  - 时限只在 `drain_limits.go`，没有配置项。**时限之内仍不许结束上一代，也不许用 restart、回退间接断流**（12-14 曾在 `pandora-native reload` 里给上一代发 SIGTERM 硬推，da36cba18，已撤掉）。守卫 `TestDrainOldTightensRelayIdle`、`TestDrainHardCapEndsOld`、core 的 `TestRelayIdleTightenedWhileRelaying`；真进程演练是 `UPGRADE_DRILL=drain`（`tests/node-upgrade/README.md`），用 overlay 把时限缩到秒。

  节点进程收到升级（或退回）指令时，上一代还在排空就在暂存之前以 `draining`（不是 `busy`：面板把 busy 当「旧任务还在跑」排到后面，会遮掉这次结局，见 module-fleet.md）拒绝，不下载、不写 request、不动二进制；排空后再发照常升。已发布、没有这个检查的旧版仍会走到交接被拒，助手装回 `.prev`、不重启，结局 `apply_failed`：不断流，但助手换装前已把 `.prev` 覆盖成当前版，丢了更早的退回副本，所以旧版的 apply_failed **不算安全推迟**。守卫 `TestAgentStageBusy/draining`。
- 热升级入口只归一个进程（`reload.go` 的 `claimReload`、`reloadClaimed`，12-20）：主进程在 `waitReload` 里开着 `reload.sock` 时一直持有 `reload.sock.lock` 的 flock（只读打开；进程一死内核放锁），交接出去或退出时一起放掉，所以新一代接手时锁是空的。锁文件只由入口所在目录的属主建、0600：属主（pandora）和 root 都打得开，别的本机用户打不开（谁能打开谁就能占住锁，让主进程起不来，所以不放宽成 0644）；root 手工起的进程不建它，否则在 umask 077 下建出属主读不了的文件，主进程从此拿不到锁。入口占着时 `claimReload` 报错、不删文件；锁拿不到（不是属主又还没有锁文件、权限被改坏）时照旧开入口并记一条警告（没有入口就收不了升级）。`main` 在读配置之后、写任何状态之前另查一次：状态目录是标准的 `/var/lib/pandora-native`、不是交接出来的进程、入口有进程占着，就退出码 1 不启动。守护进程的命令行不收位置参数（`parseDaemonFlags`）：`pandora-native version` 报错退出码 2，查版本是 `-version`。
  起因：12-20 有人经 Komari 以 root 跑 `pandora-native version`，位置参数被忽略，起了第二个完整的节点进程（面板会话来回断、留下 root 属主的状态文件），它在 `waitReload` 里删掉主进程的 `reload.sock` 换成自己的；进程被杀、文件被清掉后，主进程的监听还在、文件没了，助手每次都以「主进程没有 reload.sock」拒绝（`apply_failed`），只能重启主服务。这两处都是节点进程启动时的逻辑，装着这一版的二进制才有；锁只在两边都是这一版时互相看得见。没有锁的窗口：主进程启动到连上面板之前、交接途中、没有 `NOTIFY_SOCKET` 的旧单元。守卫 `TestClaimReloadKeepsLiveEntry`、`TestClaimReloadLockOnlyByDirOwner`、`TestClaimReloadLockIsPrivate`、`TestClaimReloadWithoutUsableLock`、`TestReloadClaimed`、`TestDaemonFlagsRejectStrayArguments`；`main` 里那一处没有单独的用例。
- 交接期限一层套一层（`main.go` 的 `handoverWithin` 注释，守卫 `TestHandoverTimeoutsNest`）：新进程从启动起 25 秒内要连上面板，启动后剩下的时间里会话按交接方式建流（`panel/session_handover.go`：单次建流是剩余的 1/4、失败一次就换通道，守卫 `TestHandoverRetriesStuckFirstAttempt`；帧通道取消时直接关底层连接，`TestWebSocketSendUnblocksOnCancel`）；两边控制通道 30 秒（交接时旧进程是已发布的旧版、拉起新进程前就开始计时，改它要按旧版的值算），留 5 秒给拉起与提交；`pandora-native reload` 等 40 秒；systemd 缺省 90 秒。改其中一层先核对整条链，不单改一个数。
  交接没成时新进程把每次建流走到哪一步、各用多久写进暂存目录的 `handover-error`（旧进程只在没人写过时补上自己的原因），助手 reload 失败时读进回报的 `detail`，不加原因码。
- systemd：`pandora-native-upgrade.path` 监视 `request` 与工作区 `applying`（后者让助手被打断后开机续做）；助手单元 oneshot、`TimeoutStartSec=600`，加固后只能写 `/usr/local/bin`、暂存目录与自己的工作区，只有 AF_UNIX、能力只剩 CAP_DAC_OVERRIDE、PrivateNetwork：助手要读写新路径、联网、chown 或用别的能力时，同时改发布包单元与安装器 HELPERUNIT，并上真机验证（单元测试不跑 systemd，挡不住 EPERM / EROFS）。助手单元写死 `/usr/local/bin/pandora-native`，不跟 `PANDORA_INSTALL_DIR`。
  主单元 `StartLimitIntervalSec=300` / `StartLimitBurst=10`，助手重启前先 `reset-failed`。三个单元由安装器内联生成，`TestInstallScriptUpgradeUnitsMatchPackaged` 逐行对照 `pdnd/release/`。
- 测试不需要 root 与 systemd：Agent / Helper 的根目录、二进制路径、`ServiceManager`、时钟、睡眠都可注入。
