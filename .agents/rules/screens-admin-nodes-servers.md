---
globs:
  - "panel/frontend/src/admin/screens/servers/**"
---

# 后台 · 服务器

节点与服务器页的总则在 `screens-admin-nodes.md`。

生命周期与服务器（服务器）：

- 服务器列表（`ServersTab.tsx`）一行一台：名称（圆点 + 名称 + 右端至多一个短标签 `serverRowFlag`，下一行旗 + IP）、负载、节点、心跳、操作。筛选条与节点列表同一套：搜索、`FilterTabs`（全部 / 在线 / 离线 / 维护中 / 未接入，只有「离线」「维护中」带数；几项固定，不随有没有而增减，后面的页签不左右挪）、「筛选」按钮（kit `FilterPopover`：升级与通道〔可升级、升级异常、仅 gRPC、备用通道在用〕、只看已退役的，只列有的项；选中「已退役」时页签停在「全部」，筛选条下面多一枚可去掉的标签）。名称和 IP 放不下就省略、悬停看全，不压到右边的列；手机上名称折行。负载条平时绿、> 65% 橙、> 85% 红；离线的机器退成灰色（`Meters` 的 `stale`），数是断线前最后一次上报的。`status_reason` 与心跳过期提示来自 `servers/logic.serverNotes`。
- 在线升级：卡片副行照旧带 agent 版本，行里不挂「可升级」（发版后几乎每行都是），能升级的只在筛选「可升级 N」与筛选行右端的按钮「升级 N 台到 vX」里说（一次最多 `UPGRADE_BATCH_MAX` 台；放在筛选行里，有没有、升没升完表格都不上下跳，别改回横幅）；`serial_not_newer`（节点端没变）与 `up_to_date` 一样不提示；可升级的行最前面出勾选框（只在 `upgrade.available` 且列表里有目标版本时）；勾选后 kit BulkBar 浮在面板底部，筛选行留着（右端按钮升全部，批量条升勾选的；搜索、换筛选清掉勾选），动作「升级到 vX（N 台）」→ ConfirmModal「开始升级」（`tone="danger"`，后台是长按，右端按钮同一个确认框），文案 `servers/upgrade.upgradeConfirmBody`（会重启这些服务器上的全部节点、3 分钟连不上自动装回旧版、整个过程约几分钟）。勾选集合每次渲染经 `pruneUpgradePicks` 去掉已不能升的。`POST v1/servers/upgrade` 带幂等键（`useUpgradeServers`），结果逐台 toast（`upgradeResultToast`）。不能升且原因值得说时（不是未就绪、离线、已最新、升级中）卡片 note 写「不能在线升级：…」（`upgradeBlockNote`）；最近一次升级状态行 `lastUpgradeLine`（已升级超过 24 小时不显示），详情右栏「最近一次升级」用 `lastUpgradeDetail` 加时间。原因码中文表 `UPGRADE_REASON_TEXT` 与后端同一张，`servers/upgrade.test.ts` 逐码钉住。服务器详情页头不做升级按钮；机器列表里身份有效、自己能升的机器（instance 的 `upgrade.available`，`upgrade.instanceUpgradeOffer`）行尾有「升级到 vX」，确认框同样长按（`instanceUpgradeConfirmBody`：只重启这台、同服务器的其他机器不动），发 `POST v1/servers/upgrade` 带 `instance_ids`（`useUpgradeInstance`，结果 `instanceUpgradeToast`）。
- 服务器详情是整页 `/nodes/servers/<id>`（`ServerDetailPage.tsx`）：一件事只写一处。页头名称、状态、地区、公网 IP（可复制）；横幅只在有事要处理时出现（`server-banner.ts`，正常在线回 null），进页后出过的，处理完原处换成 `SETTLED_BANNER` 不收起，外面套 `nodes/HoldBanner.tsx` 保持处理前的高度，下面不往上跳；节点、机器、网络三段等齐了一起画（`queries.settled`）；主栏依次是占用（没接入不画；已接入没数据写 `servers/logic.meterEmptyText`）、节点、机器、网络（没接入不画）、删除，段间距 32；与这台服务器上的节点（用节点列表按 `server_id` 过滤，`servers/logic.serverNodeLines`，没有就「没有在役节点」）；节点行首画旗，与节点列表同一口径；右栏只放别处没有的：心跳、节点端版本、最近一次升级、控制通道、系统、动态域名、IPv6、备注、状态说明（没横幅时才有，排最后），没有值的不列；改名称 / 容量 / 备注照旧弹窗；退役与删除用 DangerRow（不能删时禁用说明）。
- 界面状态是在线（绿）/ 离线（红）/ 维护中（橙）/ 未接入（灰），存量已退役另标（xiaobai 12-24 交主线程定）：draining 与 maintenance 不管有没有心跳都写「维护中」，因为名下节点是停的；列表、筛选、详情页头、横幅同一个词同一个颜色，都取 `servers/logic.serverStateView`；草稿不出现在界面上。
- 服务器后端只有 draft / ready / draining / maintenance / retired 五态；卡片「标记维护」发 `draining`（显示「维护中」），maintenance 是进一步停机；草稿没有「投入服务」快捷按钮（后端进 ready 要有在役节点，草稿在节点「上线」时自动投入服务），改写一句下一步 `servers/logic.serverNextStep`：没接入「还没接入：签发安装令牌，在机器上用 root 执行」，已接入且 90 秒内有心跳「已接入：新建节点或把节点绑到这台，节点上线时这台自动投入服务」，另有心跳断了 / 从没心跳两句；草稿的心跳按 `last_heartbeat_at` 自己判（后端 `heartbeat_online` 只对 ready 为真）。没接入的草稿「安装令牌」是主按钮，已接入的草稿多一个「新建节点」。服务器详情页头只有「编辑」和「⋯」菜单（安装令牌、新建节点、更换机器、换代理身份）；签发安装令牌（没接入）、新建节点（已接入的草稿）、恢复服务（维护中）由横幅给，横幅给了的菜单里不重复。退役要先标记维护；`servers/logic.ts` 与 mock 的状态边表照后端 `serverStatusTransitions` 原样写，`servers/logic.test.ts` 逐边钉住。
- 更换机器弹窗（`ServerCutoverModal.tsx`，纯函数在 `server-cutover.ts`）：先选目标机器，选了才出节点表（一个节点一行：勾选、现在的地址、新地址）和原因，确认按钮固定在弹窗底；目标以外身份仍有效的机器列在「旧机器」一段（`cutoverRevokeCandidates`），说明「吊销后上面的节点立即断开、不能恢复；想留着切回来就别勾」，勾上的随请求发 `revoke_instance_ids`。默认不勾，由运营按需勾选（`cutoverRevokeIds` 只认勾上的、且仍在候选里的）：吊销不可撤回，验收失败时还要能切回旧机器；底部提示与成功 toast 随有没有勾选换说法。
- 换代理身份弹窗（`ServerProxyRotateModal.tsx`，文案在 `proxy-rotation.ts`）：入口是服务器卡片与详情页头的「⋯」菜单；从列表打开时可多选涉事服务器（最多 20 台），宽限下拉 0 / 6 / 24 / 72 小时、缺省 24；先 dry_run 预览要换几份再长按「按住换代理身份」（`POST v1/servers/rotate-proxy-identities`，没有幂等键，登记在 `high-risk-confirm.test.ts`）。
- 服务器删除只许草稿或已退役；名下节点不拒绝而是级联静默（身份吊销、摘掉 `server_id`），文案按此改写了设计稿的「先迁移或删除」。
- 安装令牌固定传 `ttl_minutes: 30`（后端缺省 20）。
- 叫法：后台签发的是「安装令牌」（动作一律说「签发安装令牌」，按钮「安装令牌」「添加并签发安装令牌」），在机器上用 root 执行的是「安装命令」（令牌就在命令里）；不说「生成安装命令」「注册」。Go 的 `serverNotEnrolledMsg` 与假后端副本同一说法。
- 添加服务器弹窗顶部写「不用填 IP：机器接入后，地区、IP、系统与规格会自动回填。」（免得以为漏了 IP 栏），页脚只留重新验证一句；服务器卡片「在役 N / 容量 M」悬停解释两个数。
- 签安装令牌在服务器卡片与服务器详情（没接入时在横幅，其余在页头「⋯」菜单；`server-actions.ts` 的 `useIssueServerToken`，`v1/servers/:id/bootstrap-token`），签好后弹安装弹窗（`InstallModal.tsx`：一条安装命令，自动换行不横向滚动，令牌就在命令里、脚本不另要；下面一行就地显示「等机器连上来…」→「已连上 主机名 · IP」，每 3 秒问一次机器列表，连上或命令过期就停。哪台算这条命令接上的由 `logic.arrivedInstance` 判：加一台机器看名单里多出来的，接入主机器看证书换没换，都要有心跳。「新建节点」跳 `?new=` 预选这台，连上后变成主按钮。关闭即不再显示，别再加「粘贴令牌」那一步）；节点详情「身份与操作」只显示节点 ID、身份、证书指纹（`identity.fingerprint_sha256`）与服务器待用令牌数，不签发令牌、没有单节点令牌（没有 `v1/nodes/bootstrap-token` 与 UniProxy 服务端令牌）。
- 服务器详情的机器列表（`ServerInstances.tsx`）：只有一台时不重复页头和右栏写过的地址、系统、版本与心跳；离线是红点，已吊销是灰点；「加一台机器」在段标题右侧，一台都没接入时不出现；在线机器的附加行依次是节点汇总与证书到期、缺的能力、出站组健康（`servers/upgrade.ts` 的 `groupHealthLines`：按组汇总心跳里的 `outbound_groups`，同一成员任一节点报不通就算不通、保持先后；有不通的才写，展开写明哪个组哪个成员被跳过）；已吊销的机器收在名单下面的按钮里，点开接在按钮下面；能力全部支持、出站组全部正常时不写。离线机器不显示这些行。健康只来自节点端的主动探测，界面不写「延迟」之类没有的数据。
