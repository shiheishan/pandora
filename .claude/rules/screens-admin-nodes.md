---
paths:
  - "panel/frontend/src/admin/screens/nodes/**"
---

# 后台 · 节点与服务器

- 11-10 起侧栏拆成三项：节点（`/nodes/nodes|pools|routing`，默认节点）、服务器（`/servers`，详情 `/servers/<id>`）、订阅下发（`/subscription`）；组件都还在本目录，`screens/servers`、`screens/subscription` 只做分发。下文的 `/nodes/servers`、`/nodes/subscription` 都按新地址读，旧地址由 `LEGACY_TABS` 改写。

- 独立售卖（2026-11-06）：节点列表「⋯」菜单（11-07 起；原先是状态格里的蓝色链接，把状态格挤爆）与访问编辑区共用 `StandaloneSale.tsx`（`useToggleStandaloneSale` 给列表菜单用，`StandaloneSale` 按钮给访问编辑区用），PATCH 只带 `row_version` 与 `allow_standalone_sale`，普通节点 PATCH 不带幂等键。开了的节点在名称下标「独立售卖」小标签。关闭只停新套餐所属商品的销售，不删除商品或授权；遗留无套餐商品不受此开关影响。价格与销售配置放在套餐详情 `/plans/<id>/nodes`。行 memo 包含 `row_version` 与开关，避免按钮提交旧版本。
- 列表版面（11-07，用户给了 Xboard 节点列表与一张被裁掉的菜单截图，说「UI 问题很大」）：列 = 勾选 / 节点（协议小标签 + 地址 + 标签）/ 服务器 / 权限组（最多 2 个 + 「+N」）/ 在线人数 / 24h 流量 / 诊断 / 启用开关 / 状态 / 「⋯」（11-07 用户定「不需要展示负载，需要显示在线人数」：负载列删了，CPU 过高仍由「诊断」列与节点详情的 CPU 格说；在线人数是这页最要紧的读数，数字 15px 加粗，在线节点没人时写「0」、不在线或未上线写「—」，下面小字写「N 台设备」〔`logic.onlineDevicesLabel`，在线 IP 数〕；数据源仍是后端 `online_users`，口径见下面「在线用户」一条）；原来的「协议」独立列并进名称下的小标签，状态格里的开关、状态、独立售卖链接、菜单拆成三个独立网格列（`.stateCell` 是 `display: contents`），不再 300 宽堆在一起。行菜单四项：打开详情 / 复制节点 / 允许或关闭独立售卖 / 身份与操作。**菜单被裁**：行有 `content-visibility: auto`（1000 行性能用），它自带绘制裁剪，菜单会被本行底边裁掉；菜单打开时（`aria-expanded='true'`）该行放开为 `visible`，表格盒在菜单打开时 `min-height: 300px`，最后 3 行（`rows.length > 6`）菜单向上弹。

节点协议表单（`NodeForm.tsx` + `logic.ts`）的后端口径，改表单或 PATCH 体前必读：

- `protocol_config` 写入是整体替换（普通键缺席即删除）；读接口按名字在任意深度抹掉敏感键（`password`、`private_key`、`psk`、`mask_password`…，见 `logic.ts` 的 `REDACTED_KEYS`），PATCH 里缺席的敏感键后端按原路径补回。所以 PATCH 只在协议字段真的改了（或换了协议）才带 `protocol_config`。
- 编辑同一协议时敏感字段留空 = 不改、不带这个键（必填的也不算缺）；选填的敏感字段可点「清空」，保存前确认后显式发 `null`；换协议后端不补旧密钥，必填照常要填。
- 协议 schema 由后端 `GET v1/node-protocol-schemas` 给出（只有 stable，全部可选），表单按 `fields`（10-16 起的表单元数据：中文名、`show_if` 条件显示、`advanced` 折叠、`default` 新建预填、`placeholder`、`option_labels`）的顺序渲染，没有 `fields` 时退回 `allowed_properties`；点号路径展开成嵌套对象；422 的 `protocol_config.<键>` 先按路径再按叶子名落回字段。不要在前端硬编码协议字段。
- 隐藏的字段（`show_if` 不满足）不写进 `protocol_config`、不校验必填；「有没有改动」按两次 `toProtocolConfig` 的结果比，只改隐藏字段不算改动。布尔字段表单值是 'true' / 'false'。
- 字段说明来自 schema 的 `hints`（回落、证书目录、REALITY 多值等），不在前端写死；`property_types` 的 `list`（REALITY 的 server_name / short_id）按逗号分隔录入，一个值存字符串、多个存数组。zod 里 `property_types` 是闭合枚举，后端加新类型要同步改 `schemas.ts`，否则整份 schema 解析失败。
- 新建时的默认值来自后端 `default`（`logic.protocolDefaults`）；字段间联动只有一处：`logic.withProtocolDefaults`（VLESS + REALITY + tcp 默认 `xtls-rprx-vision`，离开该组合清掉 Vision）；表单顶部提示在 `protocolNotices`（不加密的 CDN 传输要套 CDN 或 TLS、裸 tcp 会被拒）。

生命周期与服务器：

- 10-16 设计稿删掉了节点的复制、删除与「发布配置」入口（复制与发布配置的后端接口 10-21 已删；`GET v1/servers/:id/nodes` 同日删，卡片节点标签取 `GET v1/nodes` 按 server_id 分组），以及详情里的「运行信息」区；运行状态只在列表行上标非「运行中」的三种。旧的「迁移」接口 10-20 已删，换成绑定 / 解绑（见下）。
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
- 节点列表一次取 1000 条并总带 `include_retired=1`：「全部」里藏掉已退役是前端筛选的事，刚退役的节点详情页还要能继续显示。
- 列表的筛选 `f`、搜索 `q`、标签 `tag` 都在地址查询串里（`logic.parseNodeFilter`；`f=cert` 是仪表盘「证书要处理」链过来的筛选：不是新的 Segmented 选项，筛选栏多一个可清除的「证书异常 ×」chip，本地模式走 `logic.certAttention`（与后端 `CertAttention*Cond` 同口径：在役、报过证书状态、失败或 IP 2 天 / 域名 14 天内到期），服务端模式原样传 `state=cert`，空状态「没有证书要处理的节点」；replace 回写，搜索框本地状态 + 300ms 防抖写回）；勾选后实心 BulkBar（kit）替换筛选行；标签筛选是 Menu；页脚常驻「共 N 个节点 · M 个在线」（`logic.nodeCounts`），超过一页走服务端分页时换成 `<Pager inline>`；「新建节点」在 PageActions；≤639 次要列隐藏，名称下折一行摘要。
- 列表「诊断」列（2026-11-02，`diagnose.ts`）：把状态、运行、证书、下发、流量合成一句话加一个下一步链接，健康节点留空；优先级 草稿 → 未绑服务器 → 心跳超时 → 运行失败 → 流量超限 → 未入池 → 证书异常 → 降级 → 后端不下发（`noteHead` 取 `delivery_note` 第一句，完整说明悬停）→ 待生效 → 流量 ≥ 90% → CPU > 85%；停用与退役不诊断。状态格因此只留状态点与「草稿 / 排空中」小字，不再叠「不下发 / 超限 / 运行 / 证书」标签（换掉就删旧的）。原因文字来自后端与 `runState` / `certBadge`，这里只排优先级、挑下一步；新增诊断项加进 `diagnose.ts` 并在 `diagnose.test.ts` 钉住顺序。手机上诊断折到名称下一行。行字段 `server_id`、`pool_id` 已加进 `NODE_LINE_FIELDS`。
- 节点详情顶部状态横幅（2026-11-03，`diagnose.ts` 的 `bannerOf`，每个页签都显示）：用大白话说「现在怎么样、点哪里」——正常服务中（在线人数、权限组）/ 已停用 / 已退役 / 诊断出的那一条（标题 + 说明 + 下一步链接）。颜色 ok / warn / danger / info / neutral；说明文字尽量短，后端的长句放不下就在 `diagnose` 里写短说明。与列表「诊断」列同一套 `diagnose`，不另写判断。
- 服务器详情顶部同样有状态横幅（2026-11-03，`serverBanner.ts`）：运行正常 / 还没接入（按钮签发安装令牌）/ 节点端还没连上面板 / 心跳超时 / 有节点不会下发 / 已接入还没投入服务（链到新建节点）/ 维护中 / 已退役。横幅组件是节点、服务器、用户详情共用的 kit `StatusBanner`（`admin/kit/StatusBanner.tsx`）（链接或按钮两种下一步）。它取代了详情「占用」下面原来的下一步与提示 Callout（`serverNextStep`、`serverNotes` 现在只剩服务器卡片在用）。新增服务器状态说法改 `serverBanner.ts` 并在 `serverBanner.test.ts` 钉住。
- 节点只有 `serving_status` 一个状态（接口里没有 `status`）。草稿节点用详情页头「上线节点」（activate）一步推到 active 并让服务器就绪（服务器没就绪也能用）；草稿时「启用」置灰并指向「上线」。停用后再恢复用「启用」（要求服务器已就绪）。
- 节点是否下发给用户直接显示后端的 `delivered_to_users` / `delivery_note`（无池节点不服务任何用户），不要按 `pool_id` 另判；说明是完整句子（多数自带「不下发」），详情右栏原样显示，不加前缀。在下发但说明非空（心跳超时仍下发）时用警示色显示说明，不写「正在下发给用户」。
- 批量启停整批有一条非法后端就整批 409，所以只提交能转的，其余计数告诉管理员（`batchPlan`）。
- 服务器列表（`ServersTab.tsx`，11-07 起由卡片网格改成一行一台的表，照 Xboard 服务器管理；用户说「UI 问题很大」）：最上面一排统计卡（`ui` 的 `StatStrip`，纯函数 `infra.ts` 的 `serverStats`：服务器总数〔不含已退役〕/ 在线 / 离线·失联〔服务中但心跳断了〕/ 高负载〔CPU 红档 > 85%，与占用条同口径〕/ 在役节点〔各台在役数之和〕，不随筛选变，手机两列），下面是搜索框（名称、地区、IP、主机名、备注，多词都要命中）+ 状态分段（全部 / 在线 / 离线 / 草稿 / 维护 / 已退役），筛选与搜索写在地址 `?f=`、`?q=`（`infra.ts` 的 `filterServers`、`parseServerFilter`、`serverMatchesFilter`；在线 / 离线只看服务中的，按心跳判；「全部」不带搜索词时藏已退役）；列 勾选（只有能在线升级的有）/ 服务器（StatusDot 包等宽名称点进详情、非 ready 跟状态 Tag、可升级 Tag、副行 `infra.serverSubtitle`、`status_reason` 与心跳过期提示 `infra.serverNotes`、下一步 `serverNextStep`、升级状态行）/ 负载（CPU、内存、磁盘三条）/ 节点（在役 n / 容量 c + 最多 2 个节点 chip，多的「+N」）/ 心跳（`heartbeatLabel`，ready 但断了标红）/ 操作；操作格只放当前最该做的一个按钮（没接入的草稿「安装令牌」、已接入的草稿「新建节点」），其余进「⋯」菜单（打开详情、安装令牌、新建节点、标记维护 / 恢复服务、删除〔红，不能删时灰着写原因 `serverDeleteBlock`〕）。表容器不设 `overflow`，免得裁掉菜单。底部写「共 N 台服务器 · M 台在线」（筛选时「显示 X / 共 N 台」）。窄于 960 表头撤掉，一台一块：名称与操作一行，下面是负载与节点。权限组页仍是卡片网格，沿用 `infra.module.css` 的 `.cards` / `.card`。
- 服务器列表的「升级与通道覆盖」筛选（2026-11-10）：统计与现有行同一数据源，可升级 / 升级异常（最近任务 failed、rolled_back、timed_out）/ 仅 gRPC / 备用通道在用；筛选写地址 `coverage`。`configured_transports` 是节点在线时自报的已配置通道种类，旧节点为空时写「通道配置未上报」，不猜它一定没配；「备用通道已配置」只代表有地址，不代表逐条验收过；当前 `transport` 是 WebSocket 或 HTTPS 才写「备用通道接管中」。机器列表同样显示每台配置情况。没有全局告警或真实测速，不把这项统计当客户端验收。
- 在线升级（10-20）：卡片副行照旧带 agent 版本，可升级时下面一行 info Tag「可升级到 vX」，卡片头最前面出勾选框（只在 `upgrade.available` 且列表里有目标版本时）；勾选后 kit BulkBar 替换顶部说明，动作「升级到 vX（N 台）」→ ConfirmModal「开始升级」，文案 `infra.upgradeConfirmBody`（会重启这些服务器上的全部节点、3 分钟连不上自动装回旧版、整个过程约几分钟）。勾选集合每次渲染经 `pruneUpgradePicks` 去掉已不能升的。`POST v1/servers/upgrade` 要重认证与幂等键（`useUpgradeServers`），结果逐台 toast（`upgradeResultToast`）。不能升且原因值得说时（不是未就绪、离线、已最新、升级中）卡片 note 写「不能在线升级：…」（`upgradeBlockNote`）；最近一次升级状态行 `lastUpgradeLine`（已升级超过 24 小时不显示），详情右栏「最近一次升级」用 `lastUpgradeDetail` 加时间。原因码中文表 `UPGRADE_REASON_TEXT` 与后端同一张，`infra.test.ts` 逐码钉住。详情页不做升级按钮。
- 服务器详情是整页 `/nodes/servers/<id>`（`ServerDetailPage.tsx`）：页头名称 + 状态，副行同卡片；主栏占用（没数据时 `infra.meterEmptyText`：没接入「装好 agent 后这里显示占用」，已接入「还没收到占用数据：agent 每分钟上报一次，稍后再看」；卡片同口径）与这台服务器上的节点（用节点列表按 `server_id` 过滤，`infra.serverNodeLines`，没有就「没有在役节点」）；右栏键值（含 `status_reason`、心跳）；改名称 / 容量 / 备注照旧弹窗；退役与删除用 DangerRow（不能删时禁用说明）。
- 服务器只有 draft / ready / draining / maintenance / retired 五态；卡片「标记维护」发 `draining`（显示「维护中」），maintenance 是进一步停机；草稿没有「投入服务」快捷按钮（后端进 ready 要有在役节点，草稿在节点「上线」时自动投入服务），改写一句下一步 `infra.serverNextStep`：没接入「还没接入：签发安装令牌，在机器上用 root 执行」，已接入且 90 秒内有心跳「已接入：新建节点或把节点绑到这台，节点上线时这台自动投入服务」，另有心跳断了 / 从没心跳两句；草稿的心跳按 `last_heartbeat_at` 自己判（后端 `heartbeat_online` 只对 ready 为真）。没接入的草稿「安装令牌」是主按钮，已接入的草稿多一个「新建节点」。服务器详情页头的动作与卡片一致（快捷状态、安装令牌、新建节点、编辑）。退役要先标记维护；`infra.ts` 与 mock 的状态边表照后端 `serverStatusTransitions` 原样写，`infra.test.ts` 逐边钉住。
- 服务器删除只许草稿或已退役；名下节点不拒绝而是级联静默（身份吊销、摘掉 `server_id`），文案按此改写了设计稿的「先迁移或删除」。
- 安装令牌固定传 `ttl_minutes: 30`（后端缺省 20）。
- 服务器详情的「机器」段（`ServerInstances.tsx`，节点段与退役 / 删除之间）：列出这台服务器下接入的机器（主机名或接入地址、系统 / 架构 / 版本、心跳、证书到期、在线 / 离线 / 已吊销 / 未接入），「加一台机器」签 `join: true` 的安装令牌并弹同一个安装弹窗（标题「在要加进 X 的新机器上执行」），每台有效机器有「吊销」（确认框，重认证由 api 层接管）；已退役的服务器不给加。在线的机器在附加行写这台自己的节点汇总（`infra.instanceNodesLabel(i.nodes)`：「节点 运行 x/y · 降级 n · 没起来 n · 配置落后 n · 装不上 n」，非零才写，面板没让这台跑节点时不写），与证书到期同一行；离线不写（数据是它离线前报的）。说明里写清用哪台由 DNS 或转发面板决定。后端口径见 `module-node.md`「服务器多实例接入」。假后端在 `dev/mock/admin/nodes-infra.ts`。
- 叫法（10-21 统一）：后台签发的是「安装令牌」（动作一律说「签发安装令牌」，按钮「安装令牌」「添加并签发安装令牌」），在机器上用 root 执行的是「安装命令」（令牌就在命令里）；不说「生成安装命令」「注册」。Go 的 `serverNotEnrolledMsg` 与假后端副本同一说法。
- 添加服务器弹窗顶部写「不用填 IP：机器接入后，地区、IP、系统与规格会自动回填。」（10-21 测试员以为漏了 IP 栏），页脚只留重新验证一句；服务器卡片「在役 N / 容量 M」悬停解释两个数。
- 权限组卡片（`PoolsTab.tsx`）没绑套餐时写「没有绑定套餐，暂时不服务任何用户」；「新建权限组」「添加服务器」都在 PageActions。
- 签安装令牌在服务器卡片与服务器详情页头（`serverActions.ts` 的 `useIssueServerToken`，`v1/servers/:id/bootstrap-token`），签好后弹安装弹窗（`InstallModal.tsx`；第 1 步一条安装命令，自动换行不横向滚动，令牌就在命令里、脚本不另要；第 2 步「新建节点（预选这台）」跳 `?new=`；关闭即不再显示，别再加「粘贴令牌」那一步）；节点详情「身份与操作」只显示节点 ID、身份、证书指纹（`identity.fingerprint_sha256`）与服务器待用令牌数，不签发令牌、没有单节点令牌（10-14 删了 `v1/nodes/bootstrap-token` 与 UniProxy 服务端令牌）。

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
- 列表行的标签、本周期用量、中转条数、ECH 在 `NODE_LINE_FIELDS` 里，靠 react-query 的结构共享保持引用；超限（`traffic.exceeded_at`）标「超限」代替「不下发」，原因文案仍取后端 `delivery_note`。
- 标签只在后台用（列表筛选、批量修改），门户与订阅都不显示（用户 2026-10-14 定）；中转没有自己的标签，界面上不说「继承标签」。
- 标签筛选精确、区分大小写（与后端 `tags @> [tag]` 一致），搜索词不搜标签（与服务端 `q` 同一组字段）；超过一页时 `tag` 交给服务端。
- 批量修改（`NodeBatchEdit.tsx`）每项勾选才进 `set`；后端整批一个事务，出错文案已带节点名，原样 toast。
- 列表行内启用 / 停用开关（2026-11-03，照 Xboard 节点列表的「显示」开关；`NodesTab.tsx` 状态格，纯函数 `logic.ts` 的 `rowToggle`）：只有在役（开）与已停用（关）的节点有；草稿要走详情页头的「上线」（有检查与提示），退役不可逆，两者没有开关、留同宽空位。点一下就提交，走与批量启停同一个接口 `POST v1/nodes/status:batch`（单个 item，带该行的 `row_version`，意图键 `useIntentKey`），成功 toast「已启用 / 已停用 X」并刷新列表，失败回原样；没绑服务器的停用节点开关置灰写原因。排序模式下不显示开关。11-10 起成功的 toast 带「撤销」（`ui/Toast` 的 `action`，6 秒）：点了用刷新后列表里这一行的 `row_version` 再切回去（`undoToggleRef`），别人同时改过就按 409 原话提示。守卫：`rowToggle.test.ts`。
- 列表行末「详情」文字按钮 + 「⋯」菜单（2026-11-03 加菜单，2026-11-10 第 3 批把「详情」露出来，最后一列 84 宽，`NodesTab.module.css` 的 `.rowLink` 手机隐藏）：菜单（`nodeRowEntries`，列表渲染时滤掉 `detail` 项，详情页等别处仍可用完整清单）剩 复制节点（没配协议的草稿灰着写原因，复制弹窗 `NodeCopyDialog` 与详情页头的按钮共用、由列表管开合）/ 允许或关闭独立售卖 / 身份与操作（跳到绑定、退役所在页签）。启停有行内开关，上线、绑定、退役要检查与确认，留在详情页。状态列因此加宽到 184 并不换行。

- 服务器列表操作格（2026-11-10 后台重做第五批）：条件主按钮（安装令牌 / 新建节点）之后是「详情」文字按钮（`infra.module.css` 的 `.rowLink`，≤639 隐藏，名称本身仍可点进详情），再是「⋯」；菜单里不再有「打开详情」，剩 安装令牌 / 新建节点 / 标记维护或恢复 / 删除。
- 订阅附加设置卡（信息节点、协议前缀、每小时拉取上限）改完即存（2026-11-04，`subscription.ts` 的 `extrasAutoBuild`）；订阅域名与模板不变。
- 列表行两行高（2026-11-09 后台 UI 第 1 批）：节点格第一行 地区码（名字自带国旗 emoji 时不再重复，`startsWithFlag`；Windows 把国旗画成两个字母）+ 名字 + 标签 / +N / ECH / 独立售卖（`.tagsInline`，放不下就裁掉）；第二行 协议小标签 + 地址（省略，悬停全文）+「+N 中转」。原来名字下面单独一行标签（`.nsub`）删了。服务器列表的负载列改成三项横排（`Meters compact`：每项上一行「标签 百分比」、下一行细条），负载列 minmax(210px, 1.2fr)；服务器详情仍是三行竖排。
- 长页面压短（2026-11-09 后台 UI 第 2 批）：权限组卡片只列前 12 个节点（`PoolsTab.tsx` 的 `PoolMembers`），多的写「展开其余 N 个」、点开可收起（一组 100 多个节点全铺开时整页四千多像素）；服务器列表名称格下的副行（`.ssub`）与提示行（下一步、`serverNotes`、升级状态，`.snote`）都一行省略、悬停看全文。
