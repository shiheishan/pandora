---
paths:
  - "pdnd/node/defense*"
  - "pdnd/release/pandora-native-defense.*"
  - "panel/internal/module/node/service/pdnd_install.sh.tmpl"
---

# 节点防御层上报、开关与安装器

> 从 `pdnd-node-panel.md` 拆出的小节，文字未改。其余规则在 `pdnd-node-panel.md`；完整原文见 `docs/rules-history/`。

## 防御层上报（特性 defense_v1，pdnd/node/defense_report.go，设计见 docs/node-defense/）

- 协商：节点 Hello.features 带 `defense_v1`（`sessionFeatures`），面板 Welcome 回同名才算协商成功（`onWelcomeDefense`）；断流、墓碑都清掉协商状态。没协商就不取窗口、不发。
- 取数：上报节拍里 `reportDefense` 经 `core.DefenseReporter` 取内核防御层这一窗口的 (来源, 场景, 入站) 聚合。**每个面板自己的取数方名**（`ScopedCore` 加面板前缀），一个进程接多个面板时各取各的；`ScopedCore.DrainDefenseWindow` 只放行属于本面板入站的桶并把标签还原成面板自己的节点 id，别的面板的入站被扫描的情况不外泄。内核不是防御层（没实现接口）就什么都不做。
- 有界：待发队列 `defensePendingMax`（8 份），满了丢最旧并把桶数记进下一份的 `dropped_buckets`；一份至多 `defenseMaxBucketsPerReport`（2000）桶，按计数从大到小取；内核窗口每个取数方至多 4096 桶、16 个取数方。窗口里什么都没发生时 5 分钟才发一份只带统计的。发送失败留在队列、下个节拍补发；链接不实现 `SendDefenseReport` 的旧替身不崩。
- 内容：只有来源键（IPv4 地址 / IPv6 /64 前缀地址）、场景编号、计数、时间、入站标签、级别与两个标记，不含用户标识、口令、载荷。字段白名单测试 `TestDefenseBucketFieldsAreWhitelisted`，加字段先过隐私评审。
- 2026-11-09 加的三个字段（proto `DefenseBucket` 13–15，面板侧先按未知字段忽略、B 批再消费）：`detail` 场景子原因编号（现在只有 `reality_reject` 用，取值是 `internal/reality` 的 `RejectDetail`：1 不是 TLS、2 不是 TLS 1.3、3 SNI 不在名单、4 没有 X25519 key share、5 认证不过、6 时间偏差、7 short id 不对、8 客户端版本不对；子原因不同的信号分桶）；`distinct_credentials` 该桶里见过的不同凭据个数（认证失败时协议层把凭据原文交给 `base.MarkAuthAttempt`，节点里只留 16 位 FNV 哈希的去重集合、每桶最多 32 个，离开节点的只有个数，`credSetMax` 封顶）；`infrastructure` 来源是本机 `defense.json` 里 `infrastructure` / `proxy_protocol.from` 网段，桶的 `source` 是网段地址、计数是整个网段折起来的，不计分、不进来源表、永不丢弃。
- 去重：面板按 (服务器, boot_id) 的批次号水位去重，只收 `batch_seq` 比水位大的（节点按序发、队列满丢最旧，序号单调；00122 起取代逐批登记），节点进程每次启动换 boot_id。场景编号与线格式 `DefenseScenario` 一一对应，`TestScenarioNumbersMatchWireEnum`（pdnd）与 `TestDefenseScenarioNumbersAreFrozen`（nodeapi）钉住，编号只增不改。
- 面板侧：`panel/internal/module/node/service/defense.go` 的 `IngestDefense`（校验、按设备键口径重新规整来源、同键（来源、场景、入站、子原因）合并、时间夹进 [now-72h, now+10min]、事务内推进水位再累加小时汇总与写状态）；`recvLoop` 分发到 `Session.HandleDefense`，后端没实现 `DefenseBackend` 就忽略。表见迁移 00071 与 00122：没有原始行表，小时汇总保留 365 天、按天汇总永久，清理走 node 的保留期任务（`RetentionTables`，细节见 `module-node.md`「防御存储与总览结论层」）。旧面板收到 `defense_report` 是未知字段，走「无法识别的消息，忽略」，流不断（`nodeapi` 的 `compat_test.go`）。
- 去重：面板按 (服务器, boot_id, batch_seq) 幂等，节点进程每次启动换 boot_id。场景编号与线格式 `DefenseScenario` 一一对应，`TestScenarioNumbersMatchWireEnum`（pdnd）与 `TestDefenseScenarioNumbersAreFrozen`（nodeapi）钉住，编号只增不改。
- 面板侧：`panel/internal/module/node/service/defense.go` 的 `IngestDefense`（校验、按设备键口径重新规整来源、同键合并、时间夹进 [now-72h, now+10min]、事务内登记批次再写原始行与小时汇总与状态）；`recvLoop` 分发到 `Session.HandleDefense`，后端没实现 `DefenseBackend` 就忽略。表见迁移 00071：原始行与批次保留 3 天、小时汇总 30 天，清理走 node 的保留期任务（`RetentionTables`）。旧面板收到 `defense_report` 是未知字段，走「无法识别的消息，忽略」，流不断（`nodeapi` 的 `compat_test.go`）。
- 规则下发的字段 `SessionResponse.defense_rules` 已占位，内容、签名、校验在规则功能（DEF-4xx）里定义，在那之前面板不发、节点收到也忽略。

## 防御开关（面板存、下发给节点；DEF-205）

- 面板存期望档位：表 `node_defense_settings`（迁移 00072，单行，`revision` 每次真正变化 +1，缺省与节点未配置时一致：总开关与 L2 强制执行，L3–L5 仅观察）。后台页 `#/defense`（总览 + 开关设置）；接口 `GET /v1/node-defense/{overview,settings}`、`PUT /v1/node-defense/settings`（登录 + `RecentReauth` + 幂等 `node_defense_settings`；五项必须都给，取值只能是 off/monitor/enforce，否则 422 逐字段；内容没变不推进修订号也不写审计；审计动作 `node.defense_settings.update`，资源类型 `node_defense`，带前后值；提交后 `MarkConfigChanged` 推进配置纪元）。
- 下发：`SessionResponse.defense_settings`（字段 18）。会话建流对齐之后发一次；之后配置纪元推进的轮次里 `pushDefenseAll` 对每条协商了 `defense_v1` 的在途会话再发，只发修订号比该会话已发的新的（`Session.defenseSent`）。读库失败只记日志、不影响配置与名单下发，下一轮重试。没协商的旧节点不发。
- 节点合并（`pdnd/kernel/defense_panel.go`）：本机 `defense.json` 是基线；**本机总开关是上限**（本机 off 永远压过面板，本机 monitor 则面板最多到 monitor）；某一级一旦有面板设置过就以面板为准，多面板共用一个节点时各级取最保守的一档；修订号比已记下的小的忽略（乱序）；不合法的整份丢弃并记日志。面板集合改了要重启进程，没有运行时移除面板的路径（`ForgetPanelDefense` / `ForgetPanelRules` 只在 `kernel/defense_helpers_test.go` 给测试用）。
- 回报：`DefenseStats.effective_levels`（形如 `L2=enforce,L3=monitor,L4=monitor,L5=monitor`，已含总开关）与 `applied_settings_revision`，后台页据此显示每台服务器「已同步 / 待应用 / 本地压低 / 未应用 / 失联」（15 分钟没上报算失联）。
- 总览页的来源排行不含窗口内认证成功过的来源（多半是真用户，只在合计里计数）；IPv6 来源带 `/64`。L4、L5 引擎还没实现，页面上标「引擎尚未实现」，设置会存会下发但现在没有动作。
- 测试：内核 `defense_panel_test.go`、节点 `defense_report_test.go`、面板 PG（`defense_settings_pg_test.go`，其中真提交的用例会还原全局唯一的开关行）、会话下发 `session_defense_test.go`、handler `defense_test.go`、gRPC `defense_test.go`；变异检查 `docs/node-defense/mutate-switch.sh`（28 个，全部杀死，一个只差日志文案的等价变异体不计）。

## 安装器与内核层防御（DEF-504）
- `pdnd_install.sh.tmpl` 里内核层防御是可选项：`--kernel-defense` 才装（或这台机器已经装过单元时自动刷新）；`--uninstall-kernel-defense` 卸载，不需要面板参数，与 `--kernel-defense` 互斥。缺 nft 在 `pandora_preflight` 里就拒绝（早于接入面板消耗令牌）。三个 heredoc（`DEFPATH` / `DEFTIMER` / `DEFSERVICE`）与 `pdnd/release/pandora-native-defense.*` 逐行一致，`TestInstallScriptDefenseUnitsMatchPackaged` 钉住；改任何一边要同步另一边、助手 service 的加固项（`pdnd/defense_unit_test.go`）和 `build.sh` / `verify.sh` 的模板清单。
- `defense.json` 里 `kernel_fw` 由 `pandora_set_kernel_fw` 维护：只改安装器自己写的紧凑形式 `"kernel_fw":{"enabled":…}`，管理员手写的不碰只提示；新建与改写都是 root:pandora 0640、先写 `.new` 再 mv。卸载先关 kernel_fw，再等节点把规则文件改成 `enabled:false`（最多 30 秒，节点没在运行就不等），然后才删单元与目录；兜底 `nft delete table inet pandora_defense`。
- 规则目录 `/var/lib/pandora-native/defense` 归 pandora（0750），里面的文件按惯例以 pandora 身份删（root 不在 pandora 可写的目录里动文件）。主 unit 的 `ReadWritePaths` 已含 `/var/lib/pandora-native`，不需要改。
- 变异检查 `docs/node-defense/mutate-installer.sh`（26 个，不得有 SURVIVED，需 bash 4+）；真 systemd 演练 `docs/node-defense/lab/installer-defense-e2e.sh`（一次性机器，root；它会拒绝在已有这些路径或 pandora 用户的机器上运行）。
