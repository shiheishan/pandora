---
paths:
  - "panel/frontend/src/admin/screens/nodes/**"
---

# 后台 · 节点路由、路由组、权限组与订阅下发

- 生效顺序：规则 节点私有 → 所在各路由组（按 sort_order）→ 全局；出站同名时更具体的范围覆盖（节点 > 组 > 全局）。节点私有或组里的兜底规则会遮住全部全局规则，提示文案要按此写。
- 全局路由在本地编辑，「发布到全部节点」一次 PUT 带 `expected_revision`（全局配置没有行版本，revision 由后端给），要 reauth 与幂等键；revision 冲突时刷新。
- 全局与路由组共用 `ScopeRouting.tsx` 的 `ScopeRoutingEditor`，规则行编辑复用 `NodeRouting.tsx` 导出的 `RuleRows`，不要另写一套编辑器。
- 出站引用按 tag 原样精确比较（区分大小写，与后端和 pdnd 同口径）：删出站前先拦仍被规则引用的；仍被节点私有规则引用的全局出站只有后端知道，靠 409 原文就地提示。
- 路由页（10-16 设计稿）：顶部范围页签（FilterTabs：全局 + 各组「名称 · 成员数」），「新建路由组」在页头 PageActions；下面上下两段，先「出站」（标签｜类型｜地址｜删除，地址由 `routing.ts` 的 `outboundAddress` 取 settings 的 server 与 server_port）再「规则」，底部发布行。页面级说明（生效顺序等）只放 `PAGE_HELP['nodes:routing']`。
- 出站只能添加和删除，没有编辑弹窗、不能改名；内置 direct / block 只读。添加表单（11-08，`OutboundFields.tsx`，全局 / 路由组 / 单节点三处共用）：标签 + 类型（SOCKS5 / HTTP / HTTPS / Shadowsocks）+ 服务器、端口、用户名、密码，HTTPS 另有 SNI 与「跳过证书校验」；顶上可粘贴 `socks5://用户:密码@主机:端口`、`http://`、`https://` 链接一键填好（`outboundProxy.ts` 的 `parseProxyLink`，百分号编码按 URL 解码，必须写端口，`#备注` 当标签；**不能用 `URL` 类解析**：Chromium 对非特殊协议返回空主机，http/https 又吞默认端口，守卫在 `outboundProxy.test.ts`）。HTTPS 在库里是 `type=http` 加 `tls: true`（及 `server_name`、`insecure`），socks5 存成 `type=socks`，键名就是节点端 `pdnd/outbound` 读的那几个（`Server`、`ParseTLS`），守卫是 `pdnd/outbound/form_settings_test.go` 用真实回环代理走完整握手。表单只改自己管的键，别的键（alpn 等）原样保留；嵌套 tls 对象、Shadowsocks、非法 JSON 退回 JSON 框，「高级设置（JSON）」折叠可手改。类型只给节点端能拨的 socks / http / shadowsocks（后端 `routingOutboundTypes` 同口径，别的类型 422）；库里遗留的不支持类型只读显示「x（节点端不支持）」，不自动删，要改配置先删掉它。
- 路由组只有名称：新建弹窗与「改名」只填名称，「删除路由组」在组页面底部发布行右侧；不做说明、排序、成员管理的前端入口；成员只在节点侧改（节点详情「设置 › 路由」的编辑弹窗，`PUT v1/nodes/:id/route-groups`），组侧整组替换 `PUT v1/route-groups/:id/members` 10-21 已删。
- 新规则插在兜底之前；兜底必须是最后一条启用的规则。匹配类型只给域名后缀、IP 段、兜底；库里旧类型（域名、端口、网络、来源）的规则只读显示、matcher 原样保存。启用与备注不在界面编辑，保存时原样带回。「添加规则」放段头（`AddRuleButton`，`RuleRows inlineAdd={false}`）。规则行有表头（# / 匹配类型 / 内容 / 出站 / 备注 / 顺序），备注列只读、≤639 隐藏。
- 路由组的写（改组内路由、删组、改名）影响多个节点：要 reauth 与幂等键，带组的 `row_version`，冲突刷新，引用冲突 409 原文就地提示。
- 节点详情里改所属组（`PUT v1/nodes/{id}/route-groups`）带节点 `row_version`，与单节点路由同级，不要 reauth、不带幂等键。
- 权限组「仅限用户组」：名单变了才带 `allowed_user_group_ids`（带了就要 reauth），存后连用户组列表一起失效。
- 权限组删除：有节点或套餐时前端直接禁用并说明，其余阻碍（模板、发布记录、未用令牌）只有后端知道，靠 409 文案。
- 权限组的 `region` 在界面上叫「备注」（卡片显示「标识 · 备注」）；编辑时保留状态下拉（启用 / 排空中 / 已停用）。线路按套餐绑定、在套餐页管，权限组页只读列出绑定的套餐名，不管套餐版本。

## 订阅下发
- 最初三段，后来又加了导入页统计、伪装域名、DoH 密钥（各见下面单独一条），页面自上而下是：附加设置（两个开关 + 每小时拉取上限输入 + 段内保存；部分更新只发改了的键，上限前端校验 `fetchLimitError` 与后端同文案，422 标在输入框上；保存后下一次拉取就生效，不再是 30 秒）→ 订阅模板 → 订阅域名；页面级说明放 `PAGE_HELP['subscription']`（11-10 起模块键是 `subscription`）。
- 订阅模板与订阅域名都是 Card 里带表头的 Table（模板：客户端 / UA 关键词 / 格式；域名：域名 / 作用范围 / 移除）。
- 订阅模板只读：`subscription.ts` 的 `CLIENT_FORMATS` 列「客户端 → 格式」，与后端 `render.DetectFormat` 同口径（后端改判断顺序或关键词要同步）；不调模板接口，没有编辑、预览、恢复内置、设为默认。Surge 与 Quantumult X 各占一行（2026-10-29 起有专有格式，旧口径「不出现 Surge」作废）。
- 伪装域名（2026-11-03，`CoverHosts.tsx`，放在订阅域名下面；纯函数与 schema 在 `coverForm.ts`，文件名不能与组件只差大小写）：一张 Card，上面一行「入口地址 + 伪装域名 + 保存」，下面说明与表（入口地址 / 伪装域名 / 移除）。`GET v1/node-cover-hosts`；保存是 `PUT v1/node-cover-hosts/:address`（同一地址再保存就是改写），移除是 `DELETE`，两者都要重认证、没有幂等键（Go 路由上没挂幂等中间件）。本地校验 `checkCoverForm` 与 Go 的 `service/covers.go`、库里 CHECK 同一口径（地址收 IPv4 或 IPv6 字面量，域名是小写点分域名；同一域名可各挂一个 IPv4 与一个 IPv6，同一地址族里重复才 409），422 的 `fields.address` / `fields.cover_host` 标到对应输入框，伪装域名已被别的地址用时回 409 原文（toast）。界面要讲清三件事：只对 Clash Meta 和 sing-box（内核 1.12 及以上的官方客户端）生效；同一入口地址上的节点和中转线路共用一个伪装域名；改写或移除后已拉取过订阅的客户端要更新订阅才能连上（私有 DoH 对旧域名回 NXDOMAIN）。移除要确认。手机上（≤639）入口地址列收起、挪到伪装域名下面一行（`hideOnMobile` + 全局类 `m-only`），长域名折行，不出横向滚动。后端口径见 `module-node.md`、`subscription-render.md`、`module-subscription.md`。假后端 `dev/mock/admin/node-cover-hosts.ts`，守卫 `tests/mock-admin-node-cover-hosts.test.ts`；审计动作 `node.cover_host_put` / `node.cover_host_delete` 与资源类型 `node_cover_host` 已进 `security/logic.ts`。
- 订阅域名平铺：接口仍是分组整份替换（`PUT v1/subscription-domains`，要 reauth），`domainGroups.ts` 的 `flattenDomains` 按组展开、作用范围取所在组的用户组；添加框旁有「作用范围」下拉（`domainScopeOptions`：每个现有组一项；没有缺省组时最前面是「缺省（新建）」；初值 `defaultScopeValue`），选了组就加进那个组（`addDomainBody` 的 `groupId`），否则加进缺省组（没有就新建「缺省」组），权重 1；移除组里最后一个域名时整组删除，先确认。其余组的名称、缺省、权重、用户组原样带回。不显示权重、分数、健康状态。
- 导入页统计（2026-11-03，`ImportStats.tsx`，放在订阅下发页最下面；纯函数与 schema 在 `importStatsModel.ts`，不能叫 `importStats.ts`：与组件只差大小写）：一张 Card，标题「订阅导入页」，右上范围下拉（7/14/30 天，查询键带范围、`placeholderData` 保留上一份不闪），上面一句总览（打开次数、点了导入或复制的占比），再是「设备」「一键导入点的 App」两列占比，最下是每日表（日期 / 打开 / 一键导入 / 复制链接）。`GET v1/subscription-import-stats?days=`；日期按站点时区。假后端在 `dev/mock/admin/subscription-domains.ts`。
- DoH 密钥（2026-11-11，`DohKeys.tsx`，放在订阅下发页最下面，在伪装域名卡与导入页统计之后；schema 与纯函数在 `dohKeyModel.ts`，不能叫 `dohKeys.ts`：与组件 `DohKeys.tsx` 只差大小写，Windows 上会撞成同一个文件、tsc 报 TS1149）：一张 Card「DoH 密钥」，上面一行「名称 + 备注 + 每小时上限 + 新建密钥」，下面是表（名称〔带 `…末4位` 与备注〕/ 每小时上限 / 最近使用 / 状态 / 编辑·吊销）。`GET|POST v1/doh-keys`、`PATCH v1/doh-keys/:id`（只改备注与上限，经 `api.request(…, { method: 'PATCH' })`，`api` 没有 `patch` 方法）、`POST v1/doh-keys/:id/revoke`（204，schema 用 `z.undefined()`），都只要登录：没有重认证、没有幂等键（Go 路由上没挂，重名靠库唯一约束回 409）。本地校验 `checkDohKeyForm` 与 Go 的 `normalizeDoHKeyInput` 同文案（名称必填最多 40 字、备注最多 200 字、上限 1–1000000，留空发 0 取缺省），上限最大值与缺省值取列表接口的 `limit.max`、`limit.default`，不写死；422 的 `fields.label|note|limit_per_hour` 标到对应输入框，409（重名、已吊销）显示在新建行下方或 toast。**新建成功后弹一次性明文窗**（`RevealModal`，`dismissible={false}`：不能点遮罩或按 Esc 关，只能点「我已保存，关闭」），里面是 DoH 链接、备用链接、密钥，各带 `CopyButton`；没配 DoH 对外地址时 `url` 为空串，窗里改写成怎么拼；关掉就再也看不到明文。吊销要确认（立即生效、不能恢复），已吊销的行灰标签「已吊销」且没有操作。手机上（≤639）上限与最近使用两列收起，挪到名称下一行（`hideOnMobile` + 全局类 `m-only`）。页面说明在 `PAGE_HELP['subscription']` 的「DoH 密钥」条。后端口径见 `module-subscription.md`「站点级 DoH 密钥」。假后端 `dev/mock/admin/doh-keys.ts`（种子一把使用中、一把已吊销；请求体照 Go 拒多余字段），守卫 `tests/mock-admin-doh-keys.test.ts` 与 `dohKeyModel.test.ts`；审计动作 `subscription.doh_key_created|updated|revoked` 与资源类型 `subscription_doh_key` 已进 `security/logic.ts`（Go 侧 `TestAuditActionsMatchFrontend` 双向比对）。
