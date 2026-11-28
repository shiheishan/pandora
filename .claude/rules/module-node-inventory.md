---
paths:
  - "panel/internal/module/node/service/nodes*"
  - "panel/internal/module/node/service/node_ports*"
  - "panel/internal/module/node/service/node_status*"
  - "panel/internal/module/node/service/node_types*"
  - "panel/internal/module/node/service/servers*"
  - "panel/internal/module/node/service/geo*"
  - "panel/internal/module/node/service/pool_live_plans*"
  - "panel/internal/module/node/service/ss2022*"
  - "panel/internal/module/node/service/integrity*"
  - "panel/internal/module/node/repo/nodes*"
  - "panel/internal/module/node/repo/servers*"
  - "panel/internal/module/node/repo/integrity*"
  - "panel/internal/module/node/handler/nodes.go"
  - "panel/internal/module/node/handler/servers*"
  - "panel/internal/module/node/protocol/port_l4*"
  - "panel/internal/module/node/protocol/ss2022*"
---

# 节点模块：节点与服务器的增改（端口、绑定、服务状态、SS2022 密钥）

## Shadowsocks 2022 服务端身份密钥（共用约定 2026-10-14）
- 每个 2022 节点一把 iPSK，不存库：`HKDF-SHA256(主密钥, info = crypto.InfoSS2022ServerPSK || 0x00 || 方法名 || 0x00 || 节点 id 的 16 字节)`（带方法名：同一节点 128 与 256 两把彼此独立，不是前缀关系），长度按方法（`protocol.SS2022KeyLen`）；派生只有 `service/ss2022.go` 的 `applySS2022ServerPSK`（端口 `PSKDeriver` = `*crypto.Keys`，`UsePSKDeriver` 装配，进 `MissingPorts`）。向量钉在 `service/ss2022_test.go`。
- 配置文档（`buildNodeConfigDoc`）与订阅线路（`deliverableFromRows`）都在 `protocol.KernelConfig` 之后调它：2022 方法写 `password` = base64(iPSK)，其它 shadowsocks 删掉 `password`；没装配派生器时文档只跳过该节点、线路装载回错误。中转经 `relayRenderNode` 浅拷贝父节点 Config，自然用父节点那把。
- 换主密钥会让全部 2022 节点的 iPSK 一起变（节点与订阅同时变，客户端重新拉订阅），是接受的代价；iPSK 只取决于节点 id，线路缓存键不用改。

## 同机端口（先到先得）
- L4 唯一口径：`protocol.ListenL4` = 写入 `nodes.listen_l4` = pdnd `kernel/port_claims.go`（`protocol/port_l4.go`、`protocol/port_l4_test.go`）。
- L4 三种取值 `tcp` / `udp` / `tcp+udp`；shadowsocks 无条件 `tcp+udp`（同端口 TCP、UDP 都听，用户 2026-10-14 定）。冲突口径 `protocol.L4Conflicts`：相等，或一方是 `tcp+udp`；`tcp` 与 `udp` 同端口可共存。门禁按 `protocol.ConflictingL4s` 查占用者（`repo.NodePortHolder`），提示标签 `443/TCP+UDP`。
- 库里兜底是两条部分唯一索引 `nodes_listen_tcp_claim_key`（`listen_l4 IN ('tcp','tcp+udp')`）与 `nodes_listen_udp_claim_key`（`IN ('udp','tcp+udp')`），都译成 `repo.ErrListenClaimTaken`（00038）。改 L4 规则时两条索引、`repo.inventoryErrs` 映射、pdnd 用例表一起改。
- 「是不是面板机」的判断地址由 `portCheckAddrs` 给（节点对外地址加服务器的公网、私网 IP 与主机名）：服务器主机名是 localhost 或 localhost.localdomain（廉价机的默认名）时不参与，否则 443 这类面板端口会把任何这样的机器误判成面板机而被拒；节点自己的对外地址写 localhost 仍判为面板机。守卫：`TestPortCheckAddrsIgnoresLocalHostname`。
- 建（绑了服务器时）、改、绑定 / 改绑都在服务器行锁内 `claimNodePort`；冲突 409。锁序：节点行 → 服务器行（`PatchNode`、`BindNode`）。没绑服务器的节点不占端口：端口唯一索引带 `server_id IS NOT NULL`，端口值只是配置。

## 节点与服务器的绑定（用户 2026-10-20 定）
- 节点是配置，可以不绑服务器（`nodes.server_id` 可空，不用迁移）：新建时 `NodeInput.ServerID` 为 nil 即「暂不绑定」，不锁服务器、不查端口，端口与地址都可以先空着；绑了服务器时端口必填。地址只在在役时必填（`nodeValidateProtocol` 的 `nodeEndpointNeed`：在役要地址，绑了服务器要端口；端口留空时丢掉 protocol 包的端口范围错误）。PATCH 不能把端口清成 0。
- 新建即上线 `CreateNodeServing`（`service/nodes_serve.go`，`POST /nodes` 请求体多一个 `activate`，用户 2026-11-28 定照 Xboard）：先建，`activate` 为真且绑了服务器时紧接着上线；两个事务，上线被拒不撤销已建的节点，节点留草稿（隐藏），响应 `warnings` 带「已保存为隐藏，暂未上线：」加原因（`nodeSavedHiddenPrefix`，前端 `NODE_SAVED_HIDDEN_PREFIX` 同文）。
- 复制节点 `CopyNode`（`service/nodes_copy.go`，`POST /nodes/:id/copy`，幂等键 `node_copy`，请求体只有 `name`）：从库里原样取源节点的协议类型与协议配置（含密钥，不经 `Redact` 的响应形态；`TestCopyNodeCarriesConfigAndDropsBinding` 逐字节比对），连同池、展示名、国家、倍率与时段倍率、标签、流量上限与重置日、排序，走 `createNode`（与 `CreateNode` 同一条校验与写入路径，审计 `node.create` 多一个 `copied_from` / `copied_from_name`）建一份草稿。源节点绑了服务器时留在同一台、地址照抄，端口从源端口往上自动挑一个空的（`copyPort`，只是预选，真正占用检查在 `createNode` 的服务器行锁内；容量满、端口被抢等 `copyBindingRefused` 时退回不绑再建）；复制出来仍是草稿（隐藏）。不带：中转、ECH 密钥、本周期用量与超限标记。`name` 留空时依次试「原名 副本」「原名 副本 2」……（`nodeCopyName`，超过 64 字截短原名），每个候选先 `repo.NodeNameTaken` 查再建，两个人同时抢同一个名字时输的一方由 409 `fields.name` 判断接着试，最多 50 次；给了名字就原样用，重名 409 标 `name`。源节点还没配协议（`node_type` 空，迁移前的存量草稿）409。已退役的源节点也能复制。
- 绑定 / 改绑 `BindNode`、解绑 `UnbindNode`（`service/nodes_binding.go`，接口 `POST /nodes/:id/bind`、`/unbind`）：没退役就能改（`nodeMovableState`，列表的 `movable` 也用它；用户 2026-11-28 定照 Xboard，在役直接改绑，不必先停用），退役 409。在役改绑时目标服务器要已接入、能投入服务（与上线同口径，还没投入服务的一并转 ready），节点保持在役。绑定要有端口（请求可带 `server_port`），换服务器走 `lockServerForNodes`（容量、退役），同一台只锁行；都过 `claimNodePort`。解绑把 `server_id` 置空（端口释放，端口值留着）；在役节点解绑时同一事务先转停用（库约束 `nodes_active_shape` 不许在役无服务器）。两者都经 `repo.SetNodeServer` 一并清掉运行状态与配置回执，推进配置与名单纪元，审计 `node.server_bind` / `node.server_unbind`。
- 上线与批量启用：没绑服务器回 409 `fields.server_id`（`nodeUnboundActivateMsg`），先于协议就绪的检查；库里 `nodes_active_shape` 兜底。
- 后台「是否下发」第一项就是绑没绑（`nodeDeliveryFacts.Bound` → `nodeNoteUnbound`）。下发、名单、配置文档天然排除未绑节点（只取在役节点、INNER JOIN servers），不改那些 SQL。
- 删服务器照 Xboard 一键完成（用户 2026-11-28 定，`DeleteServer`）：任何状态都能删，同一事务里释放名下落地的链式引用（`releaseChainLinksOfServer`）→ `repo.DetachServerNodes`（在役节点退役、草稿与已停用的解绑留作配置）→ 软删 → 吊销机器身份 → 推两种纪元。在役服务器没有直达 retired 的边，删前按「先排空再退役」两步核对转换表，节点按 active→retired 核对。换机走同一逻辑服务器的多实例并行与专用切换流程，不需要删服务器。
- 删节点（`DeleteNode`，`DELETE /nodes/:id`）任何状态都能删（用户 2026-11-28 定）：未退役的同一事务里先按转换表转 retired（释放链式引用、推纪元）再软删。

## 服务状态与运行态
- 只有 `serving_status`（`draft` / `active` / `disabled` / `retired`），边表在 `nodeServingTransitions`（`service/node_status.go`）；无旧版 17 态生命周期触发器。
- 退役节点没有运行状态（2026-11-12 二次升级批 2，迁移 00144 `nodes_retired_runtime_shape`：retired ⇒ `runtime_status` 为空）：节点转 retired 时 `repo.SetNodeServing` 同一条 UPDATE 清掉运行状态四列；心跳 `repo.RecordBeat` 的 `changed` 与 `inst_nodes` 两段都跳过退役节点。两处缺一不可：只有 CHECK 没有心跳过滤时，旧节点端再报一拍会让整拍心跳违反约束失败。守卫 `repo/retired_runtime_pg_test.go`。
- 给后台看的 409 文案不出英文状态码，用 `statusLabel(nodeStatusLabels / serverStatusLabels, …)` 换成中文状态名（与前端 `infra.ts` 的 `SERVER_STATUS` 同一组说法），并写明下一步；`fields` 里的 `"<from> -> <to>"` 与错误码照旧给前端判断（uxfix-node 10-21）。服务器进 ready 没有在役节点用 `serverNoActiveNodeMsg`（`fields.nodes: requires_valid_active_node` 不变）。
- 上线结果的 `warnings`（`activationWarnings`，`service/nodes_lifecycle.go`）：无池 `nodeNoPoolWarning`；池没绑在用套餐 `nodePoolUnboundWarning`（与列表下发说明同一口径：`poolLivePlans` / `livePlansFromUsage`，`service/pool_live_plans.go`，列表的 `nodeListExtrasFor` 也调它）；读 catalog 出错只记警告、不挡上线。前端 `logic.activationHint` 按这两句原文匹配，改文案两边一起改。
- 服务器 DTO 的 `enrolled`：有没有有效接入身份（`HasActiveIdentity` 口径；列表一次 `ActiveIdentitySeqs` 批量读，详情 `HasActiveIdentity`）。后台据此区分「还没接入」与「已接入」，不要按心跳猜。`heartbeat_online` 只对 ready 为真，草稿的心跳新鲜与否前端按 `last_heartbeat_at` 自己判。
- 上线时服务器没接入回 409 `serverNotEnrolledMsg`（「先到「服务器」页签发安装令牌，在机器上用 root 执行安装命令」；叫法与后台一致，假后端 `nodes.ts` 有逐字副本）。
- 接入时按 gRPC 对端地址回填空的 `servers.public_ipv4` / `public_ipv6`（`enrollPublicIP`：只认公网地址，内网、回环、链路本地、CGNAT 不填；按族各填各的列；管理员填过的不覆盖，`repo.FillServerPublicIPIfEmpty`，推进 row_version）。只在接入时填，之后换 IP 不跟（Hello 不改），重新接入也不覆盖已填的值。对端地址是节点连面板的出口地址，可能与用户该连的入口不同（WARP、NAT64、负载均衡、IPv6 临时地址），回填的值只当预填，管理员上线前核对节点地址。双栈机器多半只填到 IPv6，前端预填用 `infra.serverPublicIp`（v4 优先，没有用 v6）。后台「添加服务器」不让填 IP、新建节点地址框按服务器 IP 预填都依赖它（10-22 实装验收发现原先只填地区）。
- 接入时按公网 IP 回填空的 `servers.region`：`regionText`（`service/geo.go`）拼国家、省 / 州、城市，去首尾空白，相邻两段相同（忽略大小写）只留一段（「Austria Vienna Vienna」→「Austria Vienna」）；存量数据不回头修。
## 批 3 退役运行状态巡检
- `CheckRetiredRuntime` → repo `RetiredRuntimeRows` 仅查退役行中 runtime_status/runtime_reason/runtime_reason_node_id/runtime_state_at 的残留；返回违例数和最多 5 个 id，只报警不更新。00144 CHECK 继续有效，PG 测试用合法的“原因残留”验证，不删库约束。

> 从 `module-node.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-node.md`。
