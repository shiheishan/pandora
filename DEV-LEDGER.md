# Pandora 开发账本

> 2026-11-12 起的新账本（阶段 1 拆账本）。只记结论：目标、做成了什么、用户的决定、线上版本、回滚件、未验证项、下一步。命令输出、测量原始数据放 PR 说明或 `ops-local/runs/`。
> - **线上现在是什么**：看仓库根 `STATUS.md`（每次发布覆盖）。本账本只按时间追加。
> - **11-12 之前的全部历史**原样在 `ledger/archive/DEV-LEDGER-until-2026-11-12.md`，内容没改。旧节号（V-15、V-26、V-71、V-79、V-84、DEF-803 等）、「目标 2」「顶部怎么发版」这类旧引用，都去归档里按标题搜。
> - 线上机器只写别名 `<AT-PANEL>`；仓库公开，不写 IP、域名、后台前缀、密钥。
> - 写法：一条一个标题（日期 + 事 + 用户原话），下面 3–6 个要点；推测标「推测」，没验证标「未验证」。

---

## 2026-11-14 Fless / Fraw 优先完整落地（用户「先把 fless fraw 完全开发完毕落地」，确认 Fraw「对，就是它」）

- 方向调整：先完成 Fless、Fraw，原 Windows/HY3 优先顺序暂缓。Fraw 明确对应历史提交 `1c12e10d2`《三协议开发手册》第三篇 WebRTC 音视频隧道，产品独立标识为 `fraw`；之前「Fraw 无已核实来源」被本条取代，不代表 wire 已冻结或实现已完成。
- Fless 沿用历史已确认目标（设计 `d9cc19377`、下行补充 `e5e230c29`）：443 + REALITY、收编 Wless 的 ftps/webdav/direct、AnyTLS/UoT、standard/asymmetric、上下行独立票据、下行迁移、可选首包分写。先贯通基础路径是实施顺序，不得将其当全功能完成。
- Fraw 目标保留 ICE/DTLS、DataChannel 与 SRTP 媒体承载、认证信令及预共享 ICE 设计、TCP/UDP 和可配置整形。复用成熟 WebRTC 栈，不自写密码协议；旧文档的 QoS/不可识别保证、207 隧道升级、HMAC/HKDF 混称、只换 socket 即无损迁移等表述需按实际机制纠正，不作为完成判据。
- 现状：统一核心前两批已本地提交 `86a794215` / `f8d9ea50f`，后者含官方 Mihomo 六组各三轮互通；Fless/Fraw 尚未在本分支实现，面板继续预留。下一步冻结工程方案，再按双端、面板、真实互通和资源门禁逐项实施。
- 边界：本次确认是命名与开发顺序，不自动授权线上部署、推送、并 main、UA/订阅上线、TUN 或覆盖正式客户端。回滚本轮文档可单独撤回；没有新增运行时行为。

## 2026-11-14 两协议执行首批（用户「开始做开发计划执行直到完成目标」，开发中未提交）

- 已新增 Fless 三种 carrier 编解码、真实 AnyTLS 客户端会话、子流内逐目标确认和方向 FIN、standard 出站与开发中 NativeCore 入站。保留原 AnyTLS 帧语义，不改普通 AnyTLS 的关闭规则；WebDAV 路径使用能力发现 + 合法 CONNECT，不把 207 当升级。尚未接默认服务端注册表、统一 CLI 或面板 stable，不代表完整落地。
- 已验证：Go1.26.10 原生 REALITY TCP 正负例/半关闭/取消3轮、Fless共享层和真实AnyTLS会话3轮、原 HY3出站3轮、Linux kernel vet通过。首次真实集成三carrier的TCP通过、UDP因误拒UoT内部端口0而失败；分离内部UoT入口与普通目标校验后，Linux隔离真实TCP/UDP/计量/删用户及分层3轮通过。仅本机编译制品、测试机回环运行，没有改变在跑的服务。
- Fraw 固定 Pion WebRTC v4.2.26，MIT，核对官方证书验证公告修复范围；本机直连下载超时后，经现有本地代理下载成功。错指纹负例曾因failed/closed终态竞态失败；核对源码后改为记录同步DTLS认证失败事件，不读关闭后的终态，标准DataChannel/RTP、网络拒绝及错指纹拒绝共3项各10轮通过，未关闭证书验证。RTP负载只是虚构传输探针，不是可解码媒体。
- 尚未验证/完成：Fless配置严格类型/资源收敛及安全回归、非对称/票据/迁移、Fraw认证信令/预共享/媒体、CLI导入/面板闭环、独立端/真实Mihomo/长期资源门禁。下一步先补首批缺口；未推送、合main、部署、改UA或启TUN。

## 2026-11-14 两协议执行续作恢复点（开发中，未提交）

- Fless standard 三carrier双端真实TCP/UDP/计量/撤销已有Linux三轮通过；共享层与双端各三轮race通过（后续提取公共帧/UoT桥后需再验）。补AnyTLS认证/目标写取消、可选256子流上限与10秒目标头期限，普通AnyTLS缺省不变；相关回归3轮及Linux lint 0 issues。数据帧与包长守卫已提取 `internal/streamframe`，服务端共用UoT桥 `kernel/stream_uot.go`，避免两协议复制。
- Fraw新增动态HTTPS挑战认证信令（绑定身份/SDP、一次性30秒挑战、容量1024、在途32）、显式注入Pion网络和本地/远端候选过滤、64通道限额、取消名额回收与关闭等待；真实TLS信令→3条通道小缓冲读大消息、真实目标TCP/FIN/拒绝、重放/非法字段/明文/重定向拒绝已通过；信令/Peer前一版Linux race3轮通过、当时lint0。最新改动还需重跑，不泛化为Fraw完整实现。
- Fraw开发中NativeCore入站 `kernel/fraw*.go`：用户ID作信令标识、UUID作秘密，认证凭据摘要绑定到建立会话时快照，复用userSessions/online/计量/限速与DataPlane；真实TCP/UDP64/1200/3000、计量/设备归并/撤销立即断线已在Linux隔离回环各3轮通过，Fless三carrier及分层回归同轮通过。出站 `outbound/fraw.go` 要求Dialer显式实现FrawNetworkProvider，HTTPS证书默认验证或DER pin、候选IP白名单、共享惰性会话；尚未验完整出站链。
- 保持开发边界：Fless/Fraw未进默认服务端注册表、clientcore实际types和面板stable。尚缺非对称/票据/迁移、Fraw媒体/预共享/WebSocket、面板及导入、实际Mihomo/独立端与长期资源门禁。现有新适配器尚只有集成测试装配，不能作为可发布收尾；完成生产装配前不得宣称deadcode门禁通过。
- 工具：Go1.26.10便携Windows；golangci-lint须由Node子进程设Windows PATH为 `C:/Users/AUAS/Tools/go1.26.10/go/bin;C:/Windows/System32`，Git Bash冒号PATH及双反斜杠字符串均未生效。测试制品本机交叉编译，仅在既有授权隔离目录回环nice19执行，不碰在跑服务。没有推送/并main/部署/UA/TUN操作。

## 2026-11-14 两协议基础链路与关闭补强（开发中，未提交）

- 完整Fraw出站→NativeCore（不再只直接调用Peer）经实际HTTPS叶证书钉扎、ICE/DTLS、DataChannel，TCP上传FIN后响应、UDP64/1200/3000、计量/设备归并/撤销断线，Linux隔离回环各3轮通过；Fless三carrier与分层同轮通过。此版本验收不含后续新增关闭修复。
- Fraw只在ICE/DTLS实际连接后发布共享会话，未协商Peer15秒关闭；配置拒绝空查询、空/零/越界端口。新增默认不可信证书/错误pin不发送认证请求、单等待者取消不取消共享握手、Close打断信令及等待者、真实15秒回收负例，专项3轮通过。
- Fless并发Close提前返回、AnyTLS清理任务Close后仍睡30秒，均以失败负例复现；增加共享关闭完成通知及可取消ticker，修后共享两协议/AnyTLS全子包3轮通过。当前Linux lint0，最新内核/出站race制品已编译，尚待运行；Windows出站全包因既有sendmsg用例不支持失败，不能记为全包通过。
- Pion直接import对应依赖改为direct声明，版本未变。未完成项不变：非对称/票据/迁移、WebSocket/预共享/媒体、统一核心/面板接线及完整互通资源门禁；协议继续reserved。没有提交、推送、合main或部署。

## 2026-11-14 WebSocket信令与用户凭据补强（开发中）

- 新增WSS `/signal`，复用HTTPS挑战、身份/SDP证明、凭据快照和完整SDP交换，32在途/128KiB/15秒；显式signaling选择、不自动回退，不声称trickle ICE。正常认证、错口令、非法/超长首帧、跨来源及重定向拒绝3轮通过，最新相关lint0。两条旧HTTPS负例原先未设Content-Type只到入口拒绝，已补正确头并重验，不能继续沿用旧测试的深层覆盖说法。
- Fless换凭据负例在Linux确实失败：旧凭据还留在表内、旧会话未关闭。已按用户ID替换旧凭据、拒绝重复/跨用户凭据归属、串行发布与撤销；Fraw用户发布与撤销也串行化并拒绝重复ID。增加真实三carrier换凭据→旧会话断线→新凭据往返→删用户断线测试，最新v8制品尚待隔离验收。
- 已完成的阶段版本证据：内核race-v4真实集成3轮、Linux出站全包race1轮通过。后续WebSocket/凭据改动不能沿用v4证据。v5编译失败被组合命令末项成功遮蔽，输出已核实、该制品不可用；之后改用&&和新制品名。公开gitleaks扫描flesswire/frawwire/outbound/kernel/streamframe无泄漏，不代表全部私有规则或最终提交门禁已过。
- v8新证据：内核全部Fless/Fraw专项（含三carrier换凭据恢复、Fraw HTTPS/WSS真实TCP/UDP、凭据/撤销/分层）race3轮通过，frawwire全包race3轮通过。公共帧固定hex Golden发送/逐字节读取及出站专项3轮通过。之后补父ctx取消监听、WSS处理者Close等待及目标拒绝→OnConnError，v10回收负例尚待运行，不外推v8结论。当前相关lint0、773个非豁免Go文件≤800行、AnyTLS公开秘密扫描无泄漏；Windows/Linux客户端构建通过且生产依赖未引kernel/node/certs/upgrade或第三方内核，不代表CLI已公开新协议。
- v12基础阶段收尾：内核专项race三轮通过（父ctx取消监听/握手、等待首帧WSS关闭、目标拒绝真到OnConnError、Close后会话/设备清零），普通AnyTLS独立sing-anytls客户端plain/TLS/大写入/SYNACK/UoT三轮通过；既有统一核心/导入/CLI回归通过。v10上传未完成即执行报Text file busy，没有把它当测试失败；后续串行构建上传执行，v11两端SHA256一致。
- 完整目标仍未完成，默认服务端/统一核心/面板继续不宣称两协议就绪；没有提交、推送或线上变更。

## 2026-11-14 Fless非对称逻辑流（开发中，未提交）

- 新增版本化114字节方向票据，绑定作用域/用户/会话/方向/代次/时间/nonce，HKDF-SHA256派生方向密钥、HMAC认证；Node标准密码库独立固定向量、逐字节篡改/时效/跨服务负例通过。原子配对与重放、每用户16/全局256会话、8192项重放/结束记号，准入失败不换旧路径；未接业务前不把随机ID当授权。
- 新增有界下行回放（每会话1MiB/256记录、owner32MiB）、offset/ACK/FIN/FINACK与接收去重。全双工负例抓到ACK排在上行数据后互锁，已改下行反向独立ACK；Relay返回立即Close截断缓存响应，已加FIN确认与EOF终态保留。非法帧误判断路、过期写截止漏检、已取消迁移拆旧路都有先红后绿证据。
- 逻辑流真实TCP目标2MiB迁移保持一次目标连接、票据握手双路径连续三次迁移、撤销/取消/失败回收，局部三轮通过；含FINACK方向race-v4及含会话管理器双端race-v5均Linux三轮通过，相关lint0。上述不是REALITY/AnyTLS/NativeCore非对称完整证据。
- 最新已接开发中入站/出站：显式topology/scope/user_id/独立downlink安全参数、票据与内层AnyTLS用户ID一致性、撤销关闭逻辑owner；摘要核验后的v2内核race三carrier×standard/asymmetric真实TCP/UDP关联迁移/换凭据/撤销/身份拒绝三轮通过。v3摘要核验后内核race3轮通过：三carrier真实TCP 2MiB下载中途迁移且目标不重建、UDP原关联继续往返。无流量下行断开进入恢复窗口、30秒到期回收的生产sweep负例局部3轮通过。当前单owner入口，不宣称跨进程/跨机转发已完成；面板、CLI仍不公开新协议。未提交、推送、合main或部署。

## 2026-11-14 Fless迁移取消与持续传输补强（开发中，未提交）

- 排队迁移原用普通mutex，已复现等待期间无法响应请求取消；改为可取消的单令牌准入，排队、旧读者退出和新路径协商共用15秒总期限。排队取消不拆旧路径，进入换路后的不确定失败仍终止逻辑会话，不重拨目标。
- Go1.26.10 Fless共享包全包3轮通过，Linux race-v6摘要核验后全包3轮通过，包含4MiB双向持续流八次迁移、八路并发迁移、请求取消/排队截止/会话关闭、无流量下行恢复窗口回收；相关vet及lint0。随后race-v7摘要核验后三轮通过，新增逐字节切断帧头/负载后从已消费offset恢复，以及逻辑读者阻塞时迁移取消/回收；该取消用例曾因要求特定net.ErrClosed失败，核实pipe关闭约定后允许io.ErrClosedPipe，未改生产关闭行为。持续迁移最初的测试处理者未做CloseWrite导致截断，修正夹具后通过，未将该夹具问题冒充生产修复。
- 真实REALITY/AnyTLS/NativeCore链路新增连续下载四次迁移测试；摘要核验后的内核race-v4三轮通过，覆盖三carrier×standard/asymmetric，下载逐字节一致、目标只连一次、原UDP关联继续往返及凭据撤销。跨进程/跨机、首包分写、Fraw预共享/媒体、核心/面板与最终资源门仍未完成。不提交、不推送、不合main、不部署。

## 2026-11-14 Fless同owner多入口（开发中，未提交）

- 非对称适配器新增additional_listeners（最多3个附加独立IP，产品端口仍443）；各入口独立REALITY密钥、SNI、short-id与carrier，共用用户表、owner、预算及计量；任一监听失败清理已开入口，关闭等待全部入口。跨进程/跨机仍未实现，不用同scope冒充共享状态。
- 真实双入口不同安全参数/carrier的TCP/UDP/迁移/撤销，Linux race-v1三轮通过。空值负例复现carrier/xver的null被JSON解码为零值后错误接受，修为逐项严格解码、拒任意层null；映射IP先Unmap再判通配/组播/重复。最新race-v3摘要核验后三轮通过，含20次多入口启动关闭与一次不完整装配失败清理；相关vet/lint0、独立运行既有行数守卫通过。Windows全主包因既有syscall限制无法编译，未记为全包通过。
- 同用户16个独立客户端池/owner会话的真实双入口迁移、16个目标连接不重建、设备归并与精确应用字节计量，摘要核验后的race-v5三轮通过；v4有测试字段/数值类型编译错误，未运行、不可作为通过证据。最新race-v6摘要核验后三轮通过，进一步验证第17个逻辑会话及时拒绝、原16会话继续迁移与精确计量，以及第二入口绑定失败关闭首入口但不影响被占用的原监听。剩余跨机、首包分写、Fraw预共享/媒体、核心/导入/面板、独立Mihomo与长期资源门未完成；未提交、推送、合main或部署。

## 2026-11-14 Fless可选ClientHello分写（开发中，未提交）

- 客户端主路径与downlink分别支持严格布尔fragment，默认关闭；仅把首个完整ClientHello TLS记录按64字节边界分成两次Write，后续不拆、不延时、不改TLS字节或认证。失败不回退、不重拨；不承诺对应TCP分包或规避效果。
- Go1.26.10出站专项三轮通过（字节/次数、非ClientHello拒绝、第二段错误、请求取消、非法开关类型）；内核制品SHA256核验后，fragment-kernel-v1三轮race通过，覆盖三carrier standard关闭与asymmetric双方向开启、16独立会话迁移/精确计量、限额、TCP/UDP、撤销。相关vet/lint0、行数守卫/客户端依赖边界通过。补充两段短写专项三轮通过；fragment-kernel-v2摘要核验后三轮race通过，上/下行错公钥、short-id、SNI均无法到达业务目标。既有clientcore/clientinput/CLI/jsoncheck回归和Windows/Linux客户端build通过；不代表统一核心已公开两协议。
- 尚缺跨进程/跨机owner受信链、长期资源及独立Mihomo、Fraw预共享/媒体、统一核心/导入/面板；协议继续开发中，不称完整落地。没有提交、推送、合main或线上操作。

## 2026-11-14 Fless受信owner转交链（开发中，未提交）

- 新增entry/owner内部角色：入口独立REALITY/carrier，方向流经专用TLS1.3 mTLS、CA链+叶摘要白名单、ALPN及scope绑定转交同一个owner；入口不拥有第二张配对表、不拨业务目标，用户授权/撤销/应用计量仍由owner负责。内部来源只取入口观察的socket，固定有界前言传递，专用PKI不复用面板节点身份。
- 空闲TLS关闭会等不读对端的close_notify，已负例复现并改为先关物理socket；这不代表逻辑FIN。共享层全包3轮、Linux relay-race-v1摘要核验后三轮通过，含认证/错CA/错pin/错主机名/错scope/畸形前言/取消及迁移收尾；相关vet/lint0。
- NativeCore正常启动已装配两角色，证书读取与内部监听失败整体回收；内部TCP端口进现有进程级占用表。relay-kernel-v3摘要核验后三轮race通过（3carrier×standard/同owner双入口/mTLS转交入口，16独立会话迁移/精确计量、第17拒绝、TCP/UDP及撤销、启动失败清理、既有端口回归）。随后新增owner独立子进程回归，测试PKI只经stdin传递；本机三轮及摘要核验后的Linux relay-process-race-v1全包三轮通过，16会话并发迁移、字节一致、处理者只启动16次，结束后会话和回放预算归零。这证明独立进程，不是跨机器验收。
- 内部端口冲突明确返回实际内部端口的PortInUseError，不被外层误报443；relay-kernel-v4摘要核验后三轮race通过。完整NativeCore双进程三carrier、16个目标连接迁移不重建、owner精确计量及入口零计量，native-process-v1摘要核验后三轮race通过。双进程UDP64/1200/3000原关联迁移、owner撤销立即断线与分用户计量，native-process-v2摘要核验后三轮race通过；入口没有用户计量与在线设备，owner关闭后两用户会话/设备清零。
- 强化中继安全负例：发送完整方向请求并断言服务端主动拒绝，不用客户端超时关闭冒充拒绝；relay-process-race-v2摘要核验后共享层全包三轮race通过。
- 行数守卫/公开规则秘密扫描通过。仍缺跨机与长期资源、Fraw预共享/媒体、核心/导入/面板/独立Mihomo；面板内部端口保存门禁与能力投放待接，不转stable。未提交、推送、合main或部署。

## 2026-11-14 Fraw预共享完整参数与Peer（开发中，未提交）

- 固定Pion ORTC探针以序列化ICE候选/凭据、显式ICE与DTLS互补角色、证书指纹、SCTP参数实现无SDP交换DataChannel，正常/错指纹/取消三轮通过；不依赖公共STUN/TURN，不等于订阅分发或完整产品模式已接。
- 新增逐用户/作用域/会话/角色/最多5分钟有效期的认证参数描述与PreparePreshared/Start，候选需显式宿主地址策略，复用Peer的通道边界/64名额/关闭/请求处理。null解成零值后绕过规范化MAC的负例已复现，解码前拒任意层null；已取消Start消耗资格的负例已修，进入建链后的失败仍关闭、不重试。
- 真实Peer子流、一次建链、八路并发仅一次成功、正确MAC错DTLS指纹拒绝、身份配对、取消/关闭/到期及严格描述专项三轮通过；Pion建链前GetCapabilities返回0，改发布实际配置的16384接收上限。相关vet/lint0、行数/公开秘密扫描通过。最新Linux preshared-race-v2制品摘要核验后全包三轮race通过，含动态HTTPS/WSS原有回归；不沿用修复前v1制品。
- 新增PresharedRegistry准备表（记录1024、活动128、每用户4），原子消费scope/session，撤销/改凭据关闭准备或活动Peer，结束ID留到描述失效。查凭据期间撤销被旧准备请求越过已负例复现，常数空间撤销纪元修复后专项三轮通过。并发准备/到期清理/关闭中断专项三轮通过；含纪元但不含这批新测试的registry-race-v1仅已构建、未运行，不作为通过证据；registry-race-v2摘要核验后Linux全包race三轮通过，包含动态信令/Peer原有回归。
- 结束记录保留整个Peer/取消函数/凭据摘要的负例已复现，改为结束时清掉引用、仅保留失效记号，整体Close清空记录；准备表专项三轮通过，最新registry-race-v3制品SHA256为996d23892941c78a83b0fab3fdd88ef14080afd26f0922b51a565eda0a51a677，远端摘要核验后Linux全包race三轮PASS，包含该修复；不包含随后新增的独立MAC向量。
- 独立预共享MAC向量已由Node标准crypto计算、Go核对，向量及准备表/Peer专项三轮通过。首次失败原因是Node把Pion实际数字枚举protocol=1、DTLS role=2误写字符串；修的是独立夹具，不改认证算法。公开生成器/完整输入/hex输出已登记vectors文档；单例不等于整体wire冻结。
- 补准备表总活动128个真实Peer、1024条结束记录准入及候选收集中请求取消/撤销/关闭，专项三轮通过。Peer满额/关闭仍先构造DataChannel、Close未等待构造两处均先红后绿：构造前占名额，opening与入站共享64上限，Close等待在途Open；Peer/预共享专项三轮、64并发准入专项三轮及vet/lint0通过，Linux admission-race-v2摘要核验后全包race三轮PASS（SHA256 1615ccc2dadd2414715aeab0186cf9ad22f7d8edd5d61e0655765e4ee69e0df5），含最新独立向量与并发构造测试；真实Fraw HTTPS/WSS/直接Peer TCP/UDP、目标拒绝/撤销与生命周期Linux kernel-v1 race三轮通过；Linux出站全包race三轮通过。Windows统一核心/导入/CLI/公共帧及Fraw出站三轮通过，但outbound全包的TestGuardedUDPBatchDropsPrivateDestinations因sendmsg未在Windows实现失败，未改无关代码，不能记Windows全包通过。Pion Detach移除对象列表，但未detach历史/ID长期成本仍未验，不称已全面有界。
- 出站/NativeCore/分发接线未完成；不将探针/Peer/准备表当预共享完整落地。媒体、整形、核心/面板、独立端和长期资源仍未完成，未提交/推送/部署。

## 2026-11-14 Fless/Fraw统一客户端入口（开发中，未提交）

- clientcore config v1已接Fless standard/asymmetric三carrier与Fraw动态HTTPS/WSS DataChannel；预检复用出站同一解析器，先验全部节点再绑定。types/features只公布已实现模式，不含Fraw预共享/媒体/stable，面板仍reserved。clientinput已加入显式Pandora version/settings扩展：Fless/Fraw各自强类型转换后输出中立JSON，HY3原字段与口令字节保持不变；导入/核心/CLI三轮通过，protocol-import-kernel-v1摘要核验后Linux三轮race通过，含Fless三carrier×两导入格式、Fraw HTTPS/WSS导入、原standard/asymmetric/relay/撤销与分层回归（SHA256 4dae83b770f52e6464d1489b89bce84d3432c02d05fdf35b2d60f14b31bc7267）；不是外部Mihomo进程。
- CLI显式装配仅用户态WebRTC网络，嵌入宿主仍须提供完整网络能力，缺失拒绝，不声称Android protect/TUN绕行。核心/CLI预检三轮通过，Windows/Linux客户端构建和实际--version已验。
- 新增认证SOCKS5→统一核心→NativeCore集成：v1因测试接口类型编译失败，修正后v2仅构建未运行；v3三轮复现两协议UDP关联都被拒绝，TCP已走通。根因是核心创建UDP关联时没有初始目标，协议却要求非零目标。共用UDPAssociationDestination规范化空/unspecified:0为0.0.0.0:0，只对多目标关联生效，TCP及UoT IsConnect仍需非零目标，每包路由校验不变；v4已确认UDP关联/真实数据可用，但测试夹具沿用的SOCKS封装把报头计入WriteTo长度、不监听控制TCP关闭，导致Fraw长度断言与撤销断线断言失败；改夹具为有界负载计数、由控制TCP关闭UDP并等待收尾，v5制品摘要核验后五组链路各三轮race PASS：Fless三carrier与Fraw HTTPS/WSS，真实TCP半关闭、UDP64/1200/3000、目标拒绝、计量/设备归并和撤销主动断线；SHA256 a066584e9321dc9f5402c770588d49361e59b447ca7521edfc6281b9e72e8d0e。不代替外部Mihomo/跨机器验收。
- 最新共享层/核心/CLI普通回归通过，相关lint0；独立Mihomo验收复用既有实际进程/测速/FIN/UDP/错误凭据/pin/退出不绕行断言，新加Fraw HTTPS/WSS及两种CLI导入模式，带interop_mihomo标签lint0；fraw-mihomo-kernel-v1摘要核验后四模式各三轮race PASS，含真实测速/TCP FIN/UDP64、1200、3000/错凭据和pin/退出不绕行及选择不变。客户端制品SHA256 871fee030fd27a6a9b581e149f0a40b87e2c8900fb8b2cd06528cec881b308e8，测试制品SHA256 7379e580ffa29e58921d3223d202e1834b97f8dd088b0e5f32827088f6dab048；clientcore全包Linux race三轮PASS（制品SHA256 33a7dd83cd5e5d5adbbcaca5140c4b6b3c75c43f367b739bd32294f7d1019a04）；共用夹具的HY3六模式回归首次因Git Bash转换远端环境变量路径而在制品校验处失败，未执行业务用例，禁用路径转换后六模式各三轮race PASS，未修改HY3生产协议行为。测试机443被既有服务占用，不停服务/不抢端口，Fless独立进程验收仍未做；Fraw使用回环随机端口，不改变生产配置规则。预共享分发、媒体、面板与长期资源仍未完成，未提交/推送/合并/部署。

## 2026-11-14 新客户端入口严格校验补强（开发中，未提交）

- 直接中立配置仍能用显式null落入Fless默认carrier/short-id/topology或Fraw默认信令/信任设置，已由负例复现；新增可选jsoncheck.ObjectNoNull供两协议及新扩展导入共用，不改变Object及HY3原有契约。
- Fraw候选先Unmap再检查通配/组播/链路本地与去重，映射通配与映射重复负例先红后绿；候选白名单依旧必须显式提供，不放宽远端网络策略。
- jsoncheck/导入/核心/CLI与两协议出站专项三轮通过，带interop_mihomo标签lint0、Linux受影响包vet与Windows/Linux客户端构建通过。最新protocol-validation-kernel-v1与客户端制品分别核验SHA256 3bbf161e0c833f92dd838a96044111a4e0ac97dbe1eed48bd20e6d85ec42d3b6 / 766a4ae53fcc18392617140dcc57809811f2edd30b9748a07e65d39046517909 后，Fless真实链路（含两格式导入/非对称/转交）、Fraw真实链路、Fraw独立Mihomo四模式及分层均三轮race PASS。此为严格校验修改后的证据；最新Linux节点端生产构建也通过（Go1.26.10）。预共享宿主分发/媒体/面板/跨机器与长期资源仍未完成。

## 2026-11-15 Fraw预共享宿主接线（开发中，未提交）

- 预共享宿主薄适配已拆入kernel/fraw_preshared.go：准备对象纳入与动态Peer共用128名额；Start在任何网络握手前验证/消费描述并登记用户会话，复用设备/计量/撤销；处理器只允许预共享启动前单次绑定，registry指针锁内快照，关闭等待在途请求。已修测试残留io.EOF与拆文件漏time导入两次编译失败。共享层全包普通三轮通过；kernel-v2（SHA256 884dbaf4144327d0438c929ccfe443f832b7ec717057e72ce4f4b555c5fb4f2f）远端摘要核验后，真实预共享TCP FIN/UDP64、1200、3000/计量/设备/重放/撤销及动态全部模式、scope拒绝/关闭、WSS父取消/分层三轮Linux race PASS。随后接入开发中HTTPS短期可信分发challenge→prepare→start→watch，凭据快照/完整描述/防重放/篡改/候选筛选及撤销主动关闭均有回归；kernel-v9（SHA256 64076d34fc93a67f85eac08216ccab9b4dade5425f0c8ea92581017f32d07a3f）远端摘要核验后三轮Linux race PASS。它不是离线长期订阅或零信令；媒体/面板/独立预共享对端/长期资源仍未完成，不能宣布产品闭环。
- 当前修稳范围已完成：启动锁平衡、registry指针同步、握手前用户会话登记、关闭等待在途请求、动态/预共享共用活动名额。共享层/客户端/入口和golangci静态检查通过；Windows outbound全包仍因既有sendmsg未实现失败，不能记全绿。阶段1媒体可行性闸门已完成：Pion RTP/RTCP/SRTP 依赖仅提供传输底座，仓库没有真实 codec 编解码实现；现有 webrtc_probe 只做虚构 VP8 payload 字节回环，本机也没有 ffmpeg/GStreamer/Opus/VPX 工具。因此真实可解码媒体记为阻断，不伪造媒体、不把 RTP 回环当支持。Fraw开发中面板草稿schema已补齐 wire_version/mode/signaling/endpoint/user/password/candidate/local-candidate 字段、敏感键和表单说明；schema定向测试通过。NativeCapabilities仍明确排除 reserved fless/fraw。新增Fraw重复启停20次资源回收测试，Linux race制品SHA256 9c63f7760a2437ffbab98a0932531bc0ecc9a2f403776c405edeb5d276dd98af，远端三轮PASS。独立预共享对端、跨机、30分钟长并发、完整FD/heap/RSS闸门仍未完成；不转stable、不提交/推送/合并/部署。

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
- 11-13 HY3 五项能力（用户「hy3 正式上线测试，先做进 pdnd」「做到比 hy2 更先进的新版本，我们自己支持就行」「冲突也帮我解决，先做五项能力」）：分支 `feat/hy3`（从 main `58bcf1b0f`），P0 合并 `5679640b5`（与端口跳跃、自建 Transport 的 5 处冲突已解）+ obfs2 `b0120593f` + fec/mp/portpool `5a993c194` + tcp-fallback（见本分支最新提交）。设计与线格式在 `docs/features/hy3.md`，线格式与参考客户端是公开包 `pdnd/hy3wire`（专属客户端直接 import），验收命令 `cmd/pandora-hy3-probe`。
  - 定的取舍：不新开协议名，仍是 hysteria2；不认 HY3 的客户端（sing-box、mihomo、官方）连同一节点与 HY2 完全一样（端到端用例守着）。例外 obfs2：混淆在握手前没法协商，开了 obfs2 的节点只有专属客户端能连，订阅里一律不给第三方格式下发。
  - 本机数字（WSL，1200 字节一包）：obfs2 封 565ns / 解 548ns，Salamander 302 / 307ns（约每 Gbps 每方向多 2.5% 核），0 分配；FEC 发 49ns、收 38ns / 包。端到端：10% 下行丢包时 FEC 恢复、关掉一条路径 UDP 会话不断、冗余模式每包只交一次、端口池每用户固定子集、UDP 不通时经同端口 TCP 照常、对随机探测与重放握手包一个字节不回。
  - 未验证：没上真实网络与真机（专属客户端还没接 hy3wire）；给专属客户端下发 HY3 参数的订阅格式没定；没合 main、没部署、没推送。
- 11-14 HY3 节点性能闸门（用户「跑性能闸门」）：单机闸门，protocols=hy2,tuic，tools_id 2cfbe62b0b69，基线 58bcf1b0fc02，候选 e680743de93b → 修正后 ad02ef1b818e；结果在主目录 `ops-local/nodegate/hy3-*`。
  - 这台测试机 UDP 丢包、收包缓冲丢包类指标噪声极大（同一个二进制两遍对比也报 +200% 以上），这类指标不作判据。
  - 真退化一项，已修：开 salamander 时每条空闲连接 RSS 19.9 / 20.0 KB（基线两遍）→ 23.1 / 22.9 KB（候选两遍），obfs2 也是 23.9 KB。根因是批量混淆层 `WriteMsgUDP` 的 2KB 随机数栈数组经接口方法 `seal` 传出后逃逸，每发一包多一次 2KB 堆分配。修法：随机数放进池化发送缓冲的尾部（`ad02ef1b8`，回归用例 `TestBatchObfsWriteAllocsMatchRawSocket`，旧代码红、新代码绿）。修后 salamander 19.8–20.0 KB、obfs2 20.9 KB；本机单包发送每次 2.7–3.5µs / 2 次分配 → 1.8–2.7µs / 1 次。
  - 不开混淆：普通 hy2 / tuic 与基线持平（每条空闲连接 19.8 → 19.8 / 20.7 KB，新建速率在阈值内）。HY3 客户端对普通 hy2 客户端：新建 621→677 /s。FEC（k=8）对不开：开销测不出来。obfs2 对 salamander：单流满速 1120 对 1108 Mbps、每 Gbps 核数 0.712 对 0.706，持平。
  - 修正后开混淆时「空闲长连接心跳期 CPU」三遍偏高（6.43 / 6.38 / 6.56% 单核，基线 5.52–5.79%，修正前候选 5.72–5.89%）。用户 11-14「继续查」：闸门加诊断参数 `pdnd_gctrace`（`8474eaa64`，只改 orchestrate / remote.sh，tools_id 不变），基线 / 修正前 / 修正后各跑一遍（hy3-gb / go / gn，同一时段，gn 仍是 7.20 对 gb 5.55%）。查到：
    - 空闲 60 秒窗口里三个版本都 0 次 GC，不是 GC。前 20 秒几乎没流量，之后 1 万条连接的保活包集中到来（600–900 包/秒），这项量的是过渡段，落进窗口的包数各遍不同。
    - 换成每收一包的 CPU：基线 salamander 99–115µs（均 107）、修正前 109–120（均 115）、修正后 121–128（均 125）；obfs2 修正前 113.0、修正后 113.8，持平。每包约 100µs 主要是 1 万条连接的唤醒与 QUIC 定时器，混淆本身约 0.3µs；改动两种混淆共用而 obfs2 不变，代码里没有只属于 salamander 的部分。
    - 结论（推测，布局效应没直接测）：差异来自编译后代码布局与调度噪声，不是修正引入的开销；单测微基准里新代码每包更快、分配更少。
    - 修正前的候选空闲期 RSS 236→267 MB 持续涨（垃圾不回收），修正后与基线都稳在 230–235 MB。
    - 指标已改（用户 11-14「改指标」）：`idle.cpu_pct` 换成 `idle.cpu_us_per_pkt`（窗口 CPU ÷ UDP 收包与 TCP 发段之和，阈值 10% 且至少 1µs）。用今天的运行目录重算，A/A 差 0.1%（17.4 对 17.4µs）。
    - 再验证（交替跑，修正前后都按 `git archive` 编）：修正后 18.6 / 19.7µs，修正前 18.9 / 20.2µs，修正后不高于修正前；两者都随当天时段往上漂。之前看到的差距是跑的先后（修正后那几组排在当天后段）造成的，不是修正带来的开销。闸门 README 加了一句：A/B 尽量交替跑。
  - 环境：测试机 `authorized_keys` 11-13 17:35 被清空（原因未查），11-14 经 Komari 补回公钥；本机到外网 22 端口有过几分钟整体不通，测试机侧的运行不受影响，`gate.sh wait` + `fetch` 可接回。gate.sh 判断预编译制品改用 `-s`（`027675483`），Windows Git Bash 下能复用 WSL 编的制品。
- 11-14 HY3 masque 模式（用户定「挪到 feat/hy3 做」「按方案开写」）：hysteria2 入站新增 `hy3_mode` = turbo（缺省，原 HY3 能力位协商，一行不变）/ masque（只接标准 RFC 9298 CONNECT-UDP）/ auto（都接）。同一 HTTP/3 监听；凭据走 `Proxy-Authorization`（Bearer 或 Basic 口令），查 hy2 同一张用户表，流量、设备、路由走原数据面；认证不过、不合格一律交伪装站。DATAGRAM 只能一个读者，masque 与 hy2 UDP 在连接级互斥。masque / auto 与任何 obfs 互斥（标准客户端不混淆）。代码在 `fork hysteria2/hy3_masque.go`、`hy3wire/masque.go`、`kernel/hysteria2_masque.go`；改动明细见 pdnd-forks 规则。
  - 验证：本机便携 Windows Go 1.26.10（`~/Tools/go1.26.10`，校验和对过官方）跑 hy3wire 与 hysteria2 全包、linux 目标 vet；交叉编译 linux 测试二进制到 bage香港9（11-14 经 Komari 加了 aegis_deploy 公钥，原 authorized_keys 为空、备份 `.bak-hy3test-20261114`；ssh 别名 `hk-bage9`；机上有在跑的 pandora-native，测试 nice 19 只在 `/root/hy3test`）跑 hysteria2 全包与 kernel 的 hy2 / HY3 / MASQUE / 分层用例，全过。往返基准每包 29 次分配（整进程），有无头部余量相同，本实现不额外分配。
  - 未验证：-race（Windows 无 cgo，留给 CI）；行数守卫在 Windows 编不了（改动文件都在 800 行内，service.go 792）；没用第三方标准 MASQUE 客户端实连（测试用 quic-go 的 http3 客户端）；面板 schema 与订阅还没加 `hy3_mode`；没合 main、没部署、没推送。
- 11-14 面板预留协议 hy3 / fless / fraw（用户定「hy3 就是单独一个协议名字 fless fraw 都是」「预留就是做一个空的，后面我们只要更新好 pdnd 就能下发」「面板参数先根据现有的做好站位」）：`protocols.json` 三项 `status: reserved`，不进 `protocols.All` / `Names`（pdnd 能力矩阵、面板 `stableTypes` 不变），另有 `ReservedNames`。面板 `protocol/reserved.go` 给三份 schema 与表单（hy3 = hysteria2 字段 + `hy3_mode`；fless = tcp + REALITY + 承载 ftps/webdav/direct + 非对称下行；fraw = 只有 tcp/udp），宽松校验（键、类型、枚举，hy3 的能力名与 masque/auto 不配 obfs），能存草稿；上线与批量启用 409「这个协议是预留协议，节点端还不支持，暂时不能上线」；订阅一律不出。后台新建 / 编辑下拉列出并标「（预留）」，假后端同口径。
  - 验证：面板 node/protocol、handler 测试过，node/service 交叉编译到 bage香港9 跑过（不含 PG 用例），linux vet 过；前端 typecheck、eslint、knip、vitest 全过。
  - 未验证：浏览器里没点过新建下拉；PG 用例、全仓 lint 留给 CI；fless / fraw 字段是占位，pdnd 实现时按真实参数再改；订阅 `type` 取值没定（客户端会话等能力标记 hy3/1）。没合 main、没推送。
- 11-14 第二批 B 实际互通（用户「好」后继续）：在既有授权测试目录下载官方 Mihomo v1.19.33 Linux，与 GitHub Release digest 核对压缩包 SHA-256 `132f6f3edf9a65e62f04853aed3358472e0b2b7666daa8419edfa2ddf5bb6323`，解压二进制 SHA-256 `09c2cb429cf45fb56884ceb91a0e5b17cc8b2c866c07811bcf75dfb59fef7662`。本地 Go1.26.10 交叉编译测试，远端仅运行；双独立进程到真实 NativeCore 与 TCP/UDP 目标，全部只听回环。
  - 验收：turbo/FEC/obfs2/显式TCP fallback/Mihomo扩展实际CLI导入/sing-box扩展实际CLI导入共6组，各3轮，18/18 PASS。每组含认证就绪、真实测速与DIRECT对照、上传FIN后响应、UDP64/1200/3000字节、错凭据/pin、核心退出无目标数据/测速失败/手动选择不变。三轮后测试核心进程残留0。核心/导入/CLI回归PASS；含interop_mihomo tag的Linux lint 0 issues、vet及kernel gitleaks通过。
  - 前两次验收失败来自测试判据：Mihomo官方SOCKS入站先回本地成功再拨上游，不能以本地握手成功判绕行；固定版本有5秒拨号重试，不应凭空要求3秒结束。已核对官方源码，改为实际数据和测速验证、8秒读截止，没有修改Mihomo或削弱pandora-core confirmed dial。下文旧B下载阻断已解除。边界：只证明Linux隔离互通，不证明Windows/Android宿主、TUN、外网性能或全面第三方版本兼容；Xray仍无映射。未提交、推送、合main或部署，未动正式客户端/Clash/线上节点。
- 11-14 首批收尾状态更正：规范、统一核心和可靠性补强已合为本地提交 `86a794215`，未推送/合 main/部署；下列历史「未提交」与「原型保持不动」是当时状态，当前旧 hy3core 原型已删除。
- 11-14 第二批 A（已批准详细执行计划）：CLI 增加 `--check --config`，与启动共用含协议 settings 的无网络预检；版本 features 来源于实际协议能力常量；启动与运行输出稳定 JSON 分类，不含原始参数/路径/节点名/目标/凭据。认证、可识别 TLS、连接与目标未确认分别诊断；更新暂用宿主监督重启，不虚称无损热更新。
  - 验证：本机便携 Go 1.26.10 客户端/CLI/wire/jsoncheck 套件重复 3 次 PASS，HY3 出站专项 PASS，Linux 目标 vet 通过、相关 golangci-lint 0 issues。预检不绑定已占用端口、无上游网络，实际启动端口失败回码 4；真实错误认证/证书 pin 负例验证诊断。未作新一轮 race/实际 Mihomo/平台/性能验收，未提交/推送/部署。
- 11-14 第二批 C：新增 clientinput 单节点扩展 v1 与 CLI `--import-node` stdin/stdout 契约，Mihomo/Clash Meta 共用 YAML 适配、sing-box JSON；只导入 HY3 自研字段，不翻完整 DNS/规则/订阅。Xray 无已定义 HY3 映射时拒绝，不虚构兼容；字段矩阵在 docs/protocols/client-input.md。修复 yaml.v2 直接向整数解码会截断小数的问题，先保留标量类型规范为 JSON 再严格解码。
  - 验证：Go 1.26.10 导入/客户端/CLI/wire/jsoncheck 回归重复3次 PASS，导入后真 HTTP/3 TCP/UDP PASS；完整 clientcore Linux race 重复3次 PASS（本地 Zig 交叉编译，仅远端授权目录运行）；相关 Linux vet、含 interop_mihomo tag 的 lint 0 issues，deadcode 仅220条已有 fork 豁免、无额外豁免。
  - B 阻断：已编译双外部进程互通测试（含基础/FEC/obfs2/fallback、认证就绪、TCP FIN、UDP/测速、错误凭据/pin、核心退出不改选），但官方 Mihomo v1.19.32 下载直链超时退出28，官方 API 下载挂起已停止；不继续同类重试、不拿未经审核文件替代，真实互通未执行。现有 NativeCore 接线/分层回归 Linux PASS。未修改已装客户端/Clash/TUN/线上，未提交/推送/部署。
  - 最终门禁：Windows/Linux 客户端和 Linux 服务端 build 通过；客户端/导入/CLI/wire/jsoncheck 与 HY3 专项 PASS；Linux NativeCore fallback/FIN/分层 PASS，外部 Mihomo 用例明确 SKIP。10份文档链接/示例向量、Go 文件行数、diff check 通过；相关 clientcore/clientinput/CLI/outbound/kernel gitleaks 无泄漏。第一阶段仍未整体完成，下一步拿到审核过的官方制品后恢复 B，再验收导入结果经外部进程的链路。
- 11-14 统一客户端核心首批 HY3（用户定「好，现在开始开发吧」）：基于现有 `outbound` 注册/接口增加 HY3 出站，`clientcore` 提供回环认证 SOCKS5，`cmd/pandora-core` 为统一入口；删除被替代的未提交 `cmd/hy3core` 原型。中立 config_version=1，128 节点、每节点 256 在途连接、配置 1MiB 上限，重复/未知键拒绝；TLS 默认验证、证书 SHA-256 钉扎、口令不裁剪。HY3 UDP/TCP 回落经 Dialer 注入，握手共享、等待者独立取消，最后路径关闭通知；UDP 读截止可更新、来源绑定与重组预算受限。
  - 验证（Go 1.26.10）：Windows 新增 clientcore/hy3wire/jsoncheck/CLI 套件通过；Linux 目标 vet 通过、客户端 Windows/Linux 与服务端 Linux build 通过，客户端依赖不含 kernel/node/panel/certs/upgrade 或 sing-box/xray-core/sing-quic。香港测试目录 nice 19 跑出站全包、HY3/hysteria2/MASQUE/分层/自检筛选与 clientcore 真实 HTTP/3 回环均 PASS，没有升级或重启在跑的节点。golangci-lint v2.5.0 新增相关包 0 issues；Linux 入口 deadcode 按已有 fork 豁免过滤无剩余（测试专用 Addresses 已移到 _test.go）；独立 gitleaks 相关目录无命中。
  - 边界：仅 turbo 基础 TCP/UDP + FEC/obfs2 + 显式 TCP fallback 路径，不宣布 MP/portpool/MASQUE/salamander 已接入统一入口；回环测试覆盖 FEC/obfs2，入口 TCP fallback 真连尚未单独覆盖。未做外部格式导入、Windows sidecar/Android protect/TUN、热更新、实际 Mihomo 联调、race 或性能验收。UDP 非零写截止明确不支持，单关联背压写取消上界待补；TCP 暂无半关闭，目标成功状态仍惰性确认。Windows 出站全包因既有 sendmsg 不支持失败（Linux 全包通过），不算全仓通过。仅本地开发，未提交、未推送、未部署。
- 11-14 统一核心可靠性补强（用户定「好继续做吧」）：HY3 每路径增加 64 项有界 UDP 提交任务，底层背压不再阻止单关联取消，排队包保留关联/上下文取消语义；成功表示本地接收，不保证线上送达。HY3 出站改 confirmed TCP dial，收到目标状态后才回 SOCKS success；客户端复用 core.Relay 保留半关闭，服务端 serverConn 增加 CloseWrite、将包装 EOF 归一为 io.EOF，hysteria2 取消 NoHalfClose 才能完整保留下行响应。
  - 本轮已验证：真实 NativeCore 统一入口 TCP fallback 的 TCP/UDP 与半关闭测试 Linux PASS；HY3/Hysteria2/Relay/分层筛选 PASS；Zig 交叉编译的 Linux clientcore -race、NativeCore 上述接线及 fallback -race PASS，未在测试机编译或改线上进程。sender 专项 race 连跑 10 次 PASS；新增客户端/wire/jsoncheck/CLI 回归连跑 3 次 PASS，原生 HY2 服务端全包 PASS；Linux kernel/clientcore/outbound/hy3wire/client/CLI lint 0 issues，vet、客户端 Windows/服务端 Linux build、独立 gitleaks 与非 fork 死代码检查通过。规范/构建/内核/fork 规则同步。UDP 非零写截止仍明确不支持，成功为有界本地提交，已进 QUIC 的包无法撤回；尚未作实际 Mihomo/平台/性能验收。未提交/推送/部署。
- 11-14 三协议规范先行（用户定「先完善协议规范」）：新增 `docs/protocols/` 入口、统一契约、HY3 实现基线、Fless 设计收敛、Fraw 定义检查表及最小字节向量。统一核心优先复用已有 `outbound`，不新建平行出站框架；兼容范围先限节点参数，不替代 Mihomo 规则/DNS/TUN。HY3 按代码明确 XOR FEC 实际 4 字节头、MP 的 UDP 范围、portpool 仅分配与客户端跳跃缺口、obfs2/TCP fallback、MASQUE CONNECT-UDP 子集；纠正旧设计中“必过 CDN、自动无损切换”等未验证保证。旧 `docs/features/hy3.md` 标为历史设计并链接新规范。
  - Fless 不能把 FTPS/WebDAV 草图直接当标准隧道；已记录认证/会话版本/票据编码/非对称配对与迁移的定稿条件。Fraw 当前只有面板预留，不能擅自等同 WebRTC/FakeTCP。两者在本工作树未见实际实现，故不声称 wire v1 已冻结。随后收到客户端会话来源信息并亲自只读核实：历史分支 `refs/heads/claude/nervous-noyce-e608a3`（HEAD `06ffcfda4`）有 Fless 专项设计及早期 FTPS + AnyTLS 服务端样稿；设计晚于样稿，源码端口/默认 TLS/模式与设计不一致，未见 carrier/topology/方向票据/迁移实现，Relay 只是实验配对双向桥，不等同非对称传输。差异写入 Fless 规范第 0 节；未合并代码、未重跑历史分支测试。Fraw 仍缺已核实协议来源。
  - 验证：Go 1.26.10 的 `hy3wire/...`、`internal/nativewire/hysteria2/...` 回归通过；8 份文档相对链接/行数及 TCP/UDP/FEC/fallback 示例字节检查通过，`git diff --check` 通过。示例还不是独立跨实现 Golden 测试。仅文档改动，未提交、未推送、未部署；既有 `cmd/hy3core` 和 client.go 未提交原型保持不动。
  - 11-14 浏览器验收（假后端 + ego-browser）：新建向导列出 16 个协议，末三张是「HY3（预留）」「Fless（预留）」「Fraw（预留）」；HY3 走完三步建成草稿，详情「上线节点」被拦，提示「这个协议是预留协议，节点端还不支持，暂时不能上线」。顺带查出并修了 feat/hy3 上原有的问题：hysteria2 schema 给 `hy3_caps` 标了 `property_types: string`，前端 zod 只认 number/boolean/json/list，整份协议 schema 解析失败、新建向导一个协议都不显示（main 没有这行，不受影响）；删掉这一项（字符串本来就是缺省），重导假后端。之前说「vitest 全过」漏跑了 `nodes.test.ts`（它正因这个解析失败而红），已补跑 `src/admin` 全部 88 个文件通过。
- 11-15 三协议接入方向（用户定）：目标「完成三个协议的接入pandora面板，pdnd后端，客户端实现pdnd内核」，三协议 = hy3、fless、fraw。
  - 决定：Fraw 媒体按 SRTP 承载 + 整形做（不引入 codec，如实说明不是可播放视频）；四品牌 Windows/Android 客户端嵌入本轮一起做；HY3 纳入同批转正（合 main、升节点仍逐项问）；测试机用闲置的香港 bage6–12，不新开。
  - 方案：能力开关（Hello 上报 proto_*_v1，全部在线实例都报才可上线）、修活动节点 PATCH 绕过 reserved、Pandora 专属订阅格式、Chromium 作 Fraw 独立对端。未开工，等长计划确认。
- 11-15 三协议接入 A/B1/C 落地（本地未提交）：合同 docs/protocols/integration.md；pdnd 注册 hy3/fless/fraw 并上报 proto_*_v1；面板三协议转 stable、删除 reserved 预留机制、加能力门（新建/绑定/换协议 422、上线 409、下发与订阅剔除）。回滚：整批未提交，丢弃工作区改动即可。
  - 验证：面板 node+subscription 真库 1877 PASS / 0 SKIP（Go 1.26.10，WSL）；PATCH 换协议能力门红绿已验；前端 typecheck、lint+knip、节点 vitest 299 过。pdnd Linux vet/build 过，kernel race 远端三轮见后续记录。
  - 未做：Fraw 媒体（fraw_media_v1）、订阅专属格式、客户端嵌入、跨机与独立对端验收；三协议在现有订阅格式里仍被跳过，不能对外使用。
  - 11-15 补证：pdnd kernel race 制品在 hk-bage9 三轮 PASS（三协议注册、配置公共键、hysteria2/hy3、fless/fraw、分层、端口登记）；根包全量在测试机源码目录 PASS（含能力列表、行数守卫）。订阅专属格式（render/pandora.go）已落地，渲染结果经真实 pandora-core 导入三种都通过；pdnd/面板 golangci 均过。
- 11-15 Fraw 媒体模式（用户选「Fraw 媒体模式」，本地未提交）：SRTP 承载 + 整形，不引 codec、不是可播放视频（docs/protocols/fraw.md 5.2）。SDP 只有一条 VP8 视频；SCTP 包放 RTP 载荷，其上 DCEP 通道复用现有 64 名额与请求帧；两端模式须一致、不回落；预共享不支持媒体。能力 `fraw_media_v1`（节点 Hello 报；面板 mode=media 的新建/绑定/改 mode/上线/下发/订阅都按它门）；订阅另需客户端在 X-Pandora-Core-Types 声明 `fraw-media`。
  - 验证：frawwire 全包、kernel fraw（新增 media-outbound、media-core-websocket 真实 NativeCore 链路）、outbound fraw 在 hk-bage9 Linux race 三轮 PASS（Go 1.26.10）；面板 node+subscription 真库 1883 PASS / 0 SKIP + golangci，PATCH 改 mode 能力门红绿已验；pdnd golangci 0、deadcode 净；前端节点 vitest 268 过；gitleaks 公开规则扫改动目录无命中。
  - 未验：Chromium 等独立 WebRTC 对端、跨机、30 分钟资源、抓包形态；不宣称能过任何 DPI。
- 11-15 三协议跨机验收（用户「跨机加独立对端验收」，本地未提交）：bage11 真 pandora-native（模拟面板下发面板真实生成的配置文档）↔ bage9 pandora-core（专属订阅逐个导入），hy3/fless/fraw-dc/fraw-media 三轮 PASS（TCP 大块双向摘要、8 路并发、UDP 三种包长）。跨机发现并修两处：fraw 入站白名单漏 network 键（面板文档带它，入站起不来）；媒体关联断后 Peer 不结束（客户端复用僵尸会话）。
- 11-15 30 分钟浸泡（每端点 2 路）：hy3/fless TCP 0 失败，fraw-dc 7/11810、fraw-media 42/11092 下行提前结束，UDP 全通；结束 7 分钟后节点 FD/UDP/TCP 回到起始以下，客户端同样，无泄漏。Fraw 失败当时推测是上行半关闭后 Relay 1 秒收尾撞上 SCTP 最小重传 1 秒（同日已修并验证，见下条）。浸泡中另修三处（本地未提交）：UoT 正常结束误记入站失败；anytls fork 子流 dieHook/dieErr 数据竞争（上游同样写法，已登记 pdnd-forks）；Fless 测试对子流 FIN 先到时 Close 返回 ErrClosed 过严。修后 Linux race 相关套件 3 轮 PASS、lint 0；修复后的制品未再跨机复跑。
- 11-15 Fraw 半关闭收尾（用户「修半关闭收尾」，本地未提交）：转发的单向收尾改为取进程设置与承载声明下限（`core.HalfCloseFloor`）的较大者，只有 Fraw 子流声明 5 秒，其余协议仍是 1 秒。理由：SCTP 最小重传 1 秒，一次丢包恢复就超过 1 秒收尾，节点和客户端两侧都会截断；只放宽节点一侧仍有失败。跨机 A/B：旧版 30 分钟 7/11810、42/11092，新版两侧 10 分钟 0/4683、0/4737。回滚：去掉 channelConn 的 HalfCloseFloor 即回到原行为。
- 11-15 独立 WebRTC 对端（用户选在 bage9 起独立实现）：aiortc 1.15.0 + 按合同自写的客户端（不用 Pandora 代码）跨机连 bage11 的 Fraw DataChannel 节点，TCP 双向内容摘要、4 路并发、UDP 三种包长 20/20、目标拒绝都通过。缺省 aiortc 约 3/22 轮新开通道超时，原因是它只等本端方向重置就复用流号（RFC 8831 §6.7 要求两向都重置完），不复用流号的对照 15/15 通过；判为 aiortc 问题（推测，有对照支持），节点不改。本机 Chromium 那条被本机 Clash TUN 挡在 DTLS，没动 Clash。媒体模式没有第三方实现可对。
