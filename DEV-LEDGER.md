# Pandora 开发账本

> 2026-11-12 起的新账本（阶段 1 拆账本）。只记结论：目标、做成了什么、用户的决定、线上版本、回滚件、未验证项、下一步。命令输出、测量原始数据放 PR 说明或 `ops-local/runs/`。
> - **线上现在是什么**：看仓库根 `STATUS.md`（每次发布覆盖）。本账本只按时间追加。
> - **11-12 之前的全部历史**原样在 `ledger/archive/DEV-LEDGER-until-2026-11-12.md`，内容没改。旧节号（V-15、V-26、V-71、V-79、V-84、DEF-803 等）、「目标 2」「顶部怎么发版」这类旧引用，都去归档里按标题搜。
> - 线上机器只写别名 `<AT-PANEL>`；仓库公开，不写 IP、域名、后台前缀、密钥。
> - 写法：一条一个标题（日期 + 事 + 用户原话），下面 3–6 个要点；推测标「推测」，没验证标「未验证」。

---

## 2026-11-04 ～ 11-11 摘要（从归档提炼，细节去归档查）

- **规模**：7 天 main 进了 529 个提交，新增迁移 00099 → 00139；线上面板 11-07～11-11 部署 81 次。全貌见 `ops-local/reports/Pandora-项目审计报告-2026-11-11.md`（只在维护者本机）。
- **11-05**：套餐 2 年 / 3 年付（00109），去掉归档改三个开关；独立节点一期授权、二期商品与购买（V-84）；支付渠道排序、密钥回显必填、易支付类型自由填、GMPay；七七云历史订单、邀请码、佣金与余额迁入（V-79）；用户操作时间线（V-82）、节点访问留证（V-71）。
- **11-07**：防御加固 H1–H4 上线；服务器多实例接入（00116）；用户管理 1–3 阶段；防御中心并入安全中心；项目改为不开子 Agent。
- **11-08**：`relay_only`（00117）、出站一键填写；用户彻底删除（空壳方案）、终止订阅；流量加油包两批；前端提速第一批；七七云旧入口与订阅网关切到 Pandora（据归档）。
- **11-09**：取消后台二次认证；伪装域名备用解析；七七云旧 Clash 模板沿用；节点通道 gRPC / WebSocket / HTTPS 三条互备；用户端新增两套界面（共 4 套）；前端提速第二批。
- **11-10**：后台改版第五批、安全中心收成 4 页；套餐正式排序；sing-mux（面板）；心跳合并；关单 1 分钟内迟到款按原单重买（00134）；设备特征与关联团伙（00128）；运维请求标记（00130）；实例运行状态与配置回执（00131）。
- **11-11**：工单图片（00136、00138）、DoH 密钥（00137）、导入名「站点名 · 套餐名」、外部 IP 库兜底、订阅调整与长期覆盖（00135）、永久标记独立成列（00139）、迁入订阅换档按月价估剩余价值；两位迁入用户的到期已补回（用户定「补回天数，选 A」）。

### 经验（照做）
1. 测速先验证测量本身：同机同时段、多轮取中位数，线上测速隔 25 秒以上并数 429。
2. 节点通道是 mTLS，过不了任何解开 TLS 的代理；改域名或上 CDN 前先查它还兼任什么。
3. 共享 nginx：备份 → 插入 → `nginx -t` 失败自动还原 → 只 reload → 验邻站；改完把模板并回仓库。
4. 只做用户要的范围：加线路、中转、改协议前对一遍用户原话。
5. 节点协议不要原地改；改节点按 node-change-protocol，用真实客户端验收。
6. 一次测量不下结论；结论写错当场作废。
7. 线上 nginx 不是仓库模板那套（docker 里的共享 nginx），模板改动不自动生效。

---

## 2026-11-11 阶段 0：发布只从 main 出（用户「开始阶段 0」）

- 起因：发布从各 rel-* 分支拼版本，线上有 28 个提交 main 没有；迁移 137 撞号；线上被旧基线覆盖过一次。
- 线上提交 `a1dd908f` 合回 main（`fb6b9bbaa`），之后 `bb82ac98d` 也合回（`3c688d27c`）；main 构建出的二进制与线上逐字节相同。
- 构建只用 `ops-local/release/build.sh <工作区>`（拒非 main 提交、脏工作区、占位前端），产物带 `release.manifest`；线上部署第一步跑 `precheck.sh`（拒没清单、哈希不符、库版本高于二进制）。说明在 `ops-local/release/README.md`。
- 迁移号合进 main 时才定，守卫 `panel/db/migrations/versions_test.go`（历史空号只有 00043、00121）。
- 新规则已发给各会话。审计报告里「main 独有 7 项」是按标题比对的误报，逐行 diff 后已更正。

## 2026-11-12 阶段 1：锁定需求（用户「按顺序开工，就在我们当前会话」）

- 1.1 拆账本：旧账本原样移到 `ledger/archive/`，本文件为新账本。
- 1.2 产品决定记录：`docs/decisions.md`，按板块一条一行。核对付款跳转时发现审计报告写的「最后再回 mapi」不对：按提交，11-05 最后一版是收银台新窗口由本页持有（`11180d99c`），之后没再改。
- 1.3 下架用的使用数据已只读查完，数字只写在本机审计报告附录 C（不进公开仓库）。结论：用户端只有 classic 一套在用（报告原先推测七七云，不对）；支付只有 epay 在用，btcpay、coinbase、coinpayments 线上没建渠道；礼品卡从没用过；优惠券只有 1 张用过。R1、R3、R5 用户先说「按建议定」，随后改口「别下架吧留着」：四套界面、三个加密货币适配器、礼品卡都保留不动；顺序改为先做合并与修复，功能新增和删除放到最后（已记 `docs/decisions.md`）。没动代码，三张下架任务卡已撤。
- 1.4 功能目录 `docs/features/` 十个板块已写（待用户过目）；1.5 README 进度已改写，规则精简开了单独会话（用户「5开始」）。

## 2026-11-12 客服消息编辑撤回、独立节点非独享说明（fork-6，用户在该窗口要求「提交main」）

- 只能客服改：后台对客服的公开回复与内部备注可编辑、撤回；已编辑可再编辑，撤回不可恢复；用户与系统消息不可改。迁移 00140 是修订表，原消息不更新；版本冲突回 409，审计不记正文；撤回后正文与附件隐藏，下载也 404。
- 用户端独立节点选购与购买确认加「独立非独享，套餐之外隔离使用，稳定性有保证」，不改价格、资格、资源逻辑。
- 已合入本地 main `a06e0bed1`；support 真 PG 测试、vet、lint、迁移 up→down→up、前端全套检查通过（据 fork-6）。
- 未验证：真后端下后台与用户端的实时联动、全仓 Go 测试与 deadcode；前端产物没嵌入。未推送、未部署。回滚：退代码加 00140 Down。

## 2026-11-12 合并修复清单（用户「其他的合并修复你先做，最后来做这些功能新增和删除」）

按补丁内容比对 main（`git log --cherry-pick`）后，还有 main 没有的改动：

| 顺序 | 项 | 分支 / 提交 | 类别 |
|---|---|---|---|
| 1 | pdnd mux 子流带来源地址：9 台节点已在跑，main 没有 | `rel-mx` `29ca5a424` | **已合** `be377c5fd`（kernel 测试合并版与纯 main 都 ok；第一次 FAIL 没复现，按偶发） |
| 2 | 只封 gRPC 演练、多传输盘点文档 | `audit/transport-preflight-1111` | **已合** `2d8b0a255` |
| 3 | hy2：端口跳跃两批、mod.5、自建 Transport、UDP 逐包路由；hop 第二批闸门「可合」 | `feat/hy2-upgrade`（12 个，含 `feat/hy2-hop`、`fix/hy2-udp-per-packet-route`） | **已合** `a94c15fc1`（用户「4照你建议」，门禁见下方 hy2 一节） |
| 后 | 订阅拉取 ETag 与 304（两版，都没上线、不在 main） | `claude/heuristic-turing-c15c04`、`claude/sleepy-williamson-2b3632` | 新功能，放后面 |
| — | Clash Meta 测速间隔 180 / 120 秒（main 与线上是 600 / 300）；同分支的 DNS 两项 main 已有 | `claude/intelligent-sutherland-d1b2f9` `c8ba0fb07` | 用户「6不动」：保持 600 / 300，不合 |
| 后 | 独立节点绑订阅（`feat/node-bind-sub` `8a7d0e83f`，fork-6 已做完未合；迁移合 main 时改 00143）、HY3 超集（`claude/brave-mendeleev-b0d822`）、2FA | — | 功能新增，放最后 |
| 后 | 下架候选 | — | 用户定全部保留 |

**11-12 第二轮全分支复核**（按提交新增行在 main 里的命中率抽查）：ip 库、工单图片、后台客服发图、实例心跳、运维标记、多实例运行状态、DoH 直连等都已在 main（命中 85% 以上）。真正还没进 main 的只有三批：
- `feat/db-slim`（11-10，用户要求，11-12 用户「开始做」）：四张大表压体积，保留期与接口不变。**已合进本地 main**，迁移改号为 `00141_access_daily_slim`（access_daily 换存法，无损）、`00142_node_history_compaction`（节点指标与留档分级压缩、node_traffic_reports 去掉没人用的 id 列）；每日任务 `node:compact` 04:14（已登记进 panel-app 分钟表）。门禁：Go 1.26.10，一次性库迁移包 5 PASS（含往返）；access、node 全部子包真 PG 1045 PASS，1 SKIP 是要外部真实数据集的 `TestPolicyExpansionRealDataset`。**未发布**：线上跑这两个迁移会重写大表、锁 node_traffic_reports，要单独一车，按迁移前预检、低峰执行，回滚走 Down（00142 的压缩删掉的点不可恢复，Down 只恢复结构）。`db-roles_pg18_test.sh` 没跑。
- `ops-money-paths` / `rel-m`（同一批三个提交的两份）：迟到款、渠道已退款、取消的钱路径 PG 测试与浏览器脚本。**已合**（用户「合，在这里做」）：`f2cdeadf3`～`dd50a738e`；main 上的 `stack.do` 11-11 被当无人用删掉，改由钱路径辅助文件自带。门禁：Go 1.26.10 真 PG，6 个 `*RealPath` 用例 PASS、0 SKIP，gofmt、vet 通过。浏览器脚本 `refund_click.sh` 没跑（要起整套服务）。
- `claude/nervous-noyce-e608a3`：Wless/Fless 新协议第一期样稿，属于功能新增，放最后。

`deploy-manual-order-20261111` 只多两条旧账本记录，内容已在 `STATUS.md`，不再合。

---

## 2026-11-12 hy2 升级线合入 main（`feat/hy2-upgrade` 13 个提交；本地，未推送、未部署、未升级节点）
- **做了什么**：①端口跳跃两批：面板侧（能力位 `hy2_hop`、同机端口门禁、客户端格式）与 pdnd 侧（Linux 上跳跃入站走 recvmmsg 批量收与 GSO，额外端口同步 ECN/DF/packet-info/缓冲，混淆层复用批量接口）；②quic-go 升 `v0.59.0-sing-box-mod.5`，服务端设 `AssumePeerMaxDatagramFrameSize`=1200，兼容不发 max_datagram_frame_size 的官方客户端；③自建 `quic.Transport`：开混淆不回随机探测，不开混淆发无状态重置；④UDP 会话逐包复查路由；⑤节点闸门加 `hy2_hop_ports`、`hy2_obfs` 参数（缺省 0，原运行不变）。无迁移。
- **闸门数字**（同机 A/B，hy2 单协议 + 3 跳跃端口 + salamander，精简版参数，基线两遍量噪声）：总评可合，改善 5、退化 0、不能判 4；hy2 定速每 Gbps 核数 1.96→0.923，单流满速 611→1148 Mbps，UDP 300M 丢包 11.7%→7.64%。样本短、噪声偏大，候选含 mod.5、Transport、hop 叠加。
- **合入前门禁**（WSL，Go 1.26.10，main+分支合并树）：pdnd build、vet、nativewire 全包、kernel 的 hy2/TUIC/混淆/hop 子集、race、lint 0 issues、单文件行数；panel node 的 protocol/repo/service/handler 与 subscription/render 测试（连本机 PG）通过。冲突只有旧账本，已取 main 版本。
- **未验证**：sing-box、mihomo 真实客户端持续跳跃（跳跃与混淆四种组合）、IPv6/双栈、官方 hysteria 2.13 的 UDP 验收；#3/#4 的断网后重连时间；长版完整闸门（idle、failover 等只在精简版跑过）；PG 用例有无 SKIP 未单独核。
- **回滚**：本合并是一个 merge 提交，`git revert -m 1 <合并提交>` 即可；节点端没升级前跳跃端口在任何订阅里都不出，面板侧单独上线无副作用。
- **没进这次合并**：HY3 超集（`feat/hy2-superset`，已有「每连接带宽上限 `conn_bandwidth_cap_mbps`」一项；字段不叫 `client_` 开头，因为面板里该前缀专给订阅参数、会被剥掉），自适应 Brutal、观测、真机 netem 验证都还没做。

## 未完成与待用户定（随时更新）

| 项 | 状态 |
|---|---|
| CI | GitHub 账单未恢复，push 触发已撤（`f1f201862`），门禁靠本机 |
| 迁移 00140 撞号 | 11-12 已定：工单消息修订先合进 main（`a06e0bed1`，用户在该窗口要求「提交main」），占用 00140；db-slim 11-12 先合占 00141、00142，`feat/node-bind-sub` 合 main 时改用 00143 |
| 工单消息编辑撤回、独立节点非独享说明 | 已合入本地 main `a06e0bed1`，未推送未部署；前端嵌入与发布前验收未做（据 fork-6） |
| 独立节点绑订阅 | 后端在分支，前端没做 |
| hy2 #1、#2、端口跳跃 | 已合本地 main（见「hy2 升级线合入 main」一节），未发布；节点端要升级才有批量收发 |
| mux 节点升级 | 部分节点已升，其余进行中（据会话） |
| 备用通道切回 gRPC 最慢约 20 分钟 | 11-12 已修（B13），未部署；节点端要升级才生效 |
| 迁入订阅要带价格依据（代码修） | 等折算口径确认 |
| nginx 模板正则 `{36}` 没加引号 | 11-12 核对：main 已加引号，`render-nginx_test.sh` 有守卫，已关 |
| 下架候选 R1–R9、拍板 D1–D8 | 见审计报告第 7、10 节，等用户定 |
| 留在线上的测试工单 `TK20261111-WLIKXOHS` | 未撤回 |


## 2026-11-12 上线 00140、00141（用户「一起上线」）

- 发布包：临时 main 发布链构建提交 `74dc9bd06`，只含 00140 工单消息修订和 00141 access_daily 瘦身；main 最终恢复到 `b22d8f812`。制品 SHA256 `cdb7a956…f981d9`。
- 线上从库 139 升到 141；serve、worker active，9000/9001 readyz 200。回滚件：`<AT-PANEL>:/root/pandora-deploy-74dc9bd0/pandora.prev`；备份：`/var/backups/pandora/pandora-postgres-20261112T052117Z.dump.age`，本地 `verify-backup.sh` 通过。
- 发布中第一次迁移调用因没有按安装器加载 secrets 环境而未执行，旧二进制已恢复，库保持 139；第二次确认 `runuser` 清环境问题后按安装器方式重试成功。
- 00141 首次运行时发现 `pandora_app` 对新表 `access_origins` 没权限，节点访问留证出现 permission denied 并重试；立即执行正式 `bootstrap.sh grants`，新错误消失。此项是发布流程权限收敛缺口，未丢数据。
- 异地 WebDAV 上传卡住，本地备份已校验但异地成功未确认；停止备份服务后继续发布，标记为未完成。00142 未上线，`node:compact` 未启用，历史节点数据精度不变。

## 2026-11-12 二次升级开工：合并计划、暂停异地备份、部署单一入口（用户「之前的优化报告和我们现在技术型的一起合并为同一个开发计划推进」）

- 计划：技术体检（11-12）+ Saltline 借鉴的 Pandora 改进三篇（诊断、状态机与能力解析、批量与降级）+ 11-11 审计报告的结构部分，合成 7 批，写在 `.claude/TASKS.md`「二次升级优化开发」。不删功能、不动布局。
- 用户定不管：救济等 9 份无节点订阅（内鬼）；隐藏套餐的名字与额度不一致（名字是我们改的）。
- 异地备份暂停到开发完毕（用户「先停止」）：面板机 `deploy.env` 的 `PANDORA_BACKUP_REMOTE_HOOK` 已注释，原文件另存 `deploy.env.bak-pause-offsite-20261112`；本地加密备份照常。恢复：去掉注释。
- CI 仍关：GitHub 账单未恢复（`f1f201862`）。
- 「迁移后漏 grants」根因：产品安装器升级本来含 grants，CI 也有 `db-roles_pg18_test.sh`；是手敲部署绕开了它。修法在维护者本机 `ops-local/release/deploy.sh`（唯一部署入口，source 线上安装器函数库：锁→precheck→核旧哈希→停服→有迁移才备份→换程序留 .prev→migrate→grants→起服→readyz→查新增 error，失败自动换回旧程序）。沙箱 14 项通过，删掉 grants 后 3 项变红；已装到面板机，只读演练正确，服务未受影响。未验证：真实带迁移的一次部署。

## 2026-11-12 批 1 发布护栏收尾（用户「做完批 1」）

- 构建清单补元数据：`built_at`、`go`、`proto_tree`、`frontend_admin`、`frontend_portal`、`gate`；构建前加跑 `go vet ./...`，任何门禁失败不出产物、不留半成品目录（维护者本机 `ops-local/release/build.sh`）。`deploy.sh` 部署时打印这些字段；沙箱测试 14 项通过。
- 发布开关：复用现有 `feature_switches`，用法写进 `.claude/rules/feature-switches.md`（`release.<板块>.<功能>`、迁移种 `enabled=false`、读错按关、稳定后删开关）。
- **新门禁当场查出 main 编译不过**：`order/service/node_order.go:237` 引用节点服务 `PurchaseApply.SubscriptionID`，该字段不存在。原因是独立节点绑套餐（00143）只合了前半（`b22d8f812`），补全的后端提交 `7177dd191`（分支 `feat/node-bind-on-main`）按用户 11-12「先不动」没合。线上不受影响（00140/00141 是从临时回退的提交构建的）。待用户定：合 `7177dd191` 补全，还是从 main 回退 `b22d8f812`。
- 用户选「合 7177dd191 补全」：合入 `fe628c23e`，build/vet/lint 0 问题，node、order、subscription 2324 项通过（1 个已知 SKIP）。嵌入前端过期（web 测试报 admin 入口引用的资源未嵌入），重建嵌入提交 `da47bfdff`。
- **main 能出发布包了**：`da47bfdf` 构建 BUILD_OK，二进制 sha256 前 16 位 `9d87b09bca22eea4`，max_migration=143；同提交重建两次 sha 一致（可复现）。未部署（线上仍是 `74dc9bd0`、库 141，带 00142/00143 两个迁移，上线要用户点头）。
- 门禁口径修正：原 `test-migrations` 没接库，往返用例全 SKIP 但 `go test` 仍返回 0，标签不实。`build.sh` 改为每次建一次性库真跑往返（5 项 PASS），出现 SKIP 就拒绝出包；反向验证：不接库时会被拦下。
- 面板机 `deploy.sh` 换成带清单打印的新版（sha 前 16 位 `71e86d0e8661c58c`，旧版备份 `deploy.sh.bak-20261112`），只读演练 DEPLOY_NOOP 正确，服务未受影响。
- 批 1 完成。下一步批 2 小修。

## 2026-11-12 批 2 小修（用户「开始批 2」）

- 退役节点收口运行状态（`33b6632e7`，迁移 00144 `nodes_retired_runtime_shape`）：退役两条路径清空运行状态，心跳跳过退役节点，迁移先收口存量再加 CHECK。两处缺一不可（只有 CHECK 时旧节点端一拍心跳会整拍失败），红绿各验一次。
- 用户列表默认不含已注销（`3f5614fa2`）：与批量运营共用同一缺省，列表「全部」= 批量预览人数；选「已注销」、按 id 精确查照常可见。
- 吊销/不存在令牌拉取降噪：查实后不改（量小、已有采样、不触发猜链接；长缓存会泄露令牌状态或缓存住读库抖动）。
- 安全角标只数高风险（`71ed8bf9f`）：关注不进角标，只进悬停说明。
- 「打开用户端」跳主域名（`28f0db3b3`）。未验证：线上后台与用户端是否不同域（没找到后台前缀所在的 nginx 配置）。
- 以上未部署；线上仍 `74dc9bd0`、库 141。
- 工单按问题类型五类、门户必选（用户「五类，必选」，`f3f1b80fe`，迁移 00145）：连不上 / 速度慢 / 支付 / 流量 / 其他；只有支付推 high，其余 normal，已存优先级不动。存量映射 technical→connect、billing 不变、其余→other；线上只读查得 general 405、subscription 6、technical 3，上线后为 other 411、connect 3。Down 有损（other 回 general）。门禁：support 真 PG 全过 0 SKIP、必选红绿、一次性库迁移往返 5 PASS、lint 0；前端 vitest 2392 全过、typecheck、eslint、knip 无报。未验证：浏览器里点一遍新建工单；`support_e2e.sh` 本机跑不了。未部署。
- 体检报告转来 11 项（「只做技术缺陷与 bug」）对照后用户定：令牌降噪维持不改；安全角标只数高风险、退役节点收口两项已做的保留；节点列表「⋯」与内联样式/颜色变量不做。00143 核实已在 main（`b22d8f812` + 补全 `fe628c23e`）。数据巡检三条并入批 3，只报警。
- B13 备用通道切回 gRPC 慢（用户「做 B13」）：根因是探测计时按流记。11-11 演练时间线：10:07:13 探测失败，8 秒后解封；10:15:20 面板要求重连，备用通道上的新流把 10 分钟计时清零，所以 10:25:24 才回 gRPC。设计「每 10 分钟探一次」本身没错，是实现里每条新流重开 ticker。修法：下一次探测的时刻记在会话上（`pdnd/panel/session.go` 的 `probeAt`），备用通道上重建流不清零，回到优先通道才清零。修后解封到回 gRPC 最坏约 10 分钟（一个探测周期）。新用例 `TestSessionPrimaryProbeSurvivesBackupReconnect`：旧代码红（1.7 个周期才换回），新代码连跑 5 次都绿；`panel` 包 `-race`、vet、lint 0、单文件行数都过（Go 1.26.10）。未验证：真机再演练一次。节点端要升级才生效，未发布。
- B14 perfseed 跟上接口（用户「做 B14」）：根因是 10 月套餐接口按两类套餐重写，删了 `POST /v1/plans/complete`，activate 一直回 405。改调 `POST /v1/plans`（`publish=true`），套餐代号由后端生成，价格号按周期对上、版本取已发布的；新单测 `TestCatalogPlanFrom`。新冒烟 `panel/tests/perfseed_e2e.sh`（infra → nodesim → activate → users、SQL 核对、再跑一遍确认可续跑），接进 CI node-e2e 排第一（它要求库里没有订单）。本机 WSL 一次性栈：改前 activate 405（红），改后通过 12、失败 0；perfseed 包 vet、test、lint 0、gofmt 都过（Go 1.26.10）。未验证：CI 关着，node-e2e 整条链（另四个脚本跟在后面）没在 CI 跑过。未部署（只是工具，不进线上）。

## 2026-11-12 批 3 续作（用户「接着做批 3」，未提交、未部署）

- 三条只读巡检已接现有 report:integrity：退役节点运行态残留、有效订阅的套餐线路无可服务节点、套餐名流量与当前额度不符；不改数据。上一轮自行省掉退役巡检的决定撤回，00144 CHECK 照旧保留；新巡检同时查原因残留。已知历史无节点订阅/隐藏套餐不自动修、不加私有 ID 豁免，首次会报警，按原规则数量增加才重报。
- 错误信封保留 request_id，增 retryable、retry_after（与 Retry-After 秒数一致），前端 ApiError 接住但不新增自动重试。没有事务提交事实，不臆造 committed=false；HTTP 外的 gRPC/worker/CLI 统一失败契约尚未扩展。
- 新增管理员 GET /v1/system/diagnostics，系统状态卡加抽屉，可重新采样和复制。复用现有健康/asynq/Prometheus 聚合；含工具链、构建提交（未嵌入则明示）、二进制最大迁移、活跃 HTTP、累计分位估计、连接池、节点会话，以及 Redis/SSE/任务/节点读数。白名单无地址、用户、路由标签与任务正文；系统健康最多缓存 30 秒，运行指标即时读。
- 未采集：worker 调度器延迟、每类任务耗时，节点用户同步/流量上报延迟、能力与配置代次/生命周期汇总。现阶段抽屉明确显示未知；没有新增节点协议或采样存储，不能宣称完整诊断观测已完成。
- 前端 npm run check 已通过：199 文件、2394 测试；真 PG report/catalog/subscription/node 包已过，node 有 1 个既有外部情报数据集 SKIP；后续 app 新测试与全仓静态门禁在续作清单记录最终结果。无 SQL 迁移，仅增加内嵌迁移号查询函数。
- 浏览器未验证：开发服务器启动工具两次被应用权限判定服务的服务器错误阻断，未改用其他执行通道绕过。未嵌入前端产物，未提交/推送/部署；批 3 保持未完成。回滚为撤回本批工作区改动（不能覆盖其他会话工作）。
- 后续复核：诊断 DTO、管理员鉴权、部分依赖失败、HTTP 活跃计数归零、累计分位溢出下界、TB 十进制量纲等针对性测试通过。全仓 build/vet/lint 已有一次通过（lint 0 issues），refactorcheck 与迁移编号检查通过；同版本 deadcode 的离线工具运行仍在验证。自查已按 Prometheus DBStatsCollector 源码修正连接池指标名，补映射测试，待最终复验。
- 最终已取得的门禁证据：Go 1.26.10 真 PG 的 node/report/catalog/subscription、app 与 errs/httpx/metrics 测试通过；全仓 build、vet、golangci-lint（0 issues）、refactorcheck、内嵌迁移编号检查通过。deadcode 用缓存里的 x/tools v0.52.0 编译，沿用仓库原脚本忽略表与失效检查，结果没有未忽略死代码。退役原因残留巡检新做一轮变异：移除原因判定后 TestCheckRetiredRuntimePG 失败，恢复后通过。
- 诊断接口的前端 schema 已放进现有 dash/api 契约层并加入真实后端 smoke 清单（本轮没运行 smoke）；构建缺 VCS 信息标 unknown。摘要抽屉补窄屏单列与长字段换行保护，尚无浏览器尺寸证据。最新 app 诊断测试、vet 和受影响包 lint 0 issues；最终工作区 diff --check 通过。

## 2026-11-12 批 3 继续补观测（用户「继续」，未提交、未部署）
- worker 任务观测已加到统一中间件：按类型累计执行/失败/重试执行、平均/最大耗时；每 10 秒写一份 Redis 快照，45 秒过期，serve 只读 Inspector 仍在线的进程。没有快照或覆盖不足标 unknown，采集失败不改任务结果，panic 照常传播。类型上限 128，不加每任务 Redis 往返。
- 调度器展示 asynq 心跳里的 SchedulerEntries.Next 最大逾期秒数，有心跳刷新误差，不把它叫精确调度延迟或队列等待。
- 节点补匿名会话协商能力覆盖、实际传输、配置/名单计算序号上界；计算序号不等于已应用。名单增加“不同版本出队→同版本成功回执”的最近耗时及当前最久等待，同版本重发不清起点；观测字段受会话锁保护，不改变既有确认/重发逻辑。
- node 属主 repo 一次聚合就绪、心跳失联、排空、退役与服务中无有效身份，分别展示业务/观测/身份事实。流量只新增面板最近接收时刻；协议没有采样时间戳，端到端上报延迟仍未采集，未新增协议、未升级节点。
- 浏览器仍阻断：本轮 preview_start 仍因应用权限判定服务服务器错误失败，5178 无现成服务，不绕到 Bash/其他会话启动。新增针对性测试第一轮通过；整套门禁在运行，最终结论另记。
- 本轮主会话按节点通道自查：未动 mTLS/身份验证、proto 或名单业务确认逻辑，新增会话观测字段均在 session 锁内访问，manager 锁不与 session 锁嵌套；诊断接口仍只挂管理员 RequireAuth，聚合不含服务器/实例/用户标识。jobs 观测不吞错误与 panic，快照有类型上限与 TTL，worker 关停先等采集 goroutine 结束再关资源。
- 验证新增路径：真实 asynq Server + Client + Inspector（miniredis）实际执行任务后，观察快照能从诊断读回；无 worker 显示 unknown，Observer TTL 过期、错误/panic 传播与匹配回执测试通过。jobs 与节点会话新增用例定向 -race 通过。浏览器验证仍未进行；未提交/推送/部署。
- 临时干净库最终门禁尝试：维护库因 00133 缺失不能用于迁移往返，已改用临时库并在退出时 drop；该次 WSL 进程没有返回可读输出，未把迁移往返写成通过。此前同一版本完整观测门禁已有 build/vet/lint 0、相关测试 PASS、deadcode 通过；最终新增观测定向测试及 race 通过。

## 2026-11-12 批 3 收尾（用户「看一下剩余需要做的，然后继续」）
- 迁移往返复核：一次性干净库上 `./db/migrations` 6 项测试 PASS（TestRoundTrip、TestMaxVersionMatchesEmbeddedFiles 等），库用完即删；维护库 pandora_test 缺 00133 的历史脏状态没动。
- 浏览器验收（ego-browser，admin 假后端）：诊断抽屉在 1280 与 375 宽度下没有溢出（面板 720 / 375 宽，内容最右 1245 / 355），重新采样后采样时间更新，复制按钮出「已复制」，Esc 关闭后焦点回到「诊断摘要」入口，未采集项显示「未采集 · 未知」。截图因 ego 窗口在后台失败，证据是读页面数据。
- 巡检第四格没在浏览器里看到（假后端巡检全 0，页面里改写返回后查询在后台窗口不刷新）；补了 model 单测钉住三条新代号的中文名、排序与去处。
- 自查（节点通道、鉴权、worker）：诊断路由只挂管理员 RequireAuth；会话观测字段都在会话锁内；没动 proto、mTLS、名单确认；worker 观测随 ctx 退出、写 Redis 2 秒上限；无新迁移、不涉及钱。按全局规则不派子 Agent，由主会话自查。
- 未验证：真实后端 HTTP smoke、节点端到端上报延迟（无协议时间戳，未采集）。本地提交，未推送、未部署。

## 2026-11-12 批 4 结构整理（用户「开始批 4」，本地提交、未部署）
- 4.1 plugin 改名 webhook：代码目录 `module/plugin` → `module/webhook`、事件口 `pkg/pluginevents` → `pkg/webhookevents`、注入方法 `UseWebhookEvents`、启动检查端口名 `WebhookEvents`、六个模块的 `webhook_events.go`。接口路径 `/plugin-hooks`、表名、任务名 `plugin:dispatch`、幂等 scope、审计代号、加密 AAD `plugin_hook:` 与日志文字不变（已落库、在队列里、前端在用）。门禁：build、vet、golangci-lint 0、deadcode、depguard 无漂移、webhook 与六个发事件模块及 app 的测试（含真 PG）全过（Go 1.26.10）。行为零变化，无迁移。
- 4.2a 独立节点授权迁 subscription（`node_grants` 表属主改为 subscription）：表的读写、后台授权增改收回、门户「我的独立节点」与改放、下单落点（`NodeBindTarget`，order 改调 subscription）、购买履约、到期任务都搬过去；node 只经端口给节点事实（名字、在不在、能绑哪些套餐、推名单纪元），名单与订阅线路经端口读有效授权，商品经端口读持有情况与履约。路径、JSON、幂等作用域、审计代号 `node.grant_*`、错误文案、任务类型名 `node:grant_expire` 与调度、SQL 都不变。门禁：gofmt、build、vet、golangci-lint 0、deadcode、depguard 无漂移、subscription / node / order / app / tools 测试（含真 PG）全过（Go 1.26.10）；两处变异验证（有效授权不看到期、名单不并授权）新测试都变红。行为零变化，无迁移。4.2b（商品迁 catalog）未做。
- 4.2b 独立节点商品迁 catalog（`node_products`、`node_product_prices` 属主改为 catalog）：表的读写、后台上架改价下架（`/v1/node-products`）搬到 catalog，节点名与能不能卖经 node 实现的 `SaleNodes` 端口取（不再连 nodes 表）；门户商品列表 `/me/node-shop`、买家资格、取价、履约搬到 order（拼 catalog 的商品与 subscription 的持有、`ApplyNodePurchase`），node 不再碰商品与订阅；subscription 判「节点能放进哪些套餐」改读 catalog 的 `NodeBindPlans`。路径、JSON、幂等作用域 `node_product_*`、审计代号 `node.product_*`、错误文案、`price_gone` 都不变，无迁移。门禁：gofmt、depguard 生成与检查、build、vet、golangci-lint 0、deadcode、catalog / subscription / node / order / app / tools 测试（含真 PG）全过（Go 1.26.10）；三处变异（节点售卖开关不判、资格不看套餐、绑定不限套餐）对应测试都变红。代价：商品列表与取价比原来多一次往返（原来连表一条，现在商品、价格、节点事实各一条），只在后台与门户商品页、下单时，不在热路径。未验证：真实后端 HTTP smoke 与浏览器。
- 4.3 拆出 usage 模块（`module/usage`，属主表 `node_traffic_reports`、`node_traffic_hourly`、`node_user_traffic_hourly`、`node_alive_ips`、`node_usage_daily`，表名不改）：流量留档、经 subscription 扣量、小时汇总，在线来源与每日历史，以及这些数据的读（节点列表在线与 24h 流量、设备计数、看板在线数、订阅流量历史与 `GET /v1/subscriptions/:id/traffic`、报表三项、防御画像用量与规则事实）、保留与压缩都搬过去；node 只编排（事务与重试、节点倍率、节点本周期用量与超限推纪元、按服务器与名单过滤、防御认证来源、扫描类来源 `ScannerSources`），依赖方向 node → usage → subscription。`node_metrics` 不动（和心跳同一条语句，4.4 随 fleet）。路径、JSON、任务名 `retention:node` / `node:compact`、审计代号、HMAC 用途串都不变，无迁移。SQL 条数：同一份测试在 4.2b 提交与本次各量一次，流量首报 4、重放 3、在线 8，一样，已钉成断言 `TestIngestStatementCountsPG`。门禁：gofmt、depguard 生成与检查、build、vet、golangci-lint 0、deadcode、usage / node / report / guard / subscription / app / tools 测试（含真 PG）全过（Go 1.26.10）；变异 4 个都变红（重放判冲突、扫描关联加场景 3、在线不按服务器过滤〔原用例被名单挡住没测到，已补〕、在线多一条 SQL）。代价：看板节点计数、报表按节点流量、账号画像各多一次往返取节点名或在线数，都不在热路径。性能闸门：本机没有面板闸门测试机，用户 11-12 定先不跑，发版前对整合后的提交跑一次闸门兜底（与 4.4 一起）。未验证：真实后端 HTTP smoke 与浏览器。
- 4.4 拆出 fleet 模块（`module/fleet`，用户「只拆不常用的那几块」；属主表 `node_ca`、`server_upgrades`，表名不改）：节点 CA 的生成、封存与签发，在线升级的判定、建任务、下发、回报与 Hello 对账、超时巡检、后台升级视图，节点端发布包下载、校验和与安装脚本都搬过去。依赖方向 node → fleet：fleet 不 import node，服务器事实、会话（升级事实、下发）、`nodes.changed`、下载地址经 fleet 的 `Servers` 端口由 node 实现；node 经 `Fleet` 端口调 fleet（两边都进 `MissingPorts`）。留在 node 的：`servers`、`server_instances`、`server_instance_nodes`、`node_metrics`、心跳与节点通道、接入身份与安装令牌（这些 SQL 和节点表写在同一条里，拆开要多往返）。路径 `POST /v1/servers/upgrade` 与 `/pdnd/…`、JSON、任务名 `node:upgrade_watch`、审计 `server.upgrade_requested`、CA 私钥封存 AAD、提交后键与实时 topic 都不变，无迁移。SQL 条数：同一份测试在 4.3 提交与本次各量一次，发起升级 5、回报 1、Hello 对账 4、服务器列表 5、超时巡检 1，一样，已钉成断言 `TestFleetStatementCountsPG`。门禁：gofmt、depguard 生成与检查、build、vet、golangci-lint 0、deadcode、fleet / node / usage / app / tools 测试（含真 PG，CA 存取的 PG 用例实跑、没跳过）全过（Go 1.26.10）。变异 5 个都变红（判定不看就绪、端口把未就绪报成就绪〔第一次没抓到，补了经端口的 `TestRequestUpgradesNotReadyViaPort`〕、下载地址丢通信域名、回报详情不截断、同一判定变异经 node 链路）。节点通道自查：CA 与证书代码只改了导出名和内部错误前缀（只进日志，节点收到的仍是固定文案「接入请求不合法」），路由的鉴权、幂等与挂载不变，没动 proto、名单、令牌。性能闸门按用户 11-12 定，发版前对整合后的提交跑一次（与 4.3 一起）。未验证：真实后端 HTTP smoke 与浏览器。
- 4.5a guard 改名 security（用户 11-12 定 4.5「防御表全搬，下发留 node」「这次先不动前端」，分两步提交）：代码目录 `module/guard` → `module/security`，app 里的导入别名与变量名跟着改，启动端口检查的名字 guard → security。表名 `guard_*`、接口路径 `/v1/guard/…`、审计代号、任务名、Redis 键、命令 `pandora admin guard-reset`、前端目录都不改；代码里指边缘守卫这块功能的名字（`Guard` 接口、`UseGuard`、`guardNode`）保留。设计稿 4.1 补了原来漏掉的这一行（7 张 `guard_*` 表）。门禁：gofmt、depguard 生成与检查、build、vet、golangci-lint 0、deadcode、security / subscription / access / app / tools 测试（含真 PG，security 73 个用例无跳过）全过（Go 1.26.10）。行为零变化，无迁移。
- 4.5b 节点防御迁进 security（13 张现存 `node_defense_*` 表，表名不改；原先写的 15 张含 00122 已删的 `node_defense_events`、`node_defense_batches`，已更正）：入账、开关与权限组覆盖、规则与豁免、策略、规则包编译与签名、决策、画像、告警、CrowdSec 同步与灰名单编译、按天汇总、15 条 `/v1/node-defense/…` 路由与 5 个任务都搬过去。依赖方向 node → security：security 定义 `DefenseNodes`，由 node 实现（服务器 / 节点 / 权限组事实、ASN 表、名单状态、灰名单数据、自家服务器地址含 DDNS、推配置纪元）；node 定义 `Defense`，由 security 实现（入账、开关、当前规则包、在线入账后的认证来源、三张防御表的保留期）；两边都进 `MissingPorts`。留 node：会话层的协商与下发（`defense_v1`、规则包与开关推送）、IP 情报与前缀名单、公开灰名单的拉取与缩水守卫。路径、JSON、幂等作用域、任务名、审计代号 `node.defense_*`、签名私钥 AAD `node_defense_signing_key`、实时 topic 都不变，无迁移，前端不动。SQL 条数钉成断言（`node/service/defense_stmt_pg_test.go`，同样的数据对比 182c5fd24）：按服务器取开关 1→2（建流对齐与开关下发时每台服务器一次，不在心跳上）、防御总览 29→31、规则页总览 17→18、分组设置有覆盖时 +1，其余 14 项不变，在线入账仍 8。门禁：gofmt、depguard 生成与检查、build、vet、golangci-lint 0、deadcode、security / node / usage / subscription / access / fleet / app / tools 测试（含真 PG）全过（Go 1.26.10）。变异 11 个都变红；其中名字与排序原来由 SQL 保证、搬家后没有测试管着，补了 `TestWithServerNamesOrderAndDropPG`、`TestDefenseGroupSettingsOrderPG`。节点通道自查：没动 proto、pdnd、迁移、gRPC 与 channel 的鉴权；能力名与会话层三个可选扩展接口与搬家前一致，只换了类型所在的包。性能闸门按用户 11-12 定，发版前对整合后的提交跑一次（与 4.3、4.4 一起）。未验证：真实后端 HTTP smoke 与浏览器。
- 4.6 report 改调各模块统计接口：用户 11-12 定按已满足结掉（report 只读自己的 3 张表，别的数字经 15 个窄接口调属主 service；只剩类型解耦，不做）。
- 4.7 订阅「调整」做唯一提交路径（用户 11-12 定「先收 5 个」「旧接口删掉」）：订阅「操作」菜单的换套餐、改到期、改每期流量、改限速、改设备上限五项名字与灰着的条件不变，点了打开「调整」，焦点落在那一项、那一项底色标出（`adjust.ts` 的 `ADJUST_SHORTCUTS`、`AdjustDialog` 的 `focus`；ui `Select` 加 `data-autofocus`），提交走 `POST /v1/subscriptions/:id/adjust`。删了前端五个单项弹窗（`DeviceLimitDialog.tsx`、`OverrideDialogs.tsx`、`SubEditDialogs.tsx` 里的换套餐与改到期）和只剩它们在用的纯函数与 schema；删了后端 `/subscriptions/:id/{change-plan,period-end,traffic-override,speed-override,device-limit}` 五条路由及其 handler、DTO、handler 测试（service 方法留着，「调整」在用；审计代号、同值不写不变）。假后端五个单项改成「调整」的内部步骤（`subEditSteps`）、不再注册路由；冒烟用例、`risk_e2e.sh` 改走 `/adjust`。加时长、加流量、重置流量、改流量上限照旧。已知差异：经「调整」改到期时审计原因是系统写的「管理员调整」（原单项弹窗记空）。门禁：gofmt、depguard 检查、build、vet、golangci-lint 0、deadcode、subscription / app / identity 测试（含真 PG，无跳过）全过（Go 1.26.10）；前端 typecheck（含冒烟 tsconfig）、改动文件 eslint、knip、全量 vitest 199 个文件 2394 条全过。浏览器（ego，后台假后端）：五个快捷项都打开「调整」，焦点分别在 套餐 / 到期时间 / 每期流量 / 限速 / 设备数，对应项标出；经「改设备上限」真提交一次，预览「跟随套餐（3 台）→ 7 台」，提示「已调整标准版：设备数」，读回 7；1280 宽弹窗 720、375 宽弹窗 365，焦点在可视区内、无横向溢出。未验证：真实后端 HTTP smoke 与 e2e（CI 跑）。
- 4.8 四套用户端抽公共层（用户 11-12 晚「按你的建议做」）：新建 `portal/shell-common.tsx`，放三份门户外框（classic、七七云、Vitayr 与 aurora 共用的左侧栏）重复的行为与数据：桌面判断、取账号 / 余额 / 待付 / 未读与设备上报和唯一一条实时推送、页标题插槽与页面挂载、导航角标（99+）、明暗按钮、账户菜单的开合与键盘；三份外框改调它，标记、类名、样式、导航项与文案不动，没合并 CSS、没改布局。行数 classic 342→211、七七云 251→164、左侧栏 247→159。大小：外框分包 JS 合计（含共享块）26,159 → 23,734；首屏 JS 441,830 → 441,836（+6 字节，推测是动态导入预加载表里多了共享块名，上限 445,000）；CSS 46,260 不变。门禁：typecheck、全量 eslint、knip、全量 vitest（200 个文件 2396 条）、两端构建全过。浏览器（ego，门户假后端）：四套界面同一份探针（导航当前项与角标、账户菜单打开首项聚焦 / 下上 / End / Home 循环 / Esc 回到按钮 / 按钮上按下键打开 / Tab / 点外面 / 换页收起、明暗切换与按钮名、子页标题、1280 与 375 无横向溢出、手机标签栏、左侧栏抽屉的 inert 与 Esc 回焦点、`#/me` 落点）在改前代码与改后代码上各跑一次，结果逐字相同。已知差异：左侧栏 `useDesktop` 的服务端快照 true → false（门户用 createRoot，不调用，无实际影响）。规则 frontend-shells.md、frontend-core.md 同步。未验证：e2e（CI 跑）。
- 4.9 迁移期工具直接删（用户 11-13「不会了，直接删」：七七云迁入不再重跑）：删 `app` 的四个一次性子命令 `import-xboard`、`import-xboard-nodes`、`import-xboard-history`、`import-xboard-commission`（`withServicesFor` 并回 `withServices`），连带删只剩它们在用的写入：identity `ImportUser`、`ImportInvites`、`ImportLegacyBcrypt` 与 repo 写法，subscription `ImportSubscription`、`ErrNeedExpiry`、`Provision.importToken`（`issueCredential` 只随机签发），commission `ImportOpening` 与它的写 repo、错误、审计与来源常量、`model.Opening`，order `ImportLegacyOrders`、`LegacyOrderInput`、`InsertLegacyOrders`。线上还在用的都留着：历史订单只读页与销售拆分、旧口令登录与两年保留清理、迁入订阅的换套餐按月价估值、期初佣金计入可用（`OpeningTotalOf`）、账本类型 `commission_opening`、旧订阅地址兼容、表与迁移。约 2,300 行删除，无迁移，接口路径与 JSON 不变。原靠迁入方法造数据的 PG 测试改成直接写库（0 元订阅加带 `import` 的开通事件、`legacy_orders` 行、`user_legacy_passwords` 行、`commission_opening` 分录加 `commission_openings` 行），断言不变；迁入周期、换套餐估值、期初佣金三组去掉造数据那一行后变红。门禁（Go 1.26.10）：gofmt、depguard 检查、build、vet、golangci-lint 0、deadcode 无、subscription / identity / commission / order / ledger / app 测试（含真 PG，关键 11 条无 SKIP）全过。钱的自查：只删写入口，余额、佣金口径与账本读写不变，没有新增金额计算。规则 module-identity、module-order、module-subscription、panel-app 与 docs/features/E-nodes.md 同步。未验证：e2e（CI 跑）。

## 2026-11-12 批 5 状态机与能力解析（用户「开始批 5」，本地提交、未部署）
- 摸底：库里各状态列已有取值 CHECK；Go 转换表 payment、subscription、support、node、giftcard、promo 已有，只有 order 没有；PANDORA-02 里的节点 healthy/stale、订阅 suspended/revoked、工单 archived 是示意状态，不加。节点能力已是显式协商（Hello.features），没有分散的版本号判断。计划 5.1–5.3 写在 TASKS，5.3（能力解释的范围）等用户定。
- 5.1 order 补转换表：`order/service/state.go` 一张表（pending_payment → paid / cancelled / expired，paid → fulfilled），状态只经 `moveOrder` 写（先查表、再带旧状态条件更新）；结算、履约、取消 / 超时三处改走它，零行为变化，无迁移，接口不变。门禁（Go 1.26.10）：gofmt、depguard、build、vet、lint 0、deadcode 无、order / payment / app 测试（含真 PG，关键 6 条无 SKIP）全过；新增穷举单测、Go 状态集合 = 库 CHECK 的守卫、非法与过时写入不落库的 PG 用例；两处变异变红。钱的自查：没改金额、账本与锁序，只把状态写入收口。
- 5.3 能力解释（用户 11-12 定「先做 A」，11-13 完成）：后台服务器详情的「机器」列表，每台在线机器多一行可选能力（防御层、在线升级、端口跳跃、名单增量、访问留证、DNS 托管商清单）：全部支持写一句，有缺项折叠成「缺 N 项能力：…」，展开逐项写原因与影响（如「节点端版本不支持：这台服务器的 hysteria2 节点不能设跳跃端口」）；离线机器不显示（没有会话不猜）。能力名、中文名与原因只在 `node/service/capabilities.go` 一张表，接口 `GET /v1/servers/:id/instances` 每台多 `capabilities`（只增字段），协商口径、proto、pdnd 都没动，无迁移。门禁（Go 1.26.10）：gofmt、depguard、build、vet、lint 0、deadcode 无、node 各包与 app 测试（含真 PG，关键 5 条无 SKIP）全过；前端 typecheck、改动文件 eslint、knip、相关 vitest（含假后端 schema 守卫）过。变异：表里少一项、访问留证原因判反、DNS 恒支持、传输事实不带 DNS 清单、前端不判离线，五处都变红。浏览器（ego，后台假后端）：主机器「可选能力全部支持」、加进来的旧版机器「缺 5 项能力」，回车展开与收起，焦点环 2px，1280 与 375 无横向溢出，机器失联后能力行消失；截图因 ego 窗口在后台失败，证据是读页面数据。中途发现自己写错的测试（DNS 清单要带 `dns_providers_v1` 标记），已按协议改正。未验证：真实后端与真实节点端（新旧版本）上看到的清单。
- 5.2 逐表核对状态写入（11-12）：核对 order、payment、subscription、support、node、giftcard、promo 全部写状态的地方，转换表与实际写入口径一致（没有表外转换，没改表内容，不用问产品口径）。补了 9 处没先查表的写入，都是表内允许的转换，零行为变化：工单首次响应超时自动升级（SQL 不动以保住部分索引，写后逐行查表，不符整批回滚）、删草稿节点、删服务器（草稿服务器转退役、名下在役节点退役）、渠道建单失败作废占位意图、到账标意图成功、卡密过期与兑换。新增 `testkit.AssertCheckValues` / `TransitionStates`，7 个模块 9 张表（orders、tickets、nodes、servers、payment_intents、late_payment_cases、subscriptions、gift_card_codes、coupon_redemptions）各一条「转换表状态 = 库里取值 CHECK」的 PG 守卫，order 原守卫改用它。门禁（Go 1.26.10）：gofmt、depguard、build、vet、lint 0、deadcode 无、七个模块与 testkit、app 测试（含真 PG，守卫 8 条无 SKIP）全过。变异 11 处都变红（5 张表多 / 少一个状态让守卫变红；6 处删边让补的查表拦下，含作废占位意图的专门用例）。第一轮门禁抓到我把 `errs.Newf` 当 printf 用，已改成 `errs.Wrap(errs.Internal, fmt.Errorf(...))`。没纳入（没有转换表）：节点身份与实例、支付回调事件处理状态、独立节点授权、优惠券启停。无迁移、接口不变、不涉及前端。钱的自查：支付两处只在写状态前多一次查表，表内转换恒为真，没改金额、账本与锁序。
- 用户 11-12 定：没有转换表的四类状态（节点身份与机器实例、支付回调事件处理状态、独立节点授权、优惠券启停）「先不补」，结构简单，留着现状。批 5 三步（5.1 f8c23e294、5.3 25092d1ee、5.2 7375d88a3）都已本地提交，未推送；性能闸门发版前统一跑。

## 2026-11-13 批 6 批量与降级（用户「按计划做 6.1 6.2」，本地提交、未部署）
- 摸底：高频写入（心跳、流量与在线入账、建流对齐）早已批量并钉了条数；节点列表与仪表盘总览也已是批量读，只是没钉断言；降级方面登录会话 503、支付渠道失败都有明确提示，看不到的只有两处：Redis 断了时非严格限流放行、实时推送没发出，都只写 Warn 日志。不做：节点列表提速（后端没有测出的瓶颈，1.34 秒主要在前端）、PANDORA-03 的降级模式枚举（新机制）、worker 错峰（没有积压证据）；门户字体方案（6.3）等用户定。
- 6.1 降级可见（33ce85f6c）：`redisx.Degraded` 进程内计数（次数与最近一次时间），限流的两处放行经 `Limiter.fallback` 计数，发布器没发出（客户端取消不算）经 `Publisher.Failures` 计数；系统状态的 redis / sse 两项近 10 分钟内有降级就从 ok 转 warn，说明里写「本进程累计 N 次」，down / unknown 保持原状只补说明。放行口径不变，接口形状不变（只用已有的 message），前端不改。已知限制：计数只是 serve 进程的，worker 里没发出的推送不在里面；进程重启清零。门禁（Go 1.26.10）：gofmt、depguard、build、vet、lint 0、deadcode 无、redisx / ratelimit / realtime / report / app 测试（含真 PG）全过；变异 4 处都变红（放行不计数、取消也计数、不看 10 分钟窗口、不转 warn）。未验证：装配那一行（wire 里传 `Fallbacks`）没有测试钉住，漏传只是不显示降级。
- 6.2 条数守卫（3aaadb0f3）：节点列表 `QueryNodes` 一页固定 10 条 SQL（2 台服务器 2 个节点与 6 台 10 个节点相同；套餐用量走假 catalog，不含 catalog 那一条），仪表盘总览重算固定 12 条（全栈真 PG，先删 30 秒短缓存再量；1 个用户 1 个套餐与 4 个用户 4 个套餐相同），都钉成 reqstats 断言，查询本身没改。门禁（Go 1.26.10）：gofmt、depguard、build、vet、lint 0、deadcode 无、node 各包、report、app 测试（含真 PG）全过。变异：列表循环里逐行多查一次 → 12 / 20 条变红；总览多一趟 → 13 条变红。第一次逐行变异传了空列表、函数直接返回没发 SQL，所以没变红，改用真实行 id 后变红（是变异写错，不是守卫漏）。
- 批 6 的 6.1、6.2 都是本地提交，未推送、未部署；不碰热路径查询，性能闸门按用户定发版前对整合后的提交统一跑。6.3 门户首屏字体方案待用户定。

## 2026-11-13 批 7 两步验证 2FA（用户「开始批7（2FA）」「2fa和正常登录都支持」，本地提交 68b262a97、未推送、未部署）
- 用户定：账号自选开关，开了的登录多输一次动态码，没开的照常一步登录；用户端与后台都能开；邮件链接登录也要动态码；手机与恢复码都丢了由后台管理员在用户详情替他关，管理员自己丢了用本机命令 `pandora admin reset-2fa --email`。工程取舍：快捷登录链接由已过两步的会话签发，不再要第二步。原批 7「前端状态契约与界面细节」顺延。
- 做了什么：迁移 00146（`user_totp` 密钥封存密文 + `last_step` 防重放；`user_totp_recovery` 10 个恢复码只存 HMAC；Down 删两表，回滚后所有账号回到只用口令）；口令登录（两端）与邮件链接登录对开了 2FA 的账号只回 5 分钟凭证，`POST v1/auth/login/second-factor` 交码才建会话；凭证绑定域、每张最多试 5 次、记凭据纪元；错码与口令共用账号失败计数（15 分钟合计 10 次）。「我的」四个接口两端共用，后台替用户关闭接口，注销时整组删除。审计 `user.two_factor_enabled / _disabled / _reset / _recovery_used`。算法用 `pquerna/otp`。前端：两边登录页懒加载第二步；门户账号安全「两步验证」弹层（扫码、手动密钥、恢复码下载与复制）；后台账户菜单「两步验证」弹窗、用户详情右栏「关闭」；假后端与 mock 测试整套。
- 门禁（Go 1.26.10，WSL）：gofmt、depguard、build、vet、lint 0、deadcode 0；auth、identity（含真 PG）、settings、app、audit 测试过；迁移往返（临时新库）过；`TestAuditActionsMatchFrontend`、`TestAdminWriteAllowlistMatchesMock` 过；嵌入产物首屏预算过（后台 JS 396,555 / 400,000；门户 JS 443,041 / 445,000，门户余量从约 4.5KB 降到约 2KB）。前端 typecheck、eslint、knip 0、vitest 203 文件 2410 条全过。变异 5 处都变红（不查动态码、码可重放、恢复码可用两次、凭证跨域、第一步清零失败计数）。
- 浏览器（ego，假后端，读页面文字作证据，截图因窗口在后台失败）：门户两步登录（错码、6 位预检、切恢复码、码对进外框）、关闭（错口令落密码框）→ 重新开启（二维码 168px 加载、错码不开、10 个恢复码、下载文件含全部码）→ 恢复码登录（大写去短横线也认）→ 同一恢复码再用被拒 → 邮件链接登录也进第二步；后台两步登录、账户菜单弹窗、用户详情替用户关闭。1280 与 375 无横向溢出。
- 顺带改：前端 `ACTION_NAMES` 删掉 Go 已不写的 `commission.opening_imported`（批 4.9 遗留，审计对照守卫一直红）；门户登录页文字按钮（用恢复码、换个邮箱、返回登录）手机点击区补到 44 高（桌面不变）。
- 未验证：真后端 + 真 Redis 上的整套两步登录（只在假后端与 Go 单测、真 PG 里走过）；真手机验证器扫二维码（只核对了 otpauth 链接与 PNG 能加载）。后台确认框按钮手机上 34 高，与后台其它弹窗一致，没动。
- 本机真后端验收（11-13，用户选「本机真后端验收」）：WSL 里用 HEAD 编的面板（带嵌入前端）+ 真 PG 18（临时库 `pandora_e2e7`，迁到 00146）+ 真 Redis（16379），development 环境，不碰线上。接口脚本 40 条全过（另 1 条是脚本自己把注册的 201 判成 200）：没开时一步登录；setup 回 6 位 / 30 秒 / SHA1 的 otpauth 与 240×240 PNG；开启用过的码不能再登录；凭证 Redis 只存哈希（`tf:` 键、TTL 300）；第一步不种 cookie、第二步才种；恢复码大小写与分隔符不论、只能用一次；门户凭证拿到后台 401；关闭口令错 422 且不掉线；试满 5 次后对码也 401；后台开启、两步登录（`pandora_admin_rt`）、替用户关闭（超长原因 422、再关 409）。浏览器（ego）门户开启 → 下载恢复码 → 两步登录 → 刷新仍登录 → 恢复码登录；后台两步登录 → 刷新仍登录 → 账户菜单 → 用户详情替用户关闭，都过。`pandora admin reset-2fa` 四种情况（缺参数、没这个人、正常关、没开）提示正确，关后管理员一步登录。审计只记剩余数字，不含密钥与码；登录时用恢复码的审计操作者是 anonymous（对象是该用户，与登录失败同口径）。
- 发现：验证器里的条目名（issuer）取主域名主机名，后台第二步提示写「输入 <站点名> 的 6 位动态码」，两者可能对不上（本机是 127.0.0.1 对 Pandora）；待用户定改提示还是改 issuer。后台用户列表用 `#/users/list?q=<邮箱>` 打开时页面没显示该用户，没深究（接口按 filter 搜索正常）。未验证：真手机验证器扫码。
- 提示统一与手机扫码（11-13）：用户选「改提示文字」，后台两步登录提示改成「打开手机上的验证器，输入显示的 6 位动态码」（与门户一致，不写站点名，避免和验证器里按主域名显示的条目名对不上），提交 9b35345ea。用最新代码重起本机真后端后，用户用手机验证器真扫码测试，回复「测试好了没问题」。之后清理完：服务与 Redis 已停，临时库 `pandora_e2e7` 已删，`/root/pd7`、测试口令文件与浏览器脚本目录已删。批 7 至此全部验收，未推送、未部署。

## 2026-11-13 批 8 体验与状态反馈（用户「开始下一批」「按计划做」，本地提交 ebcd2764a、未推送、未部署）
- 即总路线第四批「体验」（原批 7「前端状态契约」顺延）。摸底：后端错误都带 request_id 但前端没显示；`useRealtime` 算出了断线状态但外框丢掉了；正式包 `-buildvcs=false`，诊断摘要「构建提交」在线上应恒为「未记录」（推测，未登线上核对）。
- 8.1 排障编号：显示 request_id 末尾 8 位（UUIDv7 前 8 位是时间戳，一分钟内相同）；也认 nginx 502 / 504 信封的 `$request_id`。写失败只在 5xx 时带编号，4xx 业务结论不带；读取失败有编号就带。后台 `useFailure` 统一，门户与后台 18 处直接 Toast 原话的地方改用 `failureText`。
- 8.2 后台实时断开提示：外框顶部吸顶窄条，4xx 停下立刻出，连不上满 15 秒才出，「刷新数据」重拉当前页查询，连回来消失。门户不加（用户同意）。
- 8.3 `build-release.sh` 经 `-ldflags -X` 注入版本与提交号，诊断摘要多「版本」、「构建提交」优先用注入值。**偏离计划**：不做「数据库当前迁移版本」，因为运行角色 `pandora_app` 按 `configure-app-role.sql` 故意读不到 `goose_db_version`，部署 precheck 已拒「库版本高于二进制」。
- 门禁：前端 typecheck、eslint、knip 0、vitest 206 文件 2419 条；Go（1.26.10）gofmt、build、vet、lint 0、deadcode 0、app 与 report 测试；build-release mock PASS；真二进制 `go tool nm` 见两个符号且值在。首屏后台 JS 396,548、门户 443,297（+256，预算 445,000）。变异 5 处都红（取前 8 位、4xx 也带、不等 15 秒、不认注入值、构建不带 -X）。浏览器（ego，假后端）：后台断开 8 秒无提示、约 15 秒出、滚动仍吸顶、恢复后消失、stop 立刻出，1280 / 375 无溢出；门户 error 场景读取失败显示「（排障编号 bda1b0b8）」。gitleaks 两套规则无命中。
- 未做 / 未验证：5xx 写失败的 Toast 只在单测里验证（假后端没有能稳定触发写 5xx 的路径）；线上实际用 `ops-local/release/build.sh` 构建，没加 -X 之前线上诊断仍是「未记录」（待用户点头再改，仓库外文件）。
- 过程事故（已处理）：一次 sed 链失败后把别处遗留的 `/tmp/ins.txt` 插进了 mock 测试，已 `git checkout` 还原；一次把规则改到了主目录的 `.claude/rules`（不是工作区），已当场改回，主目录无残留。
- 线上构建脚本（11-13，用户「改 build.sh」）：`ops-local/release/build.sh`（仓库外、被忽略，备份 `build.sh.bak-20261113`）编面板时经 `-ldflags -X` 注入版本号（`git describe --tags --match 'v*' --always`）与完整提交号，模块路径读 go.mod；清单多一行 `version=`。代码有 `internal/app/build_meta.go` 时编完核对二进制里真有这两个值，没有就不出包；批 8 之前的提交跳过核对照常出包。验证：把新加的构建段原样摘出来，在当前 main（8d28773d2，有 build_meta.go）上注入成功并核对通过；在 177bf695f（批 8 之前）上照常出包并提示「未记录」；把 -X 路径故意写错时被拦下（「二进制里找不到提交号」）；`deploy_mock_test.sh` 14 项全过。没跑整条 build.sh（会生成正式产物，同一提交不能再构建）。回滚：`cp build.sh.bak-20261113 build.sh`。
- 更正：本工作区 `main-merge` 检出的是本地 `main`，批 7、批 8 的提交（68b262a97 … 8d28773d2）都直接在本地 main 上，未推送；之前汇报说在 deploy-manual-order-20261111 分支是看错了（那是主目录的检出分支）。

## 2026-11-13 发版准备（用户「准备发版」，未部署）
- 线上只读核对：二进制 `cdb7a956fa960e83…`（11-12 临时构建 74dc9bd06）、库 141、serve / worker active；线上 deploy.sh `71e86d0e8661c58c`、precheck `fa0baf61d5b41d4f` 与本地一致。
- 这次带 5 个迁移 00142–00146（自 bb82ac98d 起 269 个提交，含批 5–8）。线上预检：node_traffic_reports 363,303 行 / 365 MB（00142 重建索引约秒级，不必单独低峰发）；退役仍带运行状态的节点 22 个（00144 收口）；tickets 417；node_grants 4；node_metrics 135 万。
- 嵌入前端提交 d4c426917；`build.sh` BUILD_OK：`ops-local/pandora-d4c42691/`，sha256 `686734c86c7bc27a…`，max_migration=146，门禁 vet 全仓、web 测试、迁移往返 6 PASS 0 SKIP，版本注入生效（版本号回落为短提交 d4c426917：现有 v* 标签不是当前 main 的祖先）。
- 性能闸门未跑：这台机器上没有面板闸门环境（无 `ops-local/netcup-perf/gate.env`，资产库只有 pdnd 的 nodegate-vm2），待用户定。
- 部署方式（待用户点头）：传到 `<AT-PANEL>:/root/pandora-deploy-d4c42691/`，先 `deploy.sh … cdb7a956fa960e83 --dry-run`，再正式跑；deploy.sh 有迁移时自动做升级前备份、留 `.prev`、失败回退程序。

## 2026-11-13 上线 d4c42691（用户「不跑，直接发」：不跑性能闸门）
- 结果：线上 `686734c86c7bc27a…`、库 146、serve / worker / feed active，日志无新增 error；门户测试账号登录、我的套餐、订阅链接、拉订阅都 200。现状与回滚件见 `STATUS.md`。
- 第一次部署失败并自动回退程序：迁移 141 → 146 跑完后 grants 失败——发布包只带二进制，线上 `/opt/pandora/deploy/configure-app-role.sql` 还是 11-08 的版本，不认 00142 新加的 SECURITY DEFINER 函数。deploy.sh 换回旧程序、readyz 正常，库停在 146（旧程序照常服务）。同步该文件（与仓库只差登记两个函数，旧版留 `.bak-20261113`）后重跑 `DEPLOY_OK`。前后两次各停服约 1 分钟。
- 教训：迁移加了 SECURITY DEFINER 函数或改了 grants 时，发布前把 `panel/deploy/` 下对应运维文件同步到线上；发布流程不自动带这些文件（未改流程，待定）。
- 发现 pdnd 缺陷（上线前就有，面板重启触发）：一台家宽节点在 gRPC、WebSocket 各两次连不上后切到 HTTPS 长轮询，open 请求回 EOF，`helloSendError` 因 EOF 再调一次 `Recv`；`pollStream.Recv` 在没有会话号时一直等，而它的 ctx 要等 `runStream` 返回才取消——死锁，进程不重启永不重连。节点用缓存配置继续服务（流量缓存在本地、名单变更收不到）。其余 47 台正常连回。待用户定：重启该节点进程、修 pdnd（`transport_https.go` / `helloSendError`）。
- 未验证：节点侧真实客户端测速（面板发布不改节点）；新的分级压缩任务（00142）第一次运行的结果。

## 2026-11-13 家宽节点恢复与 pdnd 长轮询死锁修复（用户「Restart it, then fix pdnd」，本地提交、未推送、未升级节点）
- 节点恢复：先发 SIGQUIT 取全部 goroutine 栈（存在该节点 `/root/pdnd-sigquit-20261113.txt`），会话 goroutine 卡在 `pollStream.Recv`（transport_https.go:174）← `helloSendError`（transport_grpc.go:114）← `runStream`，与读代码的结论一致；systemd 随即拉起（on-failure，NRestarts=1）。约 1 秒后经 gRPC 重新建会话，面板 2 分钟内上报指标的服务器回到 48；面板收到该节点一份流量上报（7 条用户条目、约 318 KB 上 / 117 KB 下，invalid 0、unlisted 0），即真实用户在用。代价：09:47 起这台节点的流量只在内存里、重启时丢了，这段用户流量没记账（利好用户）。门户测试账号不在这台节点的可见组，没做真实客户端测速。
- 修复（`pdnd/panel/transport_https.go`）：没拿到会话号时 `pollStream.Recv` 直接回 `io.EOF`，不再等会话号；收包 goroutine 在 Hello 发成之后才起，那段等待只会在 open 失败后 `helloSendError` 再读一次时走到，等下去就是死锁。守卫 `TestSessionHTTPSOpenEOFReconnects`（假通道掐断一次 open → 必须在 HTTPS 上重连）：修前 10 秒超时红，修后连跑 3 次绿。
- 门禁（Go 1.26.10，WSL）：build、vet、`panel` 包全量测试、linelimit、golangci-lint 0、deadcode 无未忽略项、gofmt（`panel/`）干净。规则 `pdnd-node-panel.md` HTTPS 一条已补。
- 未做：节点端发版与升级（要用户明说）；在那之前，其他配了 https 通道的节点在面板重启时都可能同样卡住，发面板前后要看一眼「2 分钟内上报的服务器数」是否回到原数。

## 2026-11-13 节点端 2026.11.13-487b1fdb 出版并升级 1 台金丝雀（用户「Upgrade one node first」，选「线上版本 + 两处通道修复」）
- 范围（用户选）：在线上节点端 29ca5a42 之上只摘 pdnd 文件：cccb68e78（HTTPS 长轮询死锁）与 8cc22d057（B13，探优先通道的计时按会话记）。不带 main 上的 hy2 升级线（16 个 pdnd 提交里的其余部分），那条线要另在 hy2 节点上做金丝雀。分支 `rel-pdnd-1113`（工作区 `.claude/worktrees/rel-pdnd-1113`），提交 487b1fdb；4 个文件与 main 逐字相同，`pdnd/panel` 与 main 只差 hy2 线的 `types.go`。
- 检查（Go 1.26.10，WSL，在发布分支上）：gofmt（panel）、全仓 vet、`./panel` 与根包测试、golangci 0。构建 `ops-local/build-pdnd-1113.sh`（`PANDORA_PDND_ONLY=1`，与 29ca5a42 同参数）：version `2026.11.13-487b1fdb`、serial 1794561412、amd64 32,997,502 B（预算 33,200,000）`c513b56d…`、arm64 30,670,974 B `6ae78bc8…`。
- 分发：面板机 `pdnd-dist` 先备份为 `pdnd-dist.bak-20261113-29ca5a42`，换入新件后 `pdnd-sign-dist` 签名，内置公钥核对通过。面板按（大小、修改时间）重读清单，不用重启。
- 金丝雀「日本家宽sonet」（vless + anytls，配了 ws+https 备用通道）：后台接口下发升级 10:21:51，暂存 9 秒、换版重启，10:22:09 新版经 gRPC 连回并确认，任务 succeeded（共 18 秒）。改前：1b84d0e1、`cc93e833…`、33 条连接、10 分钟内 10 份流量上报（75 条、约 3.1 MB）。改后：`2026.11.13-487b1fdb`、`c513b56d…`、28 条连接、1.5 分钟内 3 份上报（26 条、约 1.8 MB，invalid 0、unlisted 0），两个节点 running 无原因，2 分钟内上报服务器 48，serve 0 error（该服务器唯一一条 warn 是升级前就有的「不合规的桶」，今天已 121 条）。门户测试账号不在这台节点的可见组，没做我们自己的客户端测速；验收靠真实用户流量。
- 回滚：节点 `cp -p /usr/local/bin/pandora-native.prev /usr/local/bin/pandora-native && systemctl restart pandora-native`（.prev 现在是 1b84d0e1）；分发目录换回 `pdnd-dist.bak-20261113-29ca5a42`。
- 插曲：本机到面板机的直连（SSH 与 HTTPS，含 `jiankong` 域名）在 10:10 前后断了（握手被断），从美国机看面板机正常；之后经 `ssh -J us-netcup austria` 操作，kx.sh 同样经跳板调。本机网络原因未查。
- 未做：其余节点未升级（要用户点头后分批推）；hy2 升级线的节点端发版。

## 2026-11-13 节点端 2026.11.13-487b1fdb 全量升级（用户「其余节点分批升级」）
- 分批（后台接口 `POST /v1/servers/upgrade`，面板机本机 9001 登录）：第 1 批 5 台（arm64、hy2+SS+TUIC、只 hy2、无节点、上次金丝雀）→ 第 2 批 20 台 → 第 3 批 21 台 → 面板所在机最后单独 1 台。每批等 30 秒以上核对：升级结局、版本、心跳、节点 running、升级后流量上报（invalid 0）、2 分钟内上报服务器数、面板 error。
- 结果：今天 48 条升级任务全部 succeeded，0 失败 / 回退；48 台在线服务器全是 487b1fdb；活跃节点 110 个全 running；2 分钟内上报服务器 48（与升级前相同）；10:20 以后 serve 1 条 error、worker 0。
- 那 1 条 error：10:56 金丝雀 sonet 的 gRPC keepalive 超时断了一次（家宽线路抖动），面板正在写心跳时会话结束报 `context canceled`；节点 12 秒后经 gRPC 重连，与升级无关。
- 台湾家宽1-bage 首份流量上报晚到 231 秒：**与升级无关，是这台家宽换了公网 IP**（用户猜「线路比较差」，查实）。该机 `twbage-monitor`（按封锁感知的 DDNS）记录：北京时间 17:29:32 取不到公网 IP → 17:35:10 DNS 同步到新 IP；17:44 前后又断一次 → 17:47:42 同步。两段里网卡流量从每 30 秒 35–66 MB 掉到 0.2–0.8 MB、连入失败次数（扫描器背景约 30 次/分）也掉到近 0，即外面连不进来；出站到面板的心跳每 30 秒照常。断流从 17:29:41 开始，早于它 17:32 的升级。节点只在有流量时上报，所以那几分钟没有上报，不是丢了流量。24 小时内该机 1430 份上报、超过 100 秒的空档只有这 3 次。可改进（未做，属该机 DDNS 脚本，不在 Pandora 仓库）：从断线到 DNS 同步约 5.5 分钟，监测间隔缩短可减少用户断连时间。
- 韩国家宽vv 这次下载较慢，任务在 `sent` 停了约 3 分钟后 succeeded（上次 11-10 是下载超时失败）。
- 没升：离线的 日本zou1（29ca5a42，最后心跳 06:16）、日本zou2（1b84d0e1），上线后要单独点升级。
- 回滚：节点上 `.prev` 是各自的旧版（大多 29ca5a42）；分发目录换回 `pdnd-dist.bak-20261113-29ca5a42`。
- 后续（11-13，用户「Speed up DDNS」）：台湾机 DDNS 脚本已改为先同步 DNS 再探测，并加 30 秒快速跟随；预期换 IP 后约 30–40 秒 DNS 跟上（真实换 IP 时未验证）。机器改动不在本仓库，记在资产库 `servers/twbage-ddns.md`（含回滚）。

## 2026-11-13 推送 main、看压缩任务、发布带运维文件（用户「1 做一下。3 看一下，5 看一下」，选「HY3 挪分支覆盖 main」「只同步部署时用的文件」）
- 推送：远端 main 比本地多 4 个 HY3 提交（别的会话 11-11 推的；4 个文档提交本地已有同内容）。先推备份分支 `archive/main-20261113`（旧远端 main 顶 f8be6d447）与 `hy3/superset-p0`（HY3 顶 9bdc69f49），gitleaks 公开与私有规则扫 origin/main..main 138 个提交无命中，再 `--force-with-lease` 推 main：f8be6d447 → eaac00d0f。用户另定「HY3 是单独的、暂不用」，已记进记忆。
- 00142 压缩任务：每天 04:14 UTC，worker 09:51 重启后还没到点，第一次在 11-14 05:14（奥地利）。两个 SECURITY DEFINER 函数在库里、`pandora_app` 有执行权。压缩前基线：`node_metrics` 1,367,875 行 / 289 MB，`node_traffic_reports` 353 MB。
- 发布带运维文件（ops-local，仓库外）：build.sh 从发布提交取 `configure-app-role.sql`、`bootstrap.sh` 进包并写进清单，另带整个 `panel/deploy` 的哈希表；precheck 只认这两个名字并核哈希（旧清单照放行）；deploy.sh 只换与线上不同的、在 migrate 之后 grants 之前换，失败与程序一起换回，并列出其余运维文件的漂移（只报不换）。mock 测试 14 → 26 项全过，两处变异（不换回、换到 grants 之后）都被抓住；build.sh 新段落单独在当前 main 上跑过（两个文件与提交原文一致、哈希表 59 行）。线上 deploy.sh `71e86d0e…` → `087447c1…`、precheck `fa0baf61…` → `638b920b…`（旧版留 `.bak-20261113`），用现有发布目录 dry-run：`deploy_files=0`、NOOP，旧清单兼容。
- 线上运维文件漂移（只记录，未动）：`backup-postgres.sh` 线上旧版（按天留存），仓库新版要 deploy.env 加 `PANDORA_BACKUP_RETENTION_COUNT`，直接覆盖会让备份失败；`/opt/pandora/deploy/systemd/` 单元副本旧，`/etc/systemd/system/` 生效的已含 `@chown` 日志轮转修复，0 个空 .gz。

## 2026-11-13 批 9 分销中心（用户「先做一个分销功能」「我的意思是用户自己有一个专门批量转卖的后台」「分销订阅域名确实需要单独做」；分支 `feat/reseller`，本地提交 f8208eaf1 / 3e20bbcbf / c895a20d8 / 5b1afcc56，未推送、未部署）
- 做成了：分销商（人工审核通过）在用户端「分销中心」用自己的余额按后台统一折扣批量开订阅、批量续费（勾选或粘贴 / 上传链接）、换链接、销毁退款、设品牌名；导出一行一链接的 txt（给发卡网）与 CSV（留底）。后台新增「分销」板块：申请审核、分销商（暂停 / 恢复 / 备注）、分销设置（总开关、折扣 0–90%、每日上限）。订阅域名页可建「分销专用」组。
- 用户定的口径：客户第一次在 App 里用链接才开始计时（浏览器与聊天预览不算）；补齐天数先不做；所有能购买的套餐都可分销；每天最多新开 200 份（后台可调 1–2000）；分销订阅用单独域名，品牌名分销商自己设；客户不能找到我们网站（链接只出分销专用域名、配置名是品牌名、无导入页与续费页、不发任何到期通知）；不做礼品卡；分销订阅不用优惠券、不计邀请佣金。
- 11-13 用户补定：分销订阅**也用**独立私有 DoH 域名（`subscription.doh_base_url` 与备用前缀），不特殊处理。
- 迁移 00147（申请、分销商，同时进 purge_user_data）/ 00148（订阅待激活两列、分销专用域名组；补回 00134 漏掉的事件类型 period_end_set、quota_limit_set）/ 00149（orders.channel、账本 reseller_refund）。都有 Down，新库往返通过。
- 验证：Go 相关 14 个包真库全过（0 跳过）；全仓 lint 0；前端 npm run check 全过（210 文件 2449 用例）；变异：订阅侧 9/9、订单侧 7/9（余下两条是有意保留的第二道防线）、站点信息不外露 3/3；浏览器（ego，假后端）后台与用户端全流程、四套皮肤 1280 / 375 实点，文字对比度最低 4.6；公开与私有泄露扫描干净。
- 未验证：没连真实后端 HTTP 走过；浏览器截图因窗口最小化没截到；独角数卡 / 异次元能否直接导入 txt 未在真站核对；分销订阅经专用域名的真实拉取（要等分销代码上线、建出分销订阅后才能测）。
- 已知：分销商自己试链接会激活它；申请接口无单独限流；过期提示正文无续费页，客户找分销商续。
- 11-13 分销专用域名上线（用户「我都说你去配置dns啊」「做，先备份」）：DNS A 记录指面板机、不走 CF 代理；Let's Encrypt 证书（DNS-01，续期演练通过）；共享 nginx 新加一个独立站点文件，照 `render-nginx.sh` 订阅域名块只放行拉取、DoH、`/e`、`/v1/sub-probe`，其余 404，没改别的文件，只 reload。验证：探测 204、拉取与 DoH 路径到达面板（伪装 404）、其余路径 nginx 404、80 跳 443；邻站改前改后状态一致。现场值与回滚（删 DNS 记录、删站点文件后 reload）记在 ops-local。
- 11-13 16:53 上线（用户「合 main 准备发版」「可以，部署」）：本地 main 快进到 `696f1aff0`（未推送），build.sh 出包、线上 dry-run 后正式部署，库 146 → 149，回滚件与验收见 STATUS.md。总开关缺省关，用户端看不到分销中心。
- 11-13 线上验收（用户「加组并验收」）：后台订阅域名加了「分销专用」组（缺省组不动）。用门户测试账号临时开总开关 → 申请 → 后台通过 → 后台加 6 元 → 设品牌名 → 开 1 份最便宜的月付套餐（6 元，折扣 0）→ 链接只出专用域名；Clash Verge、sing-box、Shadowrocket 三种 UA 拉取都 200，配置名是品牌名、无续费页，站点名、官网、零售订阅域名、客户备注都不出现，带私有 DoH；第一次拉取后从待激活变在用、到期从拉取时刻起算一个月；销毁退回 5.99 元（已激活按剩余比例）、销毁后拉取 404；扣回 5.99 元、余额归零、关总开关。期间应用日志 0 error。账本留下这几条只追加记录（加余额、分销开通、销毁退回、扣回）。
- 11-13 用户「现在开，折扣等我给用户单独设置，默认是8折」：总开关已开，统一折扣 8 折（discount_bp 2000），每日上限 200；用户端已能看到分销中心入口与申请页。按分销商单独设折扣还没做（现在只有统一折扣）。
- 11-13 订阅规则 ac.luji.ai 默认走节点选择（用户要求；用户确认七七云订阅全由 Pandora 生成，旧 Xboard 与订阅网关都不用了）：`a11503b4f`，Clash Meta / Premium / Stash / Surge / Surfboard 在直连前加 `DOMAIN-SUFFIX,ac.luji.ai,节点选择`，sing-box 加 domain_suffix 路由；Loon、Quantumult X 订阅只有节点行，没加。用户「1」（在本窗口合 main 并发布）后 build.sh 出 `00f996d6`，deploy.sh 预演后正式部署，DEPLOY_OK（无迁移，旧版 `11b2cfc8…` 留作 pandora.prev）。验收：用户 Verge 当前订阅按 Clash Verge、sing-box 1.14、Surge、Stash 四种 UA 拉取都是 200，规则都在、都排在国内直连之前。未验证：用户本机 Verge 刷新订阅后实际走代理。
- 11-13 安全中心拦截报告（用户「按方案做」，参考别家订阅网关的「管理员 IP 黑名单拦截」通知）：`aa45bbd51` + 前端嵌入 `bcbf79333`，迁移 00151（`guard_settings.block_report` 缺省关、`admin_alerts.trace`）。拦截模式下令牌 / IP / UA 黑名单或自动封禁拦下带有效令牌的订阅拉取时，告警中心与管理员群组收到报告（结论与建议、邮箱打码、套餐、剩余流量、到期、来源归属与网络类型、客户端、风险分、近 7 天拉取），同一令牌同一来源 6 小时一次；告警卡多「溯源这个账号 →」。只报告不改拦截。决定：不做「被拦用户下发提醒节点」（会让被拦请求拿到真订阅，和伪装 404 相反，用户没要）。验证：本机 Go 1.26.10 相关包真库测试、迁移往返 0 SKIP、golangci 0 问题、前端 2449 测试、假后端浏览器看了告警卡（1280 / 375 无溢出）与开关；build.sh 出 `bcbf7933`，deploy.sh 预演后正式部署 DEPLOY_OK，库 150 → 151，升级前备份 `pre-upgrade-20261113-174712.dump`；线上库核对开关为 false、trace 列在，上线后日志无新 error，ac.luji.ai 规则仍在真实订阅里。未验证：开关打开后真实拦截场景下的报告（要等真有名单拦下有效订阅）。
- 下一步：用户打开拦截报告开关后看第一份真实报告；推 GitHub、打标签、发 Release 仍要用户明说。
- 11-13 17:32 专属折扣上线（用户「默认的是八折，我可以给他们手动改到 7 这样」）：`resellers.discount_bp` 可空（迁移 00150），空跟统一折扣，后台「分销 › 分销商」点「折扣」设或留空改回；开通、续费、用户端显示都按生效值。线上 `eda9c9af`、库 150，回滚件见 STATUS.md。验收：门禁（Go 全仓 109 包、一次性库迁移往返、lint 0、前端 2452 用例）、变异（去掉专属折扣后新用例变红）、假后端实点；线上用测试账号设 7 折 → 用户端读到 3000，越界 422，改回统一 → 2000；测试账号拉订阅 200、74 节点，日志 0 error。现在没有分销商设了专属折扣。
- 11-13 用户「3 补一下」「5 在页面做好提示就好」：分销申请按账号每小时 5 次（超了 429）；分销中心总览与开完一批的弹层提示「你自己在 App 里试用也会开始计时」，激活口径不改。线上 `4c3529a7`（无迁移，库仍 151）。验收：门禁过、限流用例做过变异；线上测试账号连申请 6 次 → 5 次 409（已是分销商）+ 第 6 次 429；门户包里有提示文字；拉订阅 200、74 节点；日志 0 error。提示条浅色对比度 16.1、深色 13.0，375 宽不溢出。
- 11-13 18:33 安全中心「找得到人」（用户问为什么订阅网关那边一眼看得到、我们找不到；追问后定「拦截/告警/谁被封」，「先做 1 和 2」）：`5529c9cf4` + 嵌入 `79d0c105c`，迁移 00152（`guard_events (token_hash, at)` 部分索引）。① 拦截记录按令牌哈希反查订阅主人（含已吊销凭据），多「账号」列，点开去溯源画像；② 访问日志并进防御中心真拦下的请求（拦截 / 假订阅 / 要求验证），新分段「被拦截」，「仅错误」也带上，每行有命中原因和令牌主人，按账号筛经账号名下令牌哈希查。只读，不改拦截。验证：本机 Go 1.26.10 改动包真库测试与迁移往返、golangci 0、deadcode 无、3 条变异全红；前端 typecheck、lint+knip、全量 2454 用例；假后端 ego 浏览器 1280 / 375 看了账号列、被拦截分段（无横向溢出）、点账号打开溯源画像。部署 dry-run 后正式跑（ssh 在收尾时被断开，没看到 DEPLOY_OK 行；核对：新二进制 `550d1343`、库 152、serve / worker active、readyz 200、日志 0 error、新索引在），升级前备份 `pre-upgrade-20261113-183304.dump`。线上库只读核对：近 30 天 102 条已拦里 59 条认得出账号、challenged 5 条。未验证：线上后台页面实看（没有用管理员账号登录真后台）。下一步可选：第 3 步安全中心首页总览，等用户定。
- 11-13 18:5x 安全中心首页「防御概况」（用户「做第 3 步」）：`d338e3387` + 嵌入 `6e651f9b7`，无迁移。待处理页签（安全缺省页）顶上一张卡：24 小时 / 7 天里已拦下、要求先验证、本应拦（只记录模式才显示）、待确认告警四格，点了去访问日志「被拦截」/ 防御 / 告警；命中原因前 5；被拦最多的账号与 IP 各前 5，点了打开溯源画像。新接口 `GET /v1/guard/top`（两条 GROUP BY 读 guard_events，账号按令牌主人合并）。验证：本机 Go 1.26.10 security 与 app 包真库测试、golangci 全仓 0、deadcode 无、2 条变异全红；前端 typecheck、lint+knip、全量 2458 用例；假后端 ego 浏览器 1280 / 375 看了四格、三栏、点账号打开画像、防御页签不画这张卡，卡内无溢出。deploy.sh 预演后正式跑（这次在服务器上脱离 ssh 跑），`DEPLOY_OK new=115a450ac2fc5d85 db=152`，readyz 200、日志 0 error；线上排行 SQL EXPLAIN 0.2 ms。线上最近一条防御事件是 11-09，所以 24 小时窗口现在是空的、7 天窗口有 107 条。未验证：线上后台页面实看。
- 11-14 02:29 封国内机房改为按四级风险手动开启、新增「自己的机器」标记（用户「改成可以手动开，默认是7天豁免也可以按照层级来升级危险预警程度」「自己的机器单独标记就行」，分级选「四级」，标记「不算豁免做一个标记，因为可以避免是别人用我们机器干坏事」；上线「合 main 并部署」）：`80e602c95` + 嵌入 `cfa705019`，迁移 00153（`node_defense_own_sources`）。门禁不再硬拦：1 可以启用直接开；2 注意要勾确认；3 警告还要原因；4 危险还要输入「确认开启」；服务端现算等级，与页面不符回 409，审计记 risk_level；灰名单不走这套。我加的一处：中、低把握的来源连自动豁免都没有也算 3 级（用户原定义只说了观察不满 30 天），已告诉用户、待确认。标记不是豁免：不进封禁过滤、并从 7 天自动豁免里剔除，只让回放里不算「还没登记」。验证：本机 Go 1.26.10 security / audit / 迁移真库测试、golangci 0、depguard 无漂移；后端 3 条 + 前端 2 条变异全红；前端 2466 用例、knip、两次构建；假后端 ego 浏览器走了标记 → 3 级开启 → 切回仅观察 → 取消标记 → 4 级确认语拦截与开启，375 宽无溢出。build.sh 出 `5c481a60`，deploy.sh 预演后正式跑 `DEPLOY_OK db=153`，升级前备份 `pre-upgrade-20261114-022918.dump`。线上验收（后台接口）：回放 / 规则概览都回 risk_level 3；不带确认切 enforce 409「现在的风险等级是 3 级（警告）…」、带等级不写原因 422 `note`，策略仍是仅观察、版本号没变；用文档段地址标记 201 → 重复 422 → 太宽 422 → 取消 204，审计两条（验收痕迹，标记已删）；线上后台分包里有新文案；部署后日志 0 新 error。未验证：线上后台页面实看（没用浏览器登录真后台）。策略没有切到强制执行，开不开等用户自己定。
- 11-14 真后台实看（用户「你去验证」）：ego 浏览器用管理员账号登录线上后台，只读。节点豁免页：说明条是新文案；「封国内机房的开启风险」卡标 3 级 · 警告，回放 28 行，27 个未登记来源行尾都有「豁免」「自己的机器」两个按钮，「自己的机器」卡片为空，4K 宽和 375 宽都没有横向溢出。规则页卡片写「开启风险：3 级 · 警告 门禁没过也能手动开…」；打开策略弹窗选强制执行，显示 3 级说明、勾选确认、原因必填，空着点「仍然开启」只出两条前端提示、没有发出修改请求，点取消后策略仍是仅观察。本页 19 个接口请求没有失败的。小问题（原有，没改）：手机上行尾按钮高 28，低于 44 的触控建议值；弹窗顶上「需要重新认证」是 11-09 前的旧文字。
- 11-14 10:0x 后台触屏点击区与旧眉题（用户「改，改完直接发」，实看线上时发现的两处）：`f033cf72d` + 嵌入 `65f82d4a8`，只改前端、无迁移。① 新角色令牌 `--hit-min`（缺省 0），后台在触屏设备（`pointer: coarse`）上 44px，Button 用看不见的 `::before` 把点击区上下垫到 44，外观不变（手机上仍 47×28），门户值为 0 不受影响；改前核过没有任何给 Button 传的 className 或元素选择器设 position。② 防御相关 8 个弹窗的眉题「敏感操作 · 需要重新认证」改成「敏感操作」（11-09 起后台不再重新认证）。验证：typecheck、lint+knip、全量 2468 用例、新守卫做过变异（改回 0 变红）；假后端 ego 浏览器：桌面点击区不超出按钮，触屏 375 下点击区 44、点按钮上方 8px 能打开弹窗、无横向溢出。build.sh 出 `6e4870d3`，预演后正式部署 `DEPLOY_OK`（库仍 153）；线上后台主样式里有 `--hit-min` 与触屏规则，门户主样式里令牌为 0，安全分包里旧眉题 0 处、「敏感操作」8 处；部署后日志无新 error。未验证：真手机上实点（只在浏览器触屏模拟里点过）。
- 11-14 11:0x 风险等级只算会被封的来源、开启前提醒快过期的自动豁免（用户问「还有什么建议」后选「先看第 1 条」，再「按推荐改」）：`53a11fb8b` + 嵌入 `b95515e61`，无迁移。查清的事（读代码，未在线上开启验证）：面板自动豁免与节点本机「认证过」记录都是 7 天，策略规则在节点握手前丢包，所以会被封的来源 7 天没认证、开启后再来就永久被封，只能人工登记；「封国内机房」只封把握高的国内云厂商（`matchCNDatacenter`），把握中的运营商 IDC 不在范围里。改动：「会被封」统一成一个口径 `policyBlocks`，门禁与四级风险只看它（我 11-13 加的「把握中没豁免也算 3 级」是错的，已去掉，`no_exemption` 字段删了）；回放每个来源多 `blockable`、`learned_until`；后台不会被封的来源标「不会被封」，回放卡底部与策略弹窗（选强制执行时）列出 3 天内到期的自动豁免，只提醒不挡开启。7 天没改（用户定的默认）。验证：本机 Go 1.26.10 security / audit / 迁移真库测试、golangci 0；后端 3 条 + 前端 1 条变异全红；前端 2471 用例、knip（第一次内存不够，重跑通过）、两次构建；假后端 ego 浏览器看了标签、提醒、弹窗、375 宽无溢出。build.sh 出 `a0bb710e`，预演后正式部署 `DEPLOY_OK`（库 153）。线上：回放 5 个会被封来源全是把握高、其余 23 个把握中标为不会被封；门禁原因换成新文案；风险 3（观察 11 天）；不带确认切强制执行仍 409、策略仍是仅观察；日志无新 error。线上会被封的 5 个里 8.212.x.x 是自家服务器，另 4 个只靠自动豁免：阿里云 123.57（天天连）、华为云 124.70（天天连）、阿里云 47.123（只连过 1 次，还剩 5 天）、腾讯云 129.204（只连过 1 次，还剩 2.1 天）。下一步：前两个请用户认一下是不是自己的机器。
- 11-14 登记两条人工豁免（用户「是，帮我登记豁免」，确认天天在连的阿里云 123.57.x.x、华为云 124.70.x.x 是自己的机器）：经后台接口 `POST v1/node-defense/exemptions` 各登记一条 /32、长期有效，备注写明用户确认；审计两条 `node.defense_exemption.create` 成功。之后回放里两者显示「已登记」，会被封又没登记的只剩 2 个只连过 1 次的（阿里云 47.123、腾讯云 129.204）；风险仍 3 级（观察 11 / 30 天）。策略仍是仅观察。
- 11-14 用户「按照你的建议来」：只连过 1 次的两个来源（阿里云 47.123、腾讯云 129.204）先不登记、不标记；「封国内机房」保持仅观察。**下一步**：12-03 观察满 30 天后看风险等级与当时还剩哪些会被封的未登记来源，交用户决定开不开；开之前看策略弹窗里列出的快过期来源。
- 11-14 **作废上面「登记两条人工豁免」那条**：用户说明「123 我们自己没有这台阿里啊，华为也没有……不是我们探针里的机器」。登记是我误读了用户点的「是」（我问得含糊，没先核对），备注「用户确认是自己的机器」是错的。已经后台接口删掉这两条豁免（审计 `node.defense_exemption.delete`，原因「登记有误：用户说明不是我们的机器，撤回」），两者回到 7 天自动豁免；策略一直是仅观察，期间没有影响。它们是谁的机器还不知道（推测：用户在云服务器上自建中转或用云电脑），开启前要再看。

## 2026-11-14 面板整体审计（用户「再整体审计一下我们的功能，主要是面板，看还有没有进一步空间，还有 bug 问题仔细一点地毯式排查」）——计划，用户已确认「压缩后在这里跑」
- 目标：找出面板（后端 + 后台 + 用户端）的 bug 与可改进处，出一份分级报告（阻塞 / 应改 / 建议，每条带位置、失败场景、证据）；修不修、先修哪批由用户定。
- 范围与顺序（先看证据最硬、最便宜的）：① 线上信号：近 7 天应用 error 按位置归类、慢 SQL、接口 4xx/5xx 分布、队列失败与重试、告警中心；数据一致性只读巡检（账本配平、卡住的订单、该过期没过期的订阅、该解冻没解冻的佣金等）。② 静态：全仓 lint / vet / deadcode、`go test -race`（后台跑）、前端全量检查；扫被吞掉的错误、缺幂等的写接口、N+1。③ 按风险逐模块读代码：钱（订单、支付、佣金、余额、礼品卡、分销）→ 认证会话 → 订阅下发 → 节点通道 → 防御；重点看近两周新代码。④ 浏览器只读走查真站主流程（用户端登录、购买、付款页、我的套餐、工单；后台关键页），1280 与 375。
- 不做：审计期间不改线上、不顺手修（修复另起批次）；不碰节点端 pdnd；不跑性能闸门。
- 验收 / 终止：四部分各过一遍出报告即停，不无限深挖；报告放 `ops-local/reports/`（不进公开仓库）。
- 11-14 **审计完成**，报告 `ops-local/reports/panel-audit-20261114.md`，没有改线上与代码。阻塞 2：① 本地 main 上 `node/service` 的 `TestDefenseStatementCountsPG` 红（「自己的机器」标记让装载豁免多 1 条 SQL，守卫漏改，推送前必须修）；② 8 份生效订阅（套餐「小杯80G-普通用户套餐」）的线路里没有可服务节点（运营定：补节点或换套餐）。应改 5：分销销毁退款对订阅套餐不看已用流量（产品定）；拉取日志随客户端断开丢失；访问日志把客户端取消记成 5xx（2.5 天 736 条全是这类）；套餐名流量不符 5 个一直报（333/888/2888 是否故意待确认）；DoH 每小时数千次 404 来自 11-08 停用的共用令牌（11-09 已记）。其余检查干净：应用 error 7 天 1 条、12 项巡检其余为 0、队列无积压、lint/vet/前端全过、真站 90 次页面走查 0 问题。**下一步**：用户选修哪批。
- 11-14 用户「先修 B1 和 S2 S3」→ 已修并上线 `edb2a0174`（程序 `1c3fb9e6…`，库 153 不变，无迁移）。B1：守卫期望补上自家来源那几条（exemptions 3、publish 18/15、rulesOverview 20）。S2：拉取日志写库改用 `context.WithoutCancel` + 3 秒期限，客户端断开也写进去（新测 `TestLogFetchSurvivesClientCancel`，改回请求 ctx 变红）。S3：`request_end=canceled` 的 5xx 访问行 `status` 记 499、原码放 `resp_status`，只改日志不改响应（测试改回会变红）。验证：三个包真 PG 测试、vet、golangci-lint 0；deploy.sh 退出 0、30 秒无新 error；上线后 5 分钟 serve/worker 0 error，拉取日志照常写（ok 9、revoked 23、not_found 2）。上线后 6 分钟线上已出现 1 条：DoH 请求客户端断开，访问行 `status 499`、`resp_status 503`、Info，5xx 计数 0。**未验证**：取消中的拉取还没自然出现，「断开照写」只有测试证据。回滚：`/opt/pandora/bin/pandora.prev`（a0bb710e，同库）。未推送。剩下 B2、S1、S4 等用户定，S5 后做。
- 11-14 用户「订阅展示页需要加一个星拓的一键导入」→ 已上线 `05e19d0e2`（程序 `6a5f0191…`，库 153 不变，无迁移）。深链按 nextin.wiki「Deep Link」：`nextin://install-config?url=<编码后的链接>`（文档没有名字参数，不带）；放在 iPhone / iPad 一栏（Stash 之后），文档只提 iPhone，Mac 先不列；导入页、门户「添加到 App」、导入统计（`open:nextin`）、帮助中心「点一次更新」同步。验证：subscription 包真 PG 测试、前端 lint/typecheck/vitest 212 文件 2471 条、构建嵌入；本地渲染导入页 375/1280 星拓行深链正确、无横向溢出；第一次上传时 SSH 断开（程序只传了一部分，deploy 没跑，线上没动），清掉重传后 deploy.sh 退出 0；上线后无 error、5xx 为 0，真站门户分包含 nextin 深链。**未验证**：没用真 iPhone 装星拓点过一键导入；「星拓」就是 Nextin 是按台账推断（`render` 规则、订阅网关里的叫法），官网文档里没有「星拓」二字。回滚：`pandora.prev`（1c3fb9e6，edb2a017，同库）。未推送。
- 11-14 用户「有 mac 版好像但是苹果商店下载的」→ 已上线 `ffc25e84f`（程序 `1ca4f9c7…`，库 153 不变）：导入页与门户「添加到 App」的 Mac 一栏加星拓（Stash 之后），备注「只支持 M 系列芯片的 Mac」（App Store 上是 iPad 版跑在 Mac，macOS 12 起，页面注明未针对 macOS 验证）；导入页 App 备注支持按设备覆盖。验证：handler 测试、前端 lint/typecheck/vitest 2471 条、本地导入页 Mac 页签行与备注正确、无溢出；deploy.sh 退出 0，上线后无 error 与 5xx，真站分包含新备注。**未验证**：星拓在 iPhone、Mac 真机上点一键导入（用户正在 iPhone 试）。回滚：`pandora.prev`（6a5f0191，05e19d0e）。未推送。
- 11-14 用户对审计剩余项的决定（原话「这个8个都是内鬼用户，把救济分组改成内鬼，但是用户看不见就行，s1要按照流量计算天数也是一起都是剩余价值体系，s4是我们的设计，a7，可以  s5查一下  a3清理」）：
  - B2：权限组「救济」已在后台改名「内鬼」（审计 `node_pool.updated`，11-14 05:59 CET）；权限组名用户端不显示。核对时发现巡检报的 8 份里只有 5 份在「小杯80G-普通用户套餐」（内鬼组）；另 3 份在「月付100G」（绑香港、日本两个组，组里节点都已停用或退役；另有 1 份管理员订阅不计入），**待用户定**。
  - S1：待确认改动范围后再改（钱相关）。
  - S4：333 / 888 / 2888 是有意设计，巡检照报，暂不改。
  - A7：维持 12-03 观察满 30 天后再定。
  - A3：asynq 归档 42 个已删（critical 1、default 38、low 3），每个任务的原文备份在面板机 `/root/asynq-archived-backup-20261114/`。
  - S5：近 24 小时旧链接拉取（revoked）2070 条来自同一个凭据（`admin_disabled`，11-08 手工停用的七七云旧共用令牌），来自 291 个来源；面板 DoH 404 每小时从 9195 降到 2517（11-14 02–05 时）；香港转发机 11-09 起缓存 404 30 秒，但缓存键含查询串，命中有限。处理办法**待用户定**。
- 11-14 接上一条，用户答复：S1「全部一起改」；那 3 份「帮我无障碍销毁解除绑定是我之前测试套餐」；S5「查一下是不是迅联或者七七云的，不是就挡了」。
  - **线上 bug 已修并上线 `575a1876`**：后台「终止订阅」「换发订阅链接」一直回 422。前端 11-10 起不传原因、service 也已改成选填，handler 还留着「至少 5 个字」；去掉后测试改成空请求体照过（改回旧 handler 两条用例变红）。
  - 那 3 份：两份测试号（门户测试账号的「爸爸的手机」月付100G、另一测试号的月付100G）已在后台终止（状态到期、续费窗口关、链接全吊销，审计照写）；**第 3 份没动**：它就是 S5 那个令牌的账号（七七云旧模板共用账号，qi 开头、自家域名的邮箱），待用户确认。「解除绑定」未做（月付100G 套餐与香港、日本组的绑定还在），待确认是否指它。
  - S5：令牌属七七云旧模板共用账号（不是迅联），按用户口径不挡。
  - S1 已上线 `07254fc6`（程序 `9248af0d…`，库 153 不变）：订阅套餐剩余价值 = 剩余付费时间里落在流量主行（cycle 行，没有时取按月重置的本月 month 行）那一段按天数与流量取小，后面没开始的月份照时间算；不限流量只看时间。换套餐、礼品卡换掉、分销销毁退款、后台开单预览同一处。审计 S1 的情形（第 8 天流量用完后销毁）原来退 22/30，现在不退。验证：order 单测与真 PG 全过（新 PG 用例去掉接线会变红）、giftcard / reseller 测试过、前端 typecheck / eslint / knip / vitest 2472 条过（本机 `npm run lint` 连跑时 knip 内存不足崩溃，分开跑都 0）；真站门户测试账号看换套餐确认页（只报价未下单）：半年按月重置的一份显示「本月这段按天数和流量里少的那项算、后面的月份按天数算」，¥32.00 × 95% = ¥30.46。**已知影响**：流量是取小的那项时，报价到下单之间用户还在用流量，金额会变，门户会回「已更新」要用户再点一次（一次性套餐早就这样）。**未验证**：没有真实下单 / 销毁走一遍。回滚：`pandora.prev`（afc4633b，575a1876，同库）。未推送。
  - 第 3 份（七七云旧模板共用账号的月付100G）：用户 11-14 定「先留着」，不终止；巡检 `subscription_no_serving_node` 会继续报它与内鬼组 5 份。
- 11-14 用户「上线吧」（今天的改动早已上线，推送与否待用户在框里定）；「月付100G 解绑」：后台只能换分组、已发布套餐改线路要过上架检查，解不成空；按推荐改为隐藏、关新购与续费——核对时发现这三项早已是关着的，库里 visibility=hidden、新购 / 续费 / 变更都关，未改动。
- 11-14 用户 iPhone 截图「打不开，批量生成的链接」（分销专用域名上的链接，Safari 显示伪装 404）：原因是分销订阅刻意没有导入页（11-13 定「不能让客户找到我们网站」）。改为给不露站点的导入页，已上线 `6ba7ce93`（程序 `75f8ce33…`，库 153 不变）：标题与配置名用分销商品牌名（没设用套餐名），不显示备注、没有续费入口、链接只取分销专用组（没配仍 404），待激活写「第一次在 App 里更新后开始计时」，打开不激活。验证：subscription 包真 PG 测试过（leak 测试多核对导入页各字段；改回旧写法两条用例变红）、vet / lint 0；deploy.sh 退出 0。**未验证**：没有用真实分销链接在手机上打开，等用户重试。回滚：`pandora.prev`（9248af0d，62e2dc8c）。未推送。
  - 用户 11-14 在 iPhone 上重开分销链接：「能打开了」（业务验收通过）。
- 11-14 用户「推送」：本地 main 39 个提交已推到 GitHub（`771b36275..eda8526a3`）；这次推送没有触发 CI（门禁工作流关着，以本机门禁与 build.sh 为准）。
- 11-14 分销商反馈「无法用链接查询是哪一份，只能用编号查」（分销中心列表搜索框只按备注搜，贴整条链接显示「没有符合的」）。已上线 `934e8fe8`（程序 `390c701f…`，库 153 不变，无迁移）：搜索词同时按令牌哈希匹配当前有效链接（整条链接、带后缀或查询串、裸令牌都认），与备注是「或」，换过的旧链接搜不到；提示改「按备注搜，或粘贴链接」，导出也按同一筛选。验证：subscription / reseller 真 PG 测试过（新用例去掉链接匹配会变红）、gofmt / lint 0、前端 typecheck / eslint / 假后端用例过；deploy.sh 30 秒内 1 条 error 是重启时节点上报 `context canceled`，非本次改动。**更正**：当时写的「真站分销页分包已带新提示」是错的，`粘贴链接` 命中的是旧文字；这一版漏跑前端嵌入，线上门户仍是旧前端（后端按链接搜已生效，只是提示没换）。**未验证**：没有分销商账号，没在真站用真实链接搜过，等分销商重试。
- 11-14 分销商问续费弹窗「没用过的续 30 天 / 用了几天再续 30 天」各是什么意思（用户「搞清楚吧你」）。对照 `subscription.Renew` / `RenewalBase`：待激活叠在占位期末后、从第一次用开始算；在用从原到期日往后加；已到期（30 天续费窗口内）从付款时刻重开、流量重给。弹窗说明改成以买 1 个月为例分三种写（`03cbcb8b`）。发布时发现 `934e8fe8`、`03cbcb8b` 两版都漏跑前端嵌入（build.sh 只打包 `panel/web` 现有产物），补嵌入后上线 `f3786cfc`（程序 `14828024…`，库 153 不变）：真站门户分包 `reseller-DvfZ7tqg.js` 里两处新文字都在。补嵌入时 `npm ci` 删了各工作区共用的 `node_modules`（被 block-view / block-report 两个工作区的 vite 进程锁住，删了一半），用 `npm install` 就地补齐，package 文件没变、`npm ls` 无缺失；那两个工作区的开发服务器可能要重启。验证：前端 typecheck / eslint / 文案守卫 / 分销用例过，本机假后端读 DOM 看到三条说明、无横向溢出（ego 窗口最小化，没截到图；没看手机宽度）。**未验证**：分销商没看过新弹窗。回滚：`pandora.prev`（b5d18450，03cbcb8b，同库）。未推送。
  - 用户 11-14 转达分销商实测：「测试好了，通过」（按链接搜与续费说明业务验收通过）。
- 11-14 用户「查慢查询」（只读，没改线上）：serve 今天 50 条、worker 近 4 天 261 条（阈值 200 ms）。挑耗时最多的三条在线上库直接 `EXPLAIN ANALYZE`：过期防御规则（表 452 行）0.3 ms、认证来源列表（3598 行，已有 last_seen 索引）4 ms、按主键读用户 0.1 ms，日志里却是 300～900 ms。慢的时刻集中在每小时第 15、20 分（同机别的面板的整点备份）和 05:14（本面板保留期清理，worker 里分批跑，不碰用户请求）；主机 swap 用了 6.4 GB（主要是 php，PG 只 98 MB）。结论：语句本身没问题，慢是主机争用，不改代码。
- 11-14 用户问「面板完全没问题了吗」（只读体检，08:11 CET）：07:37 上线后 serve / worker 报错 0、健康检查正常、没有超时未付或已付未开的订单、近 24 小时通知 0 失败、配置下发失败 0。还没清的：① 巡检 `plan_name_traffic_mismatch` 5 个套餐的名字与流量额度不符：小型-300G-高级 实际 333 GiB（174 份在用）、中型-1000G-高级 888 GiB（22 份）、大型-3T-高级 2888 GiB（5 份）、小杯80G-普通用户套餐 一次性总量 10000 GiB（隐藏，5 份）、月付200G 100 GiB（隐藏，0 份）；推测前三个是有意取的吉利数，小杯80G 给 1 万 G 看不出原因，等用户确认，没改。② 节点 日本三网tuic1 / tuic2 所在服务器 日本zou1、zou2 自 11-12 / 11-11 起没心跳，仍是在役；有新鲜节点时下发会先摘掉它们（`preferFresh`），用户订阅里暂时拿不到这两条。③ 巡检 `subscription_no_serving_node` 6 份为已知（内鬼组 5 + 七七云共用账号 1）。
  - 用户「小杯80G 不是故意的，要改」「改了就行发布」：核对后 5 份在用的都是 11-04 从旧站迁入、带旧站额度（333 / 333 / 240 / 80 / 100 GiB），1 万 G 只在套餐定义里；套餐隐藏、新购关；一次性套餐发布新版本不影响已买的。后台「编辑用量」改成 80 GB（审计 `plan.usage_update` 08:21），保存为 v2，**发布被拒**「绑定池中至少需要一个可服务节点」：套餐绑的是内鬼组，组里在役节点 0。现状：生效的仍是 v1（10000 GiB），v2（80 GiB）待发布，5 份订阅额度没变，巡检会继续报。要发布只能给内鬼组加节点（那 5 人就能用了）或改代码放宽发布门槛，都没做；用户 11-14 定「先放着」（v2 留着待发布）。
- 11-14 用户要性能与功能建议，选「先做打包防漏」：`ops-local/release/build.sh`（私有，不进仓库）打包前现场核对前端——`panel/frontend` 下有未提交或未跟踪的文件就拒绝；用工作区 node_modules 跑一遍 `npm run build`（约 5 秒，不 `npm ci`），与 `panel/web/{admin,portal}` 逐文件比，不一致就拒绝；清单 `gate` 多 `frontend-rebuild-identical`。README 同步，上一版备份 `build.sh.bak-20261114`。验证：先确认两次构建与现嵌入逐字节一致（不会误报）；改坏一个嵌入文件 → 拒绝、不出产物；放一个未跟踪的前端文件 → 拒绝；当前 main 完整构建通过（测试产物已删，没部署）。其余建议（服务器长时间离线告警、DoH 无效请求缓存拒绝结果、巡检「已确认」标记、装 pg_stat_statements、限同机其他面板抢资源）等用户挑。顺带发现：库的 `shared_buffers` 是缺省 128 MB（推测没套上运维手册里的 drop-in，未核对配置文件），目前读的都在缓存里，未见影响。
- 11-14 用户「12一起做了」（服务器长时间离线告警 + 私有 DoH 拒绝缓存）→ 已上线 `20b1e10b`（程序 `c9e01b1a…`，库 153 不变，无迁移；08:49:19 CET 起服）。① 巡检第 13 项 `server_offline_long`「服务器长时间离线」：状态 ready、名下有在役节点、心跳超过 30 分钟或从没心跳的服务器；违例数变多就按现有规则进告警中心 / Telegram；后台看板可跳服务器页，RUNBOOK 第 16 章有处理说明。② DoH：令牌不存在、或已吊销且过了宽限的拒绝，按令牌哈希缓存 5 分钟（上限 2 万个键），期间不查库；主人停用等可恢复的情形不缓存。验证：真 PG 测试 9 个包过，两条新用例去掉改动会变红；gofmt / vet / lint 0；前端 typecheck / vitest / eslint 过；build.sh 现场前端核对一致；deploy.sh 退出 0，起服后 serve / worker 0 条 error。DoH 实测：部署前 1 小时 2119 个 `dns-query` 404 全部查库（sql_n≥1），部署后头 2 分钟 97 个里 87 个 sql_n=0。**未验证**：08:49 那轮巡检是旧程序跑的，第 13 项待 09:19 首轮（预期报日本 zou1、zou2 两台）。回滚：`pandora.prev`（14828024，f3786cfc，同库）。未推送。
- 11-14 用户「好1234直接做好」（推送、巡检「已确认」、装 pg_stat_statements；日本 zou1 / zou2「应该等等恢复了先暂时不管……流量用完了就掉线了」，不升级、不处理）：
  - 09:19 巡检首轮 `server_offline_long` 报 2 台（日本zou2 心跳停在 11-11 11:47、日本zou1 停在 11-12 06:16），与预期一致；`alerted_count` 0（没配管理员群组，告警只进不了 Telegram）。
  - 推送：本地 main 13 个提交推到 GitHub（`72a086fb..166deb9e`），推前两遍 gitleaks 过。
  - 巡检「已确认」已上线 `1e8a3f50`（程序 `388a71c1…`，库 154，迁移 00154 给 `integrity_checks` 加 `acked_count` / `acked_sample` / `acked_at` 与两条 CHECK）：后台「要处理」右上「巡检明细」逐项确认 / 取消确认（审计 `integrity.acked` / `unacked`）；确认后结果没超出确认范围（违例不变多、样例都在确认时里）不进要处理、不发告警，超出或回到 0 自动取消。验证：report / audit / 迁移 / app / web 真库测试全过（含迁移往返）；gofmt / vet / lint 0；前端 `npm run check` 212 文件 2473 条过；两处变异（去掉压告警、去掉前端已确认过滤）都变红已还原；假后端上浏览器走查确认 → 要处理 5 项变 4 项、取消回 5 项，1280 / 375 无横向溢出。deploy.sh 退出 0，升级前备份 `pre-upgrade-20261114-092056.dump`，起服后 0 error。**未验证**：没在真站后台点过「确认」（线上三项都还没确认）；deadcode 守卫本机没跑成（GOPROXY=off 拉不到工具）。回滚：先 `migrate down` 到 153 再换 `pandora.prev`（c9e01b1a）。
  - pg_stat_statements：PG 18-main（5440）只有 pandora 一个库（7Board 在 17 版另一个集群，没动）。产品的 `postgresql-pandora.conf` 从没装进 conf.d，这次不整份装（会改连接数、时区等，超出范围），只加 `conf.d/pg-stat-statements.conf` 一行预加载（max 5000、track top），带 30 秒自动回滚脚本重启 `postgresql@18-main`：09:23:31 重启、3 秒起来；扩展建在单独的 `monitoring` schema（不进 public，部署收权脚本不碰它）。重启窗口应用日志 1 条 error（重启断连 57P01），之后 readyz 200、订阅拉取照常 200。撤销办法写在 STATUS。
- 11-14 用户「Push」：1e8a3f50、52bcccb0 推到 GitHub（推前两遍 gitleaks 过）。
- 11-14 用户「好」（照推荐）：在真站后台「巡检明细」确认了「服务器长时间离线」（09:30 CET，确认到 2 台：日本zou1、zou2；审计 `integrity.acked` 一条，操作者 admin）；库里 `acked_count` 2、样例两台。另两项（`subscription_no_serving_node` 6、`plan_name_traffic_mismatch` 5）没确认，仍在「要处理」，等用户定。这两台恢复心跳后巡检回到 0，确认自动清掉；期间别的服务器掉线会冒出新样例、照常报。后台前缀临时文件用完已删。
## 2026-11-14 网关历史来源汇总与未关联筛选（用户「做推荐」）
- 目标/范围：只读扩展现有归档API和页面，增加全档来源四类、关联/未关联记录与去重账号计数；未关联筛选按现有user_id与source_quality派生。没有数据迁移、没有重新导入或激活旧封禁，不动实时风控、SubSieve、其他机场。
- 口径：记录了IP不代表真实来源已核实；回环不等于匿名原因。既有数据没保存缺凭据/旧编号/用户消失等原因，不能补造；只提供未关联×来源分类，已关联回环不能混进匿名筛选。汇总不随筛选/空结果/翻页改变；只读整表一次聚合，不解封全表证据。
- 验收/停止条件：真PG覆盖四来源、关联回环隔离、计数/去重账号、非法筛选、全档汇总不受分页/空筛选影响；handler DTO、mock/schema、前端check、浏览器筛选/空结果/双尺寸，通过即停止扩展。先前Go命令未设测试DSN，跳过不计通过；补真库后才提交发布。已提交本地main 599ad095c并发布生产：二进制370af1b77ae948c3…、库仍155，无迁移；正式构建前端逐文件一致、Go/web/迁移门禁通过。
- 本地验证：一次性PG相关8个有测试包通过（含汇总/筛选新用例），前端check 214文件2476用例与双端构建通过；2项变异（漏掉user_id为空、账号去重改普通count）均被新测试杀死、恢复后绿。ego task91实点筛选、空结果全档汇总不变、1280/375无横向溢出；本批截图超时未产出。生产只读聚合实测约44ms，记录总27438、未关联5425、去重账号747；不加缓存/索引。生产分类：recorded24446、loopback129、private0、unknown2863；未关联按all5425/loopback46/private0/unknown2690/identity_unknown2689。真实订阅8次200；真站筛选、空结果汇总和1280/375无溢出通过；截图仍未产出。静态检查QF1003要求switch已按原逻辑改写，最终lint 0 issues；deadcode首次离线查询失败、联网超时，最后使用本机缓存提供同版模块通过，无未忽略死代码。截图超时但DOM尺寸与交互均已核对。汇总里linked为记录数，accounts为去重账号数，避免混称。

## 2026-11-14 关联溯源补齐（用户「补齐关联溯源」）
- 目标：历史页IP可进IP画像，账号可进账号画像；两类画像都展示网关历史轻量引用，回环IP不提供真实访客溯源入口。纯真库只补归属单位/geo展示，不还原真实IP、不参与判定。
- 实现：security repo按IP/账号批量取最多100条引用（不解封证据），service画像返回`gateway_history`，handler/front schema同步；ProfileDrawer增加历史卡片和账号跳转，历史行的真实IP增加IP画像链接。历史案件/快照保持归档证据，不强绑当前案件。
- 验证：真PG相关security/identity/app包与前端check通过；2项原有链接/统计变异门禁已在本批前通过。生产纯真库25767149 bytes、启动无缺失/失败告警；真实历史样本IP画像返回纯真单位与geo、18个当前账号，账号画像返回gateway_history；数据库155、归档27438/唯一27438/去重账号747、真实订阅8次200，部署`477518ea3`/二进制`f10ff847…`，无迁移。自动回滚保险已取消。
- 真实点击复核补齐：Ego接管用户当前标签后登录生产后台；历史页首条真实IP203.0.113.125同时出现账号/IP回链；点击IP打开画像，看到纯真归属「中国–台湾–台中市 中华电信」、geo、当前账号和「七七云网关历史」卡片；滚动点击IP画像首个账号后打开账号画像，看到「七七云网关历史」卡片。此前失败只是空间回收/不可见元素/选择器多匹配，均未代表业务失败。未推送，不改其他机场/节点/nginx。

## 2026-11-14 七七云安全历史迁入与来源修补（用户已授权执行）
- 目标：将仅七七云的网关请求、告警、案件与快照、历史判定证据放入 Pandora 安全中心可查询的「网关历史」，按原始时间和来源保留、可按账号关联；迁入幂等、可单独回滚，不作为实时判定或自动封禁输入。
- 边界：SubSieve 与其他七机场保持运行；不删源数据，不迁入明文令牌，不重复入账订单/用量，不照搬旧名单生效，不伪造公网来源。11 个旧案件按快照邮箱唯一映射；当前 2092 账号均可按邮箱/凭据对上；找不到或冲突的记录保留匿名历史，不按旧整数编号猜人。
- 回环：现有 guard_events 107 条中 63 条历史回环；网关七七云 24575 条请求中 129 条回环。保留原值与不可靠标记，避免把本机代理当真实访客来源；运维仍只认 Ops 标记，不按回环放行。
- 验收：一次性库迁移往返、历史导入 dry-run/重复幂等/坏记录拒绝、权限与账号映射、来源标签与过滤、前端 schema/构建/真浏览器；生产导入前备份、发布与导入分别验收。历史订单/流量镜像只留源库，优化建议只列本次有证据的缺口。
- 已上线实现（本地 main 8818063bb，生产库155）：00155 新归档表（证据加密、只追加、按批次撤回），本地 CLI `admin gateway-history`（stdin NDJSON、默认 dry-run、每 200 条事务），后台只读 `guard/gateway-history` 与安全/日志/网关历史。回环原值保留并提示、禁事件行一键加名单、来源排行不含回环、行为计算跳过回环、IP 画像拒回环关联账号。彻底删除用户的预览/执行同步清除归档（沿用 guard_records 计数）。
- 已验证：前端完整 check 214 文件/2476 用例、两端构建，Go build/vet/lint 0（最新新增测试与迁移需最终复跑）；上一轮 5 包真 PG 全过；ego 假后端 5197（taskSpace 89）证据展开/IP 筛选、1280 与 375 无横向溢出。遇到的错误已修：SQL 复制经 JS replace 把 $$ 变成 $（改用字面 Edit 修回）、测试没装 httpx.Errors 使非法筛选显示 200、GORM bytea 直接 Scan 切片报错、预览工具误起主目录旧前端。
- 源库已冻结在 `<AT-PANEL>:/root/qiqiyun-history-20261114/source-snapshot.db`，净化脚本在维护者 ops-local/gateway-history-20261114/export.py，输出与 manifest 留服务器 0600。27438 行：request 24575、alert 107、case/snapshot 各 11、case_event 22、verdict 301、rule_hit 2240、token_history 141、daily 30；129 条回环保留。案件按原快照邮箱 11/11 唯一映射；旧判定/线索不使用碰巧相等的新整数编号，缺证据留匿名；订单/流量镜像不迁、源库不删。daily 是 YYYYMMDD（已修导出，范围 10-16 至 11-14），不是 Unix 秒。
- 补验收：三项变异（同编号冲突、回环排行、用户历史清理）均触发断言失败，恢复后真库通过；正式迁移 + configure-app-role 两轮收敛，用 pandora_app 完成 27438 条 dry-run（0 写入）→ apply → 重复全 existing → 批次撤回归零；运行角色无归档 UPDATE/DELETE/TRUNCATE 权限。证据 gateway-runtime.log、gateway-mutations.log。独立旧判定/规则线索全部匿名，只有请求凭据和案件快照支持身份映射。最终门禁：相关 8 个有测试包真库通过，前端 check 214 文件/2476 用例通过，真实嵌入 web 测试和 go vet 通过，固定版本 golangci-lint 0 issues、deadcode 无未忽略项；公开/私有 gitleaks 扫本次 34 个新旧文件均无命中。工具首次因 GOPROXY=off 缺失失败，取固定版本重跑通过。上线阻塞：ego taskSpace 89 已消失（列表仅剩用户空间，未接管或另建），最终长证据截图/真站浏览器未完成；SSH 两次 Connection closed，未继续重试。最后成功只读基线：面板/worker/SubSieve active、网关 enabled，二进制 388a71c1f1394e4b…、库154。未提交、未正式打包、未部署、生产未导入；不能把本地演练当线上完成。
- 发布与导入结果（2026-11-14 13:00 CET）：正式 build.sh 从 main 8818063bb 构建（前端逐文件一致、vet、web、迁移6项PASS/0SKIP），二进制522fcbfd4a4f59a6d76eac285375311eedd5b5af530d2c568e1d8a61d603b551；deploy.sh 先dry-run、核旧388a71c1f1394e4b，升级备份223335581字节 `/var/backups/pandora/pre-upgrade-20261114-130039.dump`，迁移155、grants、起服/30秒日志通过。safe-change保险15分钟，真实验收后已commit取消。仅同步configure-app-role.sql，其余10个运维文件漂移只报未换；不改nginx、节点、其他机场。
- 生产导入：固定批次 `82e9b2b1-77cc-462e-9ebd-33eb602c55f9`，运行角色pandora_app，manifest校验→dry-run新增27438/已存在0→apply新增27438→重复新增0/已存在27438；SQL总数/唯一来源编号均27438、批次1。九类数量与源清单一致；回环129（127.0.0.1为128，另一回环1）、未记IP2863、其余recorded24446。旧判定301与线索2240均匿名，不按整数编号认人。源库保留，不迁profile_events、订单/流量/重置镜像，不激活旧名单。
- 真实业务：四入口×Clash/sing-box UA共8次200，64235/48454字节与改前相同；归档接口总数、九类筛选、回环标签、回环IP画像422均通过。首次检查并发读到导入中间7800行而失败，第二次误把单IP预期写129（实为128）而失败，修正私有验收断言后全通过；旧rs-run.sh末尾rm掩盖失败退出码，本轮最终用Node包装保留远端退出码。真站ego task90已登录，展开、回环筛选、1280/375均0横向溢出；真站截图超时未产出，本机mock双尺寸截图已产出。用户尚未亲自确认；未推送。
- 回滚：归档仅本机CLI `admin gateway-history --rollback-batch <本批UUID>`（运行环境沿用安装器pandora_cli no），保留审计/不动源库；程序上一版 `/opt/pandora/bin/pandora.prev` =388a71c1…（库154）。若整体回退，先备份已导入归档再按正式迁移Down回154并恢复旧运行权限脚本，不能直接用旧grants脚本对155收敛。自动保险已取消，不能再把它当仍在兜底。证据在维护者受控AppData/Local/Temp/rs9/gateway-{deploy,production-dryrun,production-apply,production-repeat,final-business-fixed,production-browser}.log；发布包ops-local/pandora-8818063b。

- 11-14 七七云脱离 SubSieve（用户纠正「subsieve还是正常运行只是和七七云断开」）：只改现场配置，无产品发版或迁移。七七云旧网关长链、短链和通用别名直达 Pandora，旧站兼容入口保留客户端别名处理；SubSieve 移除七七云配置，停止其 Pandora 专用 feed，其他七机场配置及 14 处订阅 location 与改前一致。网关仍 active/enabled，同步来源 8→7。验收：测试账号公网新链、旧长链、短链、别名 × Clash/sing-box UA 共 8 次 200（两类正文分别 64235/48454 字节）；其他机场用无效令牌仍由网关返回 403，不是误加的 nginx 404；其他机场有效订阅未逐一实测；Pandora 切换后 error 0。操作失误：曾误停网关、误给其他机场返回 404，已撤销；曾遗留循环脚本，已终止。私有备份与回滚在 `<AT-PANEL>:/root/qiqiyun-detach-20261114/`（baseline-0/1/2 与 rollback.sh）；不删历史数据、凭据和节点，不推送。
- 11-14 用户「Confirm both」：真站后台又确认了 `subscription_no_serving_node`（6 份，样例只存得下 5 个）与 `plan_name_traffic_mismatch`（5 个套餐），09:32 CET，审计 `integrity.acked` 各一条；仪表盘「要处理」变成「没有待处理的事」。三项都是已确认：违例变多、冒出新样例或回到 0 才会重新提醒。已知局限：没有可服务节点那项违例 6 份、样例只记新的 5 份，最老那份换掉时比不出来，新增一份照常会报（数变多）。后台前缀临时文件用完已删。
