---
paths:
  - "panel/frontend/src/admin/screens/nodes/NodeDetailPage*"
  - "panel/frontend/src/admin/screens/nodes/NodeForm*"
  - "panel/frontend/src/admin/screens/nodes/NodeIdentity*"
  - "panel/frontend/src/admin/screens/nodes/NodeMonitor*"
  - "panel/frontend/src/admin/screens/nodes/NodeOps*"
  - "panel/frontend/src/admin/screens/nodes/NodeSettings*"
  - "panel/frontend/src/admin/screens/nodes/NodeTraffic*"
  - "panel/frontend/src/admin/screens/nodes/NodeECH*"
  - "panel/frontend/src/admin/screens/nodes/NodeCopy*"
  - "panel/frontend/src/admin/screens/nodes/NodeProtocol*"
  - "panel/frontend/src/admin/screens/nodes/NodeAccess*"
  - "panel/frontend/src/admin/screens/nodes/RelayOnly*"
  - "panel/frontend/src/admin/screens/nodes/RateScheduleEditor*"
  - "panel/frontend/src/admin/screens/nodes/runtime*"
  - "panel/frontend/src/admin/screens/nodes/xb*"
  - "panel/frontend/src/admin/screens/nodes/detail.module.css"
  - "panel/frontend/src/admin/screens/nodes/form.module.css"
---

# 后台 · 节点：详情与新建向导

生命周期与服务器：

- 节点删除 11-28 按用户要求加回（「身份与操作」底部 DangerRow + 确认框，在役也能删，成功后回列表）。10-16 设计稿删掉了节点的复制与「发布配置」入口（复制与发布配置的后端接口 10-21 已删；`GET v1/servers/:id/nodes` 同日删，卡片节点标签取 `GET v1/nodes` 按 server_id 分组），以及详情里的「运行信息」区；运行状态只在列表行上标非「运行中」的三种。旧的「迁移」接口 10-20 已删，换成绑定 / 解绑（见下）。
- 新建节点是三步向导（`NodeForm.tsx` 的 `NodeCreateWizard`）：协议 → 连接信息（名称、地区、地址、端口、所在服务器、权限组，新建时地区与权限组必填）→ 协议参数；建成草稿后跳到详情「协议参数」。手机（≤639，`form.module.css`）步骤栏改成顶部一排三格、连接信息与协议参数单列（10-21：左侧 200 的步骤栏把 375 下的表单压到约 130 宽，REALITY 参数填不了）。服务器下拉（向导与绑定弹窗共用 `logic.serverPickOptions`）按「地区或名称」中文排序，每项写「地区 · 名称（在役 n/容量 c 个节点）」，没接入的（`enrolled` 为 false）再标「（未接入）」、已退役的置灰（10-21：测试员要往下滚才找到大阪）；端口框下面的提示 `logic.portHint(usedPorts(服务器, 节点列表, 本节点))` 写「同一台服务器上端口先到先得；这台已用 8388、8389，缺省已避开」（没有就写「这台还没有别的节点占端口」，最多列 6 个，多的「等 N 个」）；地址框提示「用户的 App 连这个地址：这台服务器的公网 IP，或解析到它的域名；选了服务器会先填上它的 IP，上线前要填」，选或预选服务器时地址为空、或仍是上次自动填的值，就填这台的公网 IP（`infra.serverPublicIp`：IPv4 优先，没有用 IPv6；手改过的不覆盖）；权限组下拉给没绑套餐的（`plan_names` 空）标「· 没绑套餐，暂不服务用户」，两个 hint 随所选写下一步。服务器那句与建成后的 toast（`NodesTab` 的 `onCreated`）共用 `infra.serverLink`（列表没取到 unknown / 没接入 unenrolled / 接入但从没心跳 never / 心跳断了 offline / 在线 online；ready 看 `heartbeat_online`，其余按 `last_heartbeat_at` 90 秒判），文案在 `infra.wizardServerHint` / `nodeCreatedToast`：只有没接入才叫去签发安装令牌，在线的说可以直接上线，列表没到不猜。「生成密钥对」（REALITY）经 `logic.withRealityKeypair` 写回：私钥公钥换新，short_id 已填就保留、空着才用生成的（向导与编辑表单共用）。列表地址带 `?new=<服务器 id>` 时自动打开向导并预选这台（服务器页的安装弹窗与草稿卡片的「新建节点」这样跳），关掉或建成后把 `new` 从地址去掉。编辑时 NodeForm 不再有权限组（`validateBasic` 只在新建时要求权限组）。10-21（ux-review 第 2 轮）：选中或预选服务器、且端口没手改过时，端口取 `logic.freePort(服务器, 节点列表)`（443、8443、2053、2083、2087、2096、10443 里第一个这台没人用的，都占了从 20000 往上找；列表只到一页，漏判的由后端 409 兜底）；动过任何内容后关闭（右上角、遮罩、Esc、「取消」）先确认「放弃这个节点？」，没动过直接关；进第 3 步时 REALITY 可见且私钥为空，自动调一次 reality-keypair（每开一次向导只自动一次，失败静默，仍可手点）。协议缺省在后端 schema：SS 加密方式 aes-256-gcm、REALITY 目标站 www.apple.com:443 与 SNI www.apple.com（`protocol/schema_form.go`）。
- 节点可以不绑服务器（用户 2026-10-20 定）：向导的服务器下拉缺省「暂不绑定」（`Select` 的 `emptyOption`，说明 `logic.UNBOUND_HINT`）；`validateBasic(b, creating, live)` 选了服务器才要端口、在役（live）才要地址；`createBody` 没选服务器 / 没填端口时不带这两个键，`patchBody` 不发空端口。
- 节点详情是整页（`NodeDetailPage.tsx`，kit `DetailPage`；外框 `DETAIL_ROUTES` 已登记 `nodes:nodes`），4 个页签 概览 / 协议参数 / 设置 / 身份与操作（`DETAIL_TABS`；「设置」10-21 由「路由与流量」改名，地址段仍是 `settings`），地址 `/nodes/nodes/<id>/<metrics|proto|settings|ops>`；`index.tsx` 按 `rest[0]` 分发到列表或详情。数据以 `useNodeDetail` 为主，列表缓存里有这一行时先拿来秒出，404 交给 QueryView。返回链接与切页签都带上列表的查询串（筛选不丢）。
- 页头：地区码 + 名称 + StatusDot，副行 地址 · 协议 · 服务器；右侧「复制节点」（`NodeCopy.tsx` 的 `NodeCopyAction`，在上线 / 停用左边）与上线 / 停用（`NodeOps.tsx` 的 `NodeHeaderAction`，停用要确认）。复制节点：弹窗只问新名字（留空由后端取「原名 副本」，`logic.copyNameProblem` 1–64 字、`copyBody`），`POST v1/nodes/:id/copy`，成功后 toast（`nodeCopiedToast`：服务器、端口、地址没带，先绑定再到「设置」填地址再上线）并跳到新草稿的「身份与操作」带 `bind=1`，直接打开绑定弹窗；没配协议的存量草稿置灰（`copyBlock`，后端同样 409），退役节点也能复制。列表行没有行内菜单，复制入口只在详情页头。右栏 SideFacts 六项：服务器（链到服务器详情）、地区（去掉「HK · 」前缀）、权限组、是否下发、本周期用量、运行状态（`runState`）。样稿的「内核」后端没有，不显示。
- 概览是 4 格指标加近 24 小时带宽曲线（探针数据，Mbps）。按本地整点分 24 桶，每桶带开始时刻（`logic.bandwidthBuckets` → `{ start, mbps }`）；横轴是第 0/6/12/18/23 桶的整点（`bandwidthAxis`，绝对定位）；悬停读「昨天 23:00–24:00 · N Mbps」（`bucketRangeLabel`），标题「峰值 393.1 Mbps · 昨天 23:00」（`bandwidthPeakLabel`），日子说法只有今天 / 昨天 / M月D日。
- 「在线用户」格与列表「在线」列都用 `logic.onlineUsersView`：离线节点 `online_users` 还大于 0 时写「—」加小字「离线前 N 人在线」。只用现有字段：`online_users` 是设备识别窗口（缺省 5 分钟）内见过的人数，离线后过了窗口就降到 0、提示随之消失，不新做后端。
- 「协议参数」是只读键值摘要（`logic.protocolSummary`：按后端 schema 的中文名与 `option_labels` 生成，敏感字段写「不回显」，隐藏字段不列），「编辑」开 760 弹窗装 NodeForm（`NodeProtocol.tsx`）；弹窗里有未保存修改时关闭要确认（NodeForm 的 `onDirtyChange`）。
- 「协议参数」下面的「目标站自测」（2026-11-10）：只在协议参数开了 REALITY 时出现（`logic.configUsesReality`：vless / trojan 看 `tls=2`，AnyTLS 与旧写法看 `security=reality`）。内容是 `runtime.ts` 的 `realitySummary(d.reality_target)`：没结果写一行「还没有检测结果」与可能原因；失败只列检测时间与原因（`REALITY_REASON_TEXT`）；成功列 TLS 1.3、后量子（不支持时提示换一个支持 X25519MLKEM768 的目标站）、站点选的组（`realityGroupName`）、HTTP/2、握手耗时。字段口径见 `cross-module-contracts.md`「REALITY 目标站自测」。假后端种子：「香港 01 · 原生」支持后量子，「东京 03」只支持 X25519。
- 「设置」是三块只读摘要（路由 / 流量与标签 / 访问，`NodeSettings.tsx`），「编辑」各开一个弹窗装现成的编辑器（`NodeRouting`、`NodeTraffic`、`NodeAccess`）。权限组选择在「访问」弹窗里单独保存（`NodePoolSection`，PATCH 只带 `row_version` 与 `pool_ids`；多选 `PoolPicker`，节点可同时属于多个权限组）；ECH 也在「访问」。
- 「身份与操作」：`NodeIdentity`（kit KvList + CopyButton）+「所在服务器」（未绑：绑定服务器；已绑：改绑 + DangerRow 解绑，确认框）+ DangerRow 吊销身份 / 退役（确认框）。退役后留在详情页显示已退役，文案「退役后不可恢复」，不写「可以删除」。
- 绑定 / 改绑弹窗选服务器 + 端口，`POST v1/nodes/:id/bind`（`logic.validateBind`、`bindBody`）；弹窗与新建向导的服务器下拉都经 `logic.serverPickOptions` 置灰已退役的（与后端 `lockServerForNodes` 同口径：只拒已退役，容量满靠 409）；端口冲突 / 容量满的 409 标到表单；解绑 `POST v1/nodes/:id/unbind`。能不能操作只看后端 `movable`（草稿或停用）经 `logic.bindBlock`，在役置灰写「节点在役，先停用再改绑 / 解绑」。没绑服务器时页头「上线节点」置灰（`logic.activateBlock`），右栏服务器写「未绑定 · 去绑定」链到「身份与操作」并带 `bind=1`（NodeOps 挂载时没绑且能操作就直接打开绑定弹窗，再用 replace 把 `bind` 从地址去掉），列表服务器列写「未绑定」。绑定弹窗：选或换服务器时、端口没手改过就取 `freePort(服务器, 节点列表, 本节点)`，改绑打开时端口仍是当前端口；选了服务器后下面一行灰字「这台服务器：<region 或「没填地区」> · 这个节点：<地区>」，只给信息不拦（服务器 region 是自由文本，没法比）。上线成功的 toast 写影响范围：池绑了套餐时「权限组「名」绑定的套餐（最多 3 个，多了「等 N 个」）的用户更新订阅后就能用到这条线路」，否则原文。

运行状态与端口（w4deliver）：

- 节点行与详情的运行状态由 `runtime.ts` 的 `runState` 算：生效失败（回执失败或节点报端口被占、没起来、新配置装不上）→ 降级：用缓存服务 → 待生效 → 运行中；列表只标非「运行中」的三种。原因码中文化在 `runtimeReasonText`，端口冲突的占用者名字由后端 `runtime_reason_node` 给，前端不按 id 另查
- 节点没有健康分与配置代数（后端已删这些恒 null 的键）：配置是否生效只看 `effective_state`，在「运行状态」里显示（`runtime.ts` 的 `runState`）。
- 节点服务状态只有 draft / active / disabled / retired（没有 draining，draining 只属于服务器与权限组）；转换表 `logic.ts` 的 `EDGES` 与 mock 的 `EDGES` 都照后端 `node_status.go` 的 `nodeServingTransitions`
- 同机端口门禁的 409 带 `fields.server_port`，向导跳回第 2 步标到端口框，详情表单标到端口框
- 新加的运行状态字段在 `schemas.ts` 里带缺省（`catch` / `nullish`）：开发期假后端（`panel/frontend/dev/`）还没有这些字段，补上后可以收紧

节点补齐 Xboard（迁移 00045；后端口径见 `module-node.md` 的同名一节）：

- 校验与上限照后端写在 `xb.ts`（标签 10 个 × 16 字、时段 12 段、重置日 1–31、批量 100、中转 20），文案与后端逐字相同，`xb.test.ts` 钉住；后端改了这里一起改。
- 详情「流量与标签」（`NodeTraffic.tsx`）一次 PATCH 只带改了的字段：标签整体替换、`traffic_limit_bytes` / `traffic_reset_day` 给 `null` 是清空、时段整体替换。上限输入按 GiB（1024³），倍率按输入原文存成编辑稿（`RateRangeDraft`），提交前转回。
- 手动重置用量、批量修改、ECH 开启/轮换要重认证（api 层自动弹框，取消时 `useFailure` 静默）并带幂等键；ECH 停用只重认证。
- 中转段里有「订阅里只出中转线」开关（`RelayOnly.tsx`，PATCH 只带 `row_version` 与 `relay_only`；至少一条启用中转才生效）。
- 中转（「中转与 ECH」页）只有名称、地址、端口、SNI、Host、启用、排序；其余继承父节点，不占端口、不下发配置。列表接口返回 `{ relays, sni_hint }`，`sni_hint` 非空时显示在说明下方和 SNI 输入框的提示里（REALITY 父节点只能填 server_names 之一，IP 地址父节点要填 SNI）。与「路由」页的链式出站是两回事，界面上的说明不要混写。
- ECH 能不能开以后端 `GET v1/nodes/{id}/ech` 的 `supported` / `unsupported_reason` 为准，前端不按协议另判；轮换后旧钥再下发 7 天（`retired_keys`）。停用的确认框写明会删光全部密钥、拿旧订阅的客户端在重新拉取前连不上。

> 从 `screens-admin-nodes.md` 拆出，按路径单独加载，文字未改。
