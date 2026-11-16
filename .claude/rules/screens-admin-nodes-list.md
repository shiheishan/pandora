---
paths:
  - "panel/frontend/src/admin/screens/nodes/NodesTab*"
  - "panel/frontend/src/admin/screens/nodes/diagnose*"
  - "panel/frontend/src/admin/screens/nodes/NodeBatchEdit*"
  - "panel/frontend/src/admin/screens/nodes/rowToggle*"
  - "panel/frontend/src/admin/screens/nodes/StandaloneSale*"
  - "panel/frontend/src/admin/screens/nodes/nodes.module.css"
---

# 后台 · 节点：列表

- 独立售卖（2026-11-06）：节点列表「⋯」菜单（11-07 起；原先是状态格里的蓝色链接，把状态格挤爆）与访问编辑区共用 `StandaloneSale.tsx`（`useToggleStandaloneSale` 给列表菜单用，`StandaloneSale` 按钮给访问编辑区用），PATCH 只带 `row_version` 与 `allow_standalone_sale`，普通节点 PATCH 不带幂等键。开了的节点在名称下标「独立售卖」小标签。关闭只停新套餐所属商品的销售，不删除商品或授权；遗留无套餐商品不受此开关影响。价格与销售配置放在套餐详情 `/plans/<id>/nodes`。行 memo 包含 `row_version` 与开关，避免按钮提交旧版本。
- 列表版面（11-07，用户给了 Xboard 节点列表与一张被裁掉的菜单截图，说「UI 问题很大」）：列 = 勾选 / 节点（协议小标签 + 地址 + 标签）/ 服务器 / 权限组（最多 2 个 + 「+N」）/ 在线人数 / 24h 流量 / 诊断 / 启用开关 / 状态 / 「⋯」（11-07 用户定「不需要展示负载，需要显示在线人数」：负载列删了，CPU 过高仍由「诊断」列与节点详情的 CPU 格说；在线人数是这页最要紧的读数，数字 15px 加粗，在线节点没人时写「0」、不在线或未上线写「—」，下面小字写「N 台设备」〔`logic.onlineDevicesLabel`，在线 IP 数〕；数据源仍是后端 `online_users`，口径见下面「在线用户」一条）；原来的「协议」独立列并进名称下的小标签，状态格里的开关、状态、独立售卖链接、菜单拆成三个独立网格列（`.stateCell` 是 `display: contents`），不再 300 宽堆在一起。行菜单四项：打开详情 / 复制节点 / 允许或关闭独立售卖 / 身份与操作。**菜单被裁**：行有 `content-visibility: auto`（1000 行性能用），它自带绘制裁剪，菜单会被本行底边裁掉；菜单打开时（`aria-expanded='true'`）该行放开为 `visible`，表格盒在菜单打开时 `min-height: 300px`，最后 3 行（`rows.length > 6`）菜单向上弹。
- 节点列表一次取 1000 条并总带 `include_retired=1`：「全部」里藏掉已退役是前端筛选的事，刚退役的节点详情页还要能继续显示。
- 列表的筛选 `f`、搜索 `q`、标签 `tag` 都在地址查询串里（`logic.parseNodeFilter`；`f=cert` 是仪表盘「证书要处理」链过来的筛选：不是新的 Segmented 选项，筛选栏多一个可清除的「证书异常 ×」chip，本地模式走 `logic.certAttention`（与后端 `CertAttention*Cond` 同口径：在役、报过证书状态、失败或 IP 2 天 / 域名 14 天内到期），服务端模式原样传 `state=cert`，空状态「没有证书要处理的节点」；replace 回写，搜索框本地状态 + 300ms 防抖写回）；勾选后实心 BulkBar（kit）替换筛选行；标签筛选是 Menu；页脚常驻「共 N 个节点 · M 个在线」（`logic.nodeCounts`），超过一页走服务端分页时换成 `<Pager inline>`；「新建节点」在 PageActions；≤639 次要列隐藏，名称下折一行摘要。
- 列表「诊断」列（2026-11-02，`diagnose.ts`）：把状态、运行、证书、下发、流量合成一句话加一个下一步链接，健康节点留空；优先级 草稿 → 未绑服务器 → 心跳超时 → 运行失败 → 流量超限 → 未入池 → 证书异常 → 降级 → 后端不下发（`noteHead` 取 `delivery_note` 第一句，完整说明悬停）→ 待生效 → 流量 ≥ 90% → CPU > 85%；停用与退役不诊断。状态格因此只留状态点与「草稿 / 排空中」小字，不再叠「不下发 / 超限 / 运行 / 证书」标签（换掉就删旧的）。原因文字来自后端与 `runState` / `certBadge`，这里只排优先级、挑下一步；新增诊断项加进 `diagnose.ts` 并在 `diagnose.test.ts` 钉住顺序。手机上诊断折到名称下一行。行字段 `server_id`、`pool_id` 已加进 `NODE_LINE_FIELDS`。
- 节点详情顶部状态横幅（2026-11-03，`diagnose.ts` 的 `bannerOf`，每个页签都显示）：用大白话说「现在怎么样、点哪里」——正常服务中（在线人数、权限组）/ 已停用 / 已退役 / 诊断出的那一条（标题 + 说明 + 下一步链接）。颜色 ok / warn / danger / info / neutral；说明文字尽量短，后端的长句放不下就在 `diagnose` 里写短说明。与列表「诊断」列同一套 `diagnose`，不另写判断。
- 批量启停整批有一条非法后端就整批 409，所以只提交能转的，其余计数告诉管理员（`batchPlan`）。
- 列表行的标签、本周期用量、中转条数、ECH 在 `NODE_LINE_FIELDS` 里，靠 react-query 的结构共享保持引用；超限（`traffic.exceeded_at`）标「超限」代替「不下发」，原因文案仍取后端 `delivery_note`。
- 标签只在后台用（列表筛选、批量修改），门户与订阅都不显示（用户 2026-10-14 定）；中转没有自己的标签，界面上不说「继承标签」。
- 标签筛选精确、区分大小写（与后端 `tags @> [tag]` 一致），搜索词不搜标签（与服务端 `q` 同一组字段）；超过一页时 `tag` 交给服务端。
- 批量修改（`NodeBatchEdit.tsx`）每项勾选才进 `set`；后端整批一个事务，出错文案已带节点名，原样 toast。
- 列表行内启用 / 停用开关（2026-11-03，照 Xboard 节点列表的「显示」开关；`NodesTab.tsx` 状态格，纯函数 `logic.ts` 的 `rowToggle`）：只有在役（开）与已停用（关）的节点有；草稿要走详情页头的「上线」（有检查与提示），退役不可逆，两者没有开关、留同宽空位。点一下就提交，走与批量启停同一个接口 `POST v1/nodes/status:batch`（单个 item，带该行的 `row_version`，意图键 `useIntentKey`），成功 toast「已启用 / 已停用 X」并刷新列表，失败回原样；没绑服务器的停用节点开关置灰写原因。排序模式下不显示开关。11-10 起成功的 toast 带「撤销」（`ui/Toast` 的 `action`，6 秒）：点了用刷新后列表里这一行的 `row_version` 再切回去（`undoToggleRef`），别人同时改过就按 409 原话提示。守卫：`rowToggle.test.ts`。
- 列表行末「详情」文字按钮 + 「⋯」菜单（2026-11-03 加菜单，2026-11-10 第 3 批把「详情」露出来，最后一列 84 宽，`NodesTab.module.css` 的 `.rowLink` 手机隐藏）：菜单（`nodeRowEntries`，列表渲染时滤掉 `detail` 项，详情页等别处仍可用完整清单）剩 复制节点（没配协议的草稿灰着写原因，复制弹窗 `NodeCopyDialog` 与详情页头的按钮共用、由列表管开合）/ 允许或关闭独立售卖 / 身份与操作（跳到绑定、退役所在页签）。启停有行内开关，上线、绑定、退役要检查与确认，留在详情页。状态列因此加宽到 184 并不换行。
- 列表行两行高（2026-11-09 后台 UI 第 1 批）：节点格第一行 地区码（名字自带国旗 emoji 时不再重复，`startsWithFlag`；Windows 把国旗画成两个字母）+ 名字 + 标签 / +N / ECH / 独立售卖（`.tagsInline`，放不下就裁掉）；第二行 协议小标签 + 地址（省略，悬停全文）+「+N 中转」。原来名字下面单独一行标签（`.nsub`）删了。服务器列表的负载列改成三项横排（`Meters compact`：每项上一行「标签 百分比」、下一行细条），负载列 minmax(210px, 1.2fr)；服务器详情仍是三行竖排。
- 长页面压短（2026-11-09 后台 UI 第 2 批）：权限组卡片只列前 12 个节点（`PoolsTab.tsx` 的 `PoolMembers`），多的写「展开其余 N 个」、点开可收起（一组 100 多个节点全铺开时整页四千多像素）；服务器列表名称格下的副行（`.ssub`）与提示行（下一步、`serverNotes`、升级状态，`.snote`）都一行省略、悬停看全文。

> 从 `screens-admin-nodes.md` 拆出，按路径单独加载，文字未改。
