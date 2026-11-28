---
paths:
  - "panel/frontend/src/admin/screens/nodes/**"
---

# 后台 · 节点与服务器

> 服务器相关条目在 `screens-admin-nodes-servers.md`。

> 再按路径拆出的小节（碰到对应源码才加载；改这些页面前先读对应文件）：
> - 节点列表（版面、筛选、诊断列、行内开关与菜单、批量、独立售卖）→ `screens-admin-nodes-list.md`（`NodesTab*`、`diagnose*`、`NodeBatchEdit*`、`rowToggle*`、`StandaloneSale*`）
> - 节点详情与向导（生命周期、绑定、运行状态与端口、补齐 Xboard）→ `screens-admin-nodes-detail.md`（`NodeDetailPage*`、`NodeForm*`、`NodeIdentity*`、`NodeOps*`、`NodeTraffic*`、`NodeECH*`、`runtime*`、`xb*` 等）

- 11-10 起侧栏拆成三项：节点（`/nodes/nodes|pools|routing`，默认节点）、服务器（`/servers`，详情 `/servers/<id>`）、订阅下发（`/subscription`）；组件都还在本目录，`screens/servers`、`screens/subscription` 只做分发。下文的 `/nodes/servers`、`/nodes/subscription` 都按新地址读，旧地址由 `LEGACY_TABS` 改写。
节点协议表单（`NodeForm.tsx` + `logic.ts`）的后端口径，改表单或 PATCH 体前必读：

- `protocol_config` 写入是整体替换（普通键缺席即删除）；读接口按名字在任意深度抹掉敏感键（`password`、`private_key`、`psk`、`mask_password`…，见 `logic.ts` 的 `REDACTED_KEYS`），PATCH 里缺席的敏感键后端按原路径补回。所以 PATCH 只在协议字段真的改了（或换了协议）才带 `protocol_config`。
- 编辑同一协议时敏感字段留空 = 不改、不带这个键（必填的也不算缺）；选填的敏感字段可点「清空」，保存前确认后显式发 `null`；换协议后端不补旧密钥，必填照常要填。
- 协议 schema 由后端 `GET v1/node-protocol-schemas` 给出（只有 stable，全部可选），表单按 `fields`（10-16 起的表单元数据：中文名、`show_if` 条件显示、`advanced` 折叠、`default` 新建预填、`placeholder`、`option_labels`）的顺序渲染，没有 `fields` 时退回 `allowed_properties`；点号路径展开成嵌套对象；422 的 `protocol_config.<键>` 先按路径再按叶子名落回字段。不要在前端硬编码协议字段。
- 隐藏的字段（`show_if` 不满足）不写进 `protocol_config`、不校验必填；「有没有改动」按两次 `toProtocolConfig` 的结果比，只改隐藏字段不算改动。布尔字段表单值是 'true' / 'false'。
- 字段说明来自 schema 的 `hints`（回落、证书目录、REALITY 多值等），不在前端写死；`property_types` 的 `list`（REALITY 的 server_name / short_id）按逗号分隔录入，一个值存字符串、多个存数组。zod 里 `property_types` 是闭合枚举，后端加新类型要同步改 `schemas.ts`，否则整份 schema 解析失败。
- 新建时的默认值来自后端 `default`（`logic.protocolDefaults`）；字段间联动只有一处：`logic.withProtocolDefaults`（VLESS + REALITY + tcp 默认 `xtls-rprx-vision`，离开该组合清掉 Vision）；表单顶部提示在 `protocolNotices`（不加密的 CDN 传输要套 CDN 或 TLS、裸 tcp 会被拒）。

- 节点只有 `serving_status` 一个状态（接口里没有 `status`）。界面只说 在线 / 离线 / 已隐藏 / 已下线（`logic.nodeState`）：draft 与 disabled 都是「已隐藏」，显示一律走 activate（`logic.canActivate`），隐藏转 disabled；retired 叫「已下线」。
- 节点是否下发给用户直接显示后端的 `delivered_to_users` / `delivery_note`（无池节点不服务任何用户），不要按 `pool_id` 另判；说明是完整句子（多数自带「不下发」），详情右栏原样显示，不加前缀。在下发但说明非空（心跳超时仍下发）时用警示色显示说明，不写「正在下发给用户」。
- 权限组卡片（`PoolsTab.tsx`）的提示由 `infra.ts` 的 `poolPlanNote` 给：绑了套餐但没有在役节点用警示色（套餐用户拿不到线路），没绑套餐用淡色（独立售卖的节点按授权单独服务）；「新建权限组」「添加服务器」都在 PageActions。
- 订阅附加设置卡（信息节点、协议前缀、Clash Meta fake-ip 模板开关〔`clash_fake_ip`，2026-11-21，全站一个、缺省关〕、每小时拉取上限）改完即存（2026-11-04，`subscription.ts` 的 `extrasAutoBuild`）；订阅域名与模板不变。
