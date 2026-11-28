---
paths:
  - "panel/frontend/src/admin/screens/nodes/Server*"
  - "panel/frontend/src/admin/screens/nodes/serverActions.ts"
  - "panel/frontend/src/admin/screens/nodes/serverBanner*"
  - "panel/frontend/src/admin/screens/nodes/InstallModal*"
---

# 后台 · 服务器（节点与服务器页的服务器部分）

> 节点部分在 `screens-admin-nodes.md`。

- 服务器详情顶部同样有状态横幅（2026-11-03，`serverBanner.ts`）：运行正常 / 还没接入（按钮签发安装令牌）/ 节点端还没连上面板 / 心跳超时 / 有节点不会下发 / 已接入还没投入服务（链到新建节点）/ 维护中 / 已退役。横幅组件是节点、服务器、用户详情共用的 kit `StatusBanner`（`admin/kit/StatusBanner.tsx`）（链接或按钮两种下一步）。它取代了详情「占用」下面原来的下一步与提示 Callout（`serverNextStep`、`serverNotes` 现在只剩服务器卡片在用）。新增服务器状态说法改 `serverBanner.ts` 并在 `serverBanner.test.ts` 钉住。
- 服务器列表（`ServersTab.tsx`，11-07 起由卡片网格改成一行一台的表，照 Xboard 服务器管理；用户说「UI 问题很大」）：最上面一排统计卡（`ui` 的 `StatStrip`，纯函数 `infra.ts` 的 `serverStats`：服务器总数〔不含已退役〕/ 在线 / 离线·失联〔服务中但心跳断了〕/ 高负载〔CPU 红档 > 85%，与占用条同口径〕/ 在役节点〔各台在役数之和〕，不随筛选变，手机两列），下面是搜索框（名称、地区、IP、主机名、备注，多词都要命中）+ 状态分段（全部 / 在线 / 离线 / 草稿 / 维护 / 已退役），筛选与搜索写在地址 `?f=`、`?q=`（`infra.ts` 的 `filterServers`、`parseServerFilter`、`serverMatchesFilter`；在线 / 离线只看服务中的，按心跳判；「全部」不带搜索词时藏已退役）；列 勾选（只有能在线升级的有）/ 服务器（StatusDot 包等宽名称点进详情、非 ready 跟状态 Tag、可升级 Tag、副行 `infra.serverSubtitle`、`status_reason` 与心跳过期提示 `infra.serverNotes`、下一步 `serverNextStep`、升级状态行）/ 负载（CPU、内存、磁盘三条）/ 节点（在役 n / 容量 c + 最多 2 个节点 chip，多的「+N」）/ 心跳（`heartbeatLabel`，ready 但断了标红）/ 操作；操作格只放当前最该做的一个按钮（没接入的草稿「安装令牌」、已接入的草稿「新建节点」），其余进「⋯」菜单（打开详情、安装令牌、新建节点、标记维护 / 恢复服务、删除〔红，不能删时灰着写原因 `serverDeleteBlock`〕）。表容器不设 `overflow`，免得裁掉菜单。底部写「共 N 台服务器 · M 台在线」（筛选时「显示 X / 共 N 台」）。窄于 960 表头撤掉，一台一块：名称与操作一行，下面是负载与节点。权限组页仍是卡片网格，沿用 `infra.module.css` 的 `.cards` / `.card`。
- 服务器列表排版（2026-11-26，用户说「UI 乱七八糟」）：操作列固定 220px（各行列对齐，不再随按钮多少变宽）；勾选框只在悬停、聚焦或已勾选时显示（左缘不参差）；「可升级」Tag 只写「可升级」，版本在悬停里；「备用通道已配置」是常态不再出 Tag（异常的仅 gRPC、未上报、接管中照出）；节点 chip 竖排完整显示不截断。同日第二批：「升级与通道覆盖」分段并进搜索与状态筛选同一行（宽屏靠右，`.sfCoverage`），选了勾选后整行换成批量条；其「全部 N」与顶部统计同口径不含已退役；行 `min-height: 88px`（表头除外），有告警的行仍按内容撑高。
- 服务器列表的「升级与通道覆盖」筛选（2026-11-10）：统计与现有行同一数据源，可升级 / 升级异常（最近任务 failed、rolled_back、timed_out）/ 仅 gRPC / 备用通道在用；筛选写地址 `coverage`。`configured_transports` 是节点在线时自报的已配置通道种类，旧节点为空时写「通道配置未上报」，不猜它一定没配；「备用通道已配置」只代表有地址，不代表逐条验收过；当前 `transport` 是 WebSocket 或 HTTPS 才写「备用通道接管中」。机器列表同样显示每台配置情况。没有全局告警或真实测速，不把这项统计当客户端验收。
- 在线升级（10-20）：卡片副行照旧带 agent 版本，可升级时下面一行 info Tag「可升级到 vX」，卡片头最前面出勾选框（只在 `upgrade.available` 且列表里有目标版本时）；勾选后 kit BulkBar 替换顶部说明，动作「升级到 vX（N 台）」→ ConfirmModal「开始升级」，文案 `infra.upgradeConfirmBody`（会重启这些服务器上的全部节点、3 分钟连不上自动装回旧版、整个过程约几分钟）。勾选集合每次渲染经 `pruneUpgradePicks` 去掉已不能升的。`POST v1/servers/upgrade` 要重认证与幂等键（`useUpgradeServers`），结果逐台 toast（`upgradeResultToast`）。不能升且原因值得说时（不是未就绪、离线、已最新、升级中）卡片 note 写「不能在线升级：…」（`upgradeBlockNote`）；最近一次升级状态行 `lastUpgradeLine`（已升级超过 24 小时不显示），详情右栏「最近一次升级」用 `lastUpgradeDetail` 加时间。原因码中文表 `UPGRADE_REASON_TEXT` 与后端同一张，`infra.test.ts` 逐码钉住。详情页不做升级按钮。
- 服务器详情是整页 `/nodes/servers/<id>`（`ServerDetailPage.tsx`）：页头名称 + 状态，副行同卡片；主栏占用（没数据时 `infra.meterEmptyText`：没接入「装好 agent 后这里显示占用」，已接入「还没收到占用数据：agent 每分钟上报一次，稍后再看」；卡片同口径）与这台服务器上的节点（用节点列表按 `server_id` 过滤，`infra.serverNodeLines`，没有就「没有在役节点」）；右栏键值（含 `status_reason`、心跳）；改名称 / 容量 / 备注照旧弹窗；退役与删除用 DangerRow（不能删时禁用说明）。
- 服务器只有 draft / ready / draining / maintenance / retired 五态；卡片「标记维护」发 `draining`（显示「维护中」），maintenance 是进一步停机；草稿没有「投入服务」快捷按钮（后端进 ready 要有在役节点，草稿在节点「上线」时自动投入服务），改写一句下一步 `infra.serverNextStep`：没接入「还没接入：签发安装令牌，在机器上用 root 执行」，已接入且 90 秒内有心跳「已接入：新建节点或把节点绑到这台，节点上线时这台自动投入服务」，另有心跳断了 / 从没心跳两句；草稿的心跳按 `last_heartbeat_at` 自己判（后端 `heartbeat_online` 只对 ready 为真）。没接入的草稿「安装令牌」是主按钮，已接入的草稿多一个「新建节点」。服务器详情页头的动作与卡片一致（快捷状态、安装令牌、新建节点、编辑）。退役要先标记维护；`infra.ts` 与 mock 的状态边表照后端 `serverStatusTransitions` 原样写，`infra.test.ts` 逐边钉住。
- 服务器删除只许空的草稿或已退役记录；名下有任何节点就禁用并说明先用「更换机器」或改绑处理。删除不退役、不解绑节点，也不释放链式引用。
- 安装令牌固定传 `ttl_minutes: 30`（后端缺省 20）。
- 服务器详情的「机器」段（`ServerInstances.tsx`，节点段与退役 / 删除之间）：列出这台服务器下接入的机器（主机名或接入地址、系统 / 架构 / 版本、心跳、证书到期、在线 / 离线 / 已吊销 / 未接入），「加一台机器」签 `join: true` 的安装令牌并弹同一个安装弹窗（标题「在要加进 X 的新机器上执行」），每台有效机器有「吊销」（确认框，重认证由 api 层接管）；已退役的服务器不给加。在线的机器在附加行写这台自己的节点汇总（`infra.instanceNodesLabel(i.nodes)`：「节点 运行 x/y · 降级 n · 没起来 n · 配置落后 n · 装不上 n」，非零才写，面板没让这台跑节点时不写），与证书到期同一行；离线不写（数据是它离线前报的）。下面一行是这台的可选能力（2026-11-13 批 5.3，`infra.missingCapabilities` + `ServerInstances.tsx` 的 `InstanceCapabilities`）：全部支持写「可选能力全部支持」；有缺项是 `<details>`（`nodes.module.css` 的 `.caps`，警示色，键盘可展开），摘要「缺 N 项能力：A、B」，展开逐项「名称：原因与影响」；离线或清单为空不写（没有会话不猜）。能力名、中文名与原因全由后端 `capabilities` 给，前端不写文案；假后端主机器全支持、加进来的机器当旧版，文案与 Go 逐字一致。说明里写清用哪台由 DNS 或转发面板决定。后端口径见 `module-node.md`「服务器多实例接入」。假后端在 `dev/mock/admin/nodes-infra.ts`。
- 叫法（10-21 统一）：后台签发的是「安装令牌」（动作一律说「签发安装令牌」，按钮「安装令牌」「添加并签发安装令牌」），在机器上用 root 执行的是「安装命令」（令牌就在命令里）；不说「生成安装命令」「注册」。Go 的 `serverNotEnrolledMsg` 与假后端副本同一说法。
- 添加服务器弹窗顶部写「不用填 IP：机器接入后，地区、IP、系统与规格会自动回填。」（10-21 测试员以为漏了 IP 栏），页脚只留重新验证一句；服务器卡片「在役 N / 容量 M」悬停解释两个数。
- 签安装令牌在服务器卡片与服务器详情页头（`serverActions.ts` 的 `useIssueServerToken`，`v1/servers/:id/bootstrap-token`），签好后弹安装弹窗（`InstallModal.tsx`；第 1 步一条安装命令，自动换行不横向滚动，令牌就在命令里、脚本不另要；第 2 步「新建节点（预选这台）」跳 `?new=`；关闭即不再显示，别再加「粘贴令牌」那一步）；节点详情「身份与操作」只显示节点 ID、身份、证书指纹（`identity.fingerprint_sha256`）与服务器待用令牌数，不签发令牌、没有单节点令牌（10-14 删了 `v1/nodes/bootstrap-token` 与 UniProxy 服务端令牌）。
- 服务器列表操作格（2026-11-10 后台重做第五批）：条件主按钮（安装令牌 / 新建节点）之后是「详情」文字按钮（`infra.module.css` 的 `.rowLink`，≤639 隐藏，名称本身仍可点进详情），再是「⋯」；菜单里不再有「打开详情」，剩 安装令牌 / 新建节点 / 标记维护或恢复 / 删除。
- 服务器详情的「网络」段（`ServerPeerLoss.tsx`，在「机器」段之后，2026-11-19）：一句「近 24 小时整机重传 x%；去掉下面这些网段后 y%」，下面列重传最多的前 5 个客户端网段（连接数、占整机重传份额、该网段重传率）；没有数据写「还没有重传数据」。只读，无操作。假后端在 `dev/mock/admin/nodes-infra.ts`。
