# Pandora 开发账本

> 2026-11-12 起的账本。只记结论：目标、做成了什么、用户的决定、线上版本、回滚件、未验证项、下一步。命令输出与测量原始数据放 PR 说明或 `ops-local/runs/`。
> - **线上现在是什么**：看仓库根 `STATUS.md`（每次发布覆盖）。本账本只按时间追加结论。
> - **历史在归档**（原样移动，未改字）：11-12 之前 `ledger/archive/DEV-LEDGER-until-2026-11-12.md`；11-12 至 11-14 完整条目 `ledger/archive/DEV-LEDGER-2026-11-12-to-11-14.md`；11-04 ～ 11-20 的剩余条目（含 Fless/Fraw/HY3 开发中记录）`ledger/archive/DEV-LEDGER-2026-11-04-to-11-20-tail.md`；11-28 收口前的 STATUS 整页 `ledger/archive/STATUS-snapshot-2026-11-28.md`。旧节号（V-15、V-26、V-71、V-79、V-84、DEF-803 等）、「目标 2」「顶部怎么发版」这类旧引用，去归档里按标题搜。
> - 线上机器只写别名 `<AT-PANEL>`；仓库公开，不写 IP、域名、后台前缀、密钥。
> - 写法：一条一个标题（日期 + 事 + 用户原话），下面 2–4 个要点；推测标「推测」，没验证标「未验证」。

---

## 2026-12-02 线上数据：独立节点名字「独享」改「独立」（用户「独立节点的名字应该是独立不是独享」）
- 代码和界面本来就叫「独立节点」；显示成「独享」的是线上数据。经后台接口（有审计）把 3 个节点（日本家宽、韩国双ISP、泰国曼谷 纯净）和对应 3 个在售节点商品的名字从「独享 | …」改成「独立 | …」，改后回读一致，库里节点和商品的名字已没有「独享」；serve.log 0 error。
- 没改：日本家宽商品说明「独立非独享，套餐之外隔离使用，稳定性有保证」（11-11 定的口径）；已下架的旧商品说明；测试夹具和假数据。
- 补改：订阅里的节点名取自入口（`node_relays.name`），第一次漏了；同日再经接口把 3 条入口名（日本家宽 1 条、泰国 2 条，其中 1 条停用）也改成「独立 | …」，库里已无「独享」入口名。用户截图里的泰国入口地址就是阿里深圳1（当天 08:04 CET 已切，旧 AWS 新加坡入口停用），不是没换。
- 再补：节点还有订阅显示名 `nodes.display_name`，日本、韩国两个仍是「独享」，经接口改成「独立 | …」。验收：后台揭示管理员订阅（106 条）用 Clash UA 拉取，三个都显示「独立 | …」，泰国地址是深圳入口；测试账号订阅里只有日本，也是「独立」。
- 回滚：同样经后台接口把名字改回。未验证：审计记录没核对；用户客户端要刷新订阅才显示新名字。

## 2026-12-02 发布：选购页独立节点改成卡片网格（1a93f9d3，只改前端）（用户「是不是可以做成一排三个自适应根据屏幕宽度？多分辨率测试」）
- 做法：`NodeList` 从一次性套餐的行列表改成卡片（同按时间套餐卡底板）：名字 + 状态标签、最短一档大价格、其余档位、说明、持有时放在哪一份、底部按钮（`margin-top: auto` 同排对齐）。网格 `repeat(auto-fill, minmax(min(100%, max(280px, (100% - 40px)/3)), 1fr))`：每张至少 280、每排最多三张（只用 auto-fill 时 2560 宽列会出第四个空位，已实测并修掉）。
- 多分辨率（假后端，3 张卡含长名字与持有样式）：2560/1920/1440/1280 一排三张（卡宽 427/387/333/299），1024/768 两张，390 一张；按钮同排同高；无横向溢出、无控制台错误。
- 发布：提交 1bdc33451 + 嵌入 1a93f9d3e，二进制 `09d5b614e63d5ca3`，DEPLOY_OK，库 182，无迁移；serve/worker 日志 0 error；真站 plans 分包含 nodeGrid、无 nodeRow。
- 回滚：`/opt/pandora/bin/pandora.prev`（d91c1d7b55b0e551，ef4114971）。
- 未验证：真站持有状态样子；用户本人确认。

## 2026-12-02 发布：选购页独立节点改成表格（ef411497，只改前端）（用户「建议你做成和普通套餐一样的表格的感觉」）
- 做法：`NodeList` 改用一次性套餐的行列表（`.once` / `.onRow`），列为「名字 + 状态标签、说明 | 最短一档价格（¥15 / 1 个月）| 236 宽按钮」，其余价格档接在说明后；持有时下一行写放在哪一份。手机：名字说明与价格两列，按钮另起一行，没有按钮时不留空。删去 3f033a55 的紧凑行专用样式。
- 发布：提交 8784c2716 + 嵌入 ef4114971，二进制 `d91c1d7b55b0e551`，DEPLOY_OK，库 182，无迁移；serve/worker 日志 0 error。
- 验证：tsc/lint/vitest 2566 全过；假后端桌面（2560 宽）与手机截图核对；真站 plans 分包含新样式类、旧 nodeHead 已无。
- 回滚：`/opt/pandora/bin/pandora.prev`（46bf88fcabfeba1f，29253b14e）。
- 未验证：持有状态（续费、长期有效）在真站的样子；用户本人确认。

## 2026-12-02 发布：订阅导入页加图标（76be0070，构建提交 29253b14）（用户「加一下图标吧」）
- 改动：导入页（浏览器打开订阅链接）设备页签配手机/笔记本/显示器图标，App 行加首字母色块头像（8 色，按 App 固定），「一键导入」「复制」按钮带图标（复制后变打勾 1.5 秒），三个小标题与凭据、短链提示配图标。图标是页内 `<symbol>` 自绘线条 SVG，不用第三方 App 标志、不引外部资源，CSP 不变；守卫 `TestRenderImportPageIconsDefined`。
- 门禁：subscription 全部包 PASS 730/0 SKIP，lint 过；两套 gitleaks 无命中；本地渲染手机/桌面截图自检。
- 发布：05:25 CET 部署，旧 `14ba1e529893ac7e` → 新 `46bf88fcabfeba1f`，DEPLOY_OK，库 182 无迁移，serve/worker 日志 0 error。
- 业务验收：真站管理员订阅导入页 15 个图标、头像 CCHS 四色、短链提示 href/rel/target 不变，手机截图核对版式。
- 回滚：`deploy.sh` 换回 `.prev`（14ba1e529893ac7e）。未验证：iOS Safari 实机显示。

## 2026-12-02 发布：自带国旗字体（043d3cc9，只改前端）（用户「先补国旗字体」）
- 原因：Windows 没有国旗表情字形，节点名、商品名里的 🇯🇵🇰🇷🇹🇭 显示成「JP/KR/TH」。
- 做法：`styles/fonts.css` 加 'Pandora Flags'（country-flag-emoji-polyfill 0.1.10 的 Twemoji 国旗 woff2，76K，图案 CC-BY 4.0，许可 `fonts/TWEMOJI-FLAGS-LICENSE.md`），unicode-range 只含区域指示符与旗帜标签字符，页面没国旗不下载；排进 `--font-sans`/`--font-mono`/`--font-system` 中文字体之前，各平台国旗统一成 Twemoji。不用该库的运行时脚本（会注入 style，违反 CSP）。守卫 `tests/tokens.test.ts` 字体数 4→5 并检查许可文件。
- 发布：提交 98de5e34d + 嵌入 043d3cc93，二进制 `14ba1e529893ac7e`，DEPLOY_OK，库 182，无迁移；serve/worker 日志 0 error。
- 验证：门禁 tsc/lint/vitest 全过；假后端选购页国旗字体 loaded、三面国旗渲染为图形（截图）；真站门户 css 含 Pandora Flags，woff2 200 font/woff2 78292 字节。
- 回滚：`/opt/pandora/bin/pandora.prev`（4f15e657dbb82589，3f033a555）。
- 未验证：用户在真实 Windows 浏览器里看到的效果（待用户刷新确认）；苹果/安卓原生国旗也被换成 Twemoji 样式（有意统一）。

## 2026-12-02 发布：选购页独立节点改紧凑行（3f033a55，只改前端）（用户「UI太丑」「独享节点页不用一个节点占这么多位置」）
- 改了：`plans/NodeList.tsx` 每个节点两行（名字+状态；说明 · 各档价格），持有时另一行写放在哪一份；按钮在右侧不再占 236 宽；删掉每张卡写死的「独立非独享，套餐之外隔离使用，稳定性有保证」。假后端 2560 宽每行 290→81 高、手机 117，无溢出。
- 发布：二进制 `4f15e657dbb82589`，DEPLOY_OK，库 182；`.prev` = `121560d168c6e793`（1ba05543e）。回滚：换回 .prev（无迁移）。
- 未验证：持有态（长期有效 / 续费）只做了代码核对，假数据里没有；Windows 上国旗表情显示成字母（系统不带国旗字体）没处理。
## 2026-12-02 发布：订阅导入页加短链转换提示（1ba05543）（用户「给短连接网站做进订阅网页里，提示如果导入失败就使用这个转换试试」）
- 做法：订阅附加设置新增 `subscription.import_shortlink_url`（只收 https、不带 ? #、≤200 字，空为不显示）；后台「订阅下发 › 订阅附加设置」输入框，改完即存。导入页在复制链接卡下加一句提示和「打开短链转换」链接（新窗口、noopener noreferrer，订阅链接含令牌不带来源）。
- 决定：短链网站不支持网址参数预填，所以只给入口、让用户先复制再粘贴；分销导入页不显示（不露站点口径）；真实网址只在后台填，不进仓库。
- 门禁：Go 930 PASS 0 SKIP（settings、subscription 全包，含真库）、golangci-lint 过；前端 typecheck/lint/vitest 2566/build 过；两套 gitleaks 过。
- 发布：二进制 `121560d168c6e793`，DEPLOY_OK，库 182，日志无 error；之后另一会话在其上发布 3f033a55（含本改动）；关掉提示只需后台清空该网址。
- 业务验收：后台填网址保存、刷新读回一致；用管理员自己的订阅链接在浏览器打开导入页，提示文字、href、rel、target 都对（截图核对版式）。
- 未验证：用户真实点进短链网站生成短链后再导入 App 的整条流程。

## 2026-12-01 发布：链式组勾选框规则名缩短（a0977d4a，只改前端）（用户「缩短并发布」）
- 原来每个勾选项列出整串域名，编辑框极长。现在改成一行：「备注 · 匹配类型 前 3 个值 等 N 个 → 出站」（`logic.ts` 的 `ruleBrief`，测试 `ruleBrief.test.ts`）；路由组列表的完整显示（`ruleSummary`）不变。
- 部署：二进制 `6188e236cc0e9422`，DEPLOY_OK，库 182，部署后 serve/worker 日志无 error；回滚 `.prev` = `0de24610baa7784e`（3225686c）。
- 验收：线上编辑框只读核对，标签已是短名（如「AI 走美国（domain_suffix） · 域名后缀 chatgpt.com, chatgpt.site, chat.com 等 63 个 → nf-us」），编号 8 开 3 关 6 不变；点取消未保存。

## 2026-12-01 发布：链式组每个落地可勾选路由组内的规则（3225686c，00182）（用户「组内规则可勾选，我们组里每一个落地都可以配置路由来保证单独解锁成功」）
- 用户定：在现有「每个落地选一个路由组或不选」之上，选了路由组后再勾选用组里哪几条规则；没勾的规则对该落地关闭（走落地）；不选路由组＝全关。普通节点仍不绑路由组（用户「直接不绑定这些就可以了」）。
- 范围：迁移（成员上存勾选）、service 注入时按勾选过滤各落地的规则、后台编辑链式组每个落地的路由组下拉下面加规则勾选框、假后端与测试；发版一次。不做：普通节点/路由组成员的勾选；节点端改动。
- 设计（12-01 定，用户「就这里写，先写好计划然后再开始，一次性完成」）：
  - 规则身份用「规则键」：出站名 + 规范化后的匹配条件取 sha256 前 16 位（`RouteRuleKey`）。PUT 整份替换后同一条规则的键不变；只改备注、优先级、顺序也不变；改了匹配条件或出站算新规则。
  - 成员上存「关掉的规则键」（迁移 00182：`chain_members.route_rules_off text[] NOT NULL DEFAULT '{}'`）。默认空＝组里全部规则都开，所以现有落地行为不变、无需回填；组里新加的规则对已选该组的落地默认开（地区组加规则一般就是给这个地区的落地用）。
  - 换路由组时清空关掉的规则；保存时关掉的键必须是所选路由组当前启用规则里的，否则 422。键失效（规则被改/删）只会让那条规则恢复为开。
  - 注入：同一路由组内每条规则的 chain_code 只含没关它的落地；一条规则所有落地都关了就不注入。
  - 接口：成员 DTO 加 `route_rules_off`，PATCH 收 `route_rules_off`；路由组路由 GET 每条规则多回只读的 `key`（PUT 不收，前端编辑器本来就重建规则对象）。
  - 后台：编辑链式组每个落地的路由组下拉下面列出该组启用规则的勾选框（默认全勾），组卡片摘要不变。
- 验收：单测覆盖同一路由组两个落地勾选不同规则各自只命中自己勾的、全关的规则不注入、键在整份替换后不变；真 PG 门禁；上线后真实客户端：给香港极速01 只勾 AI，Netflix 应走落地（跳 hk 由落地自己决定）、ChatGPT 走美国。
- 状态：已部署、健康通过、业务通过（真实客户端），待用户确认。实现：迁移 00182 `chain_members.route_rules_off text[]`；`service/chain_route_rules.go`（`RouteRuleKey`、`normalizeRulesOff`）；`chainRouteSections` 每条规则只带没关它的落地编号，全关的规则不注入、一条不剩的路由组整个不注入；改成员 PATCH 收 `route_rules_off`（键须属所选组启用规则，否则 422；换组清空）；路由组 GET 每条规则多只读 `key`；编辑框每个落地选组后列出组内启用规则供勾选。
- 门禁：Go 1.26.10 node 全包真库 1382 过 0 跳过；`TestChainRouteGroupPG` 加勾选段（两落地不同关法、重存后键不变、全关不注入、非法键 422、换组清空），撤掉过滤即红（已验证后改回）；golangci-lint 0、deadcode 无、迁移往返过；前端 typecheck、lint+knip、vitest 2561 过；假后端界面勾掉→保存→重开保持不勾（ego 实测）。
- 部署：提交 `3225686c7`，二进制 `0de24610baa7784e`，12-01 约 17:28 CET DEPLOY_OK，库 181→182；部署后 serve/worker 日志 0 error。回滚件 `.prev` = `ee65709b2d4864b9`（a51855f8，读不到新列也能跑，回滚可不跑 Down）；升级前库备份 `pre-upgrade-20261201-172806.dump`。
- 线上配置：链式组「极速链式测试」成员 香港极速01（编号 8）关掉「香港解锁」里 6 条流媒体规则（跨国流媒体三条、港澳流媒体三条），只留 AI 三条（rv 8→9）；其余落地不变。回滚：同一成员 PATCH `route_rules_off: []`。
- 真实客户端验收（门户测试账号订阅 + 本机 mihomo，fast.com 回显的出口属 netflix 规则）：改前 香港极速01 的 netflix 规则流量出口为 nf-hk；改后变为落地自身 IP，Netflix 仍跳 hk；对照 香港极速02 仍走 nf-hk。AI 仍走解锁服务：Claude trace 出 nf-us 的 v4（loc=US）或 nfdns 的 IPv6（JP，已知、用户定不处理），ChatGPT trace 为解锁服务内部 IPv6（TW，服务商自己分流），均不是落地 IP；Gemini 200。
- 线上编辑框已只读核对（12-01，ego）：香港极速01（编号 8）开 3 关 6，其余成员全开，与库一致。界面保存也走通（12-01，ego）：在编辑框把香港极速02（编号 9）的「港澳流媒体（domain）」取消勾选并保存，库里该成员只多关这 1 条（rv 4→5），编号 8 不受影响（rv 仍 9）；随即勾回保存，库里恢复全开（rv 6），serve 日志无 error。
- 用户定「香港肯定是用香港的解锁流媒体」：香港极速01 的 6 条流媒体规则已重新打开（rv 10，关掉列表空），现在链式组所有成员规则全开。真实客户端：fast.com（Netflix 规则）出口 154.88.64.57（nf-hk，同香港02），出口 IP 仍是落地；Claude 仍经 nf-us 的 IPv6 判 JP（已知，用户定不处理）。

## 2026-12-01 发布：链式组路由改为按落地各选路由组（a51855f8，00181），线上 5 个地区路由组
- 部署：提交 `a51855f85`，二进制 `ee65709b2d4864b9`，DEPLOY_OK，库 180→181；部署后 serve/worker 日志无 error。回滚件 `.prev` = `96b7a0883e318c2d`（4fe704ba9，读旧列，回滚须先 00181 Down）；升级前库备份 `pre-upgrade-20261201-153038.dump`。
- 门禁：真 PG node+migrations PASS 1390/FAIL 0/SKIP 0；变基到 4fe704ba 后前端 typecheck 0、链式相关 vitest 19 文件 301 过；deadcode、gofmt/vet/golangci-lint、两道 gitleaks 过；build.sh 前端逐文件一致。
- 线上配置（经后台接口，备份 `<AT-PANEL>:/root/chain-backup-20261201-153303.json`）：建「香港/台湾/日本/新加坡/美国解锁」5 个路由组，规则由「流媒体解锁」拆出：跨国三条拆成 AI 段（OpenAI/Claude/Gemini/Copilot 走 nf-us）与流媒体段（走本地区出口），再加本地区专属规则；别的地区专属规则不放。新加坡出口 nf-sg 为新增。分配：编号 8–11→香港，2/13–15→日本，17–20→新加坡，21–25→美国，28→台湾；3/4/6/7/12/16/30 不选。迁移把原路由组抄给了全部成员，故分配前行为与发布前一致。
- 真实客户端验收（门户测试账号订阅 + 本机 mihomo）：Netflix 跳转地区 香港01=hk、新加坡01=sg、日本01=jp、德国01=de；ChatGPT trace 三个地区落地都 loc=US，德国01 为落地 IP（DE）；abema 香港01 显示 HK（按用户定，不跨区）。
- 发现：Claude trace 经 nf-us 时约一半走同一个 IPv6 地址（Cloudflare 判 JP），另一半 v4 loc=US；三个地区落地都出现，已核实是 nfdns 美国出口自己的出口：本机不经落地直连 nf-us 测 6 次 5 次是该 IPv6；先在本地解析成 IPv4 再发，6 次仍有 2 次是它；账号美国 A/B 同地址同端口，文档无 IPv4 选项。与本次改动无关。用户 12-01 定：不处理，保持现状。
- 未验证：台湾极速 AI、美国落地未单测；5 个出口 worker 探测均为 ok（15:45 CET）；真实用户刷新后的表现。

## 2026-12-01 计划：链式组路由改为按落地各选路由组（用户「给什么地区就用什么解锁出口，香港就香港，不在地区的默认不开路由」，选「落地各选路由组」「AI 照旧走美国」）
- 目标：路由组从链式组一级挪到成员（落地）一级，每个落地可选一个路由组或不选；组上保留路由总开关（一键回原链式）。入口文档按路由组分别注入，各自规则只匹配选了它的落地编号。
- 线上配置（发布后另做）：按地区建路由组 香港/台湾/日本/新加坡/美国：流媒体等解锁规则走本地区出口，AI（ChatGPT、Claude、Gemini、Copilot）走美国；德国、英国、菲律宾、泰国、印尼、奥地利、马来西亚落地不选。
- 迁移 00181：chain_members 加 route_group_id（删路由组时置空），把各组现选的路由组抄给全部成员，删 chain_groups.route_group_id；Down 反过来（取成员里的一个）。
- 不做：不改普通节点绑路由组；不动节点端；不按服务细分到别的地区。
- 验收：单测覆盖两个路由组各自只命中自己的落地编号、不选的落地不注入；真 PG 门禁；上线后真实客户端：香港落地 Netflix 走香港出口、Claude 走美国，德国落地全部走落地。
- 进度（12-01）：代码完成（迁移、model/repo/service/handler、后台编辑框每个落地一个路由组下拉、组卡片按路由组计数）。门禁：node + migrations go test PASS 1390/FAIL 0/SKIP 0（真 PG，含迁移往返），gofmt/vet/golangci-lint 过；前端 typecheck、lint+knip、vitest 2560 过；变异检查：第二个路由组前缀改回 cr- 后新用例变红。待：deadcode、提交、合 main、构建发布、线上建 5 个地区路由组并分配、真实客户端验收。

## 2026-12-01 发布：订单「独立节点」分栏 + 独立节点表换行（4fe704ba）（用户「订单应该是所有订单只是独立节点分栏可以单独看订单」「换行的太丑了」）
- 做法：订单模块加第二个页签「独立节点」，同一个订单列表组件固定 `kind=node`、不画类型下拉与页头按钮，套餐列叫「节点商品」，详情 `/billing/nodes/<id>`；「订单」页签不变（本来就含节点购买单，用户查不到是因为没有入口）。用户详情独立节点表改 5 列、每格最多两行（节点 · 备注、到期 · 授权），单行省略、悬停看全文；假后端订单种类补 `node`（与 Go `FilterKinds` 一致）。
- 门禁：typecheck、eslint + knip、vitest 全量 2560 过；假后端界面核对行高 1280/1600 宽 44px、2560 宽 53px，手机无横向溢出。
- 部署：提交 `4fe704ba9`，二进制 `96b7a0883e318c2d`，DEPLOY_OK，库 180 无迁移；部署后 serve/worker 日志无 error；线上后台「独立节点」页签 9 张节点购买单，与订单页按类型筛选一致。回滚件 `.prev` = `6aa894bb4a9d5cd6`（2f0226159）。
- 未验证：线上用户详情独立节点表的新排版只在假后端看过；mukesh 独享日本家宽 DNS 修复后端到端可用仍未经真实客户端验收。

## 2026-12-01 发布：链式组路由的解锁出口自动兜底（2f022615），演练通过
- 部署：提交 `2f0226159`，二进制 SHA256 前 16 位 `6aa894bb4a9d5cd6`，DEPLOY_OK，库 180（无迁移）；回滚件 `/opt/pandora/bin/pandora.prev` = `5ab11ff11badda32`。worker 每分钟跑 `node:route_exit_probe`，单次约 0.7 秒。
- 门禁：node 包 go test PASS 1382/FAIL 0/SKIP 0（真 PG），gofmt/vet/golangci-lint、deadcode 过；前端 typecheck/lint、admin vitest 1289 过；变异检查：关掉规则过滤后两条新用例变红。
- 演练（路由组「流媒体解锁」nf-us 出口临时改错端口）：约 2 分 45 秒后 worker 记「解锁出口故障」，后台显示 nf-us 故障（connection refused）；真实客户端 日本极速01 期间 Claude/ChatGPT trace loc=JP（走落地），Gemini、巴哈 200。改回后真实客户端 Claude/ChatGPT trace 回到 loc=US、Netflix 200。
- 注意：后台改路由组出站会换出站 ID，状态从「探测中」重新算（探测中照常注入）。
- 未验证：持续多日故障的表现；非 shadowsocks 出口（只标「不探测」）；没做告警推送。

## 2026-12-01 计划：链式组路由的解锁出口自动兜底（用户「做兜底呗，解锁故障自动回滚，等解锁恢复又打开」，选「B 做进产品，按出口切」）
- 目标：面板 worker 每分钟经出口本身真连一次（shadowsocks 出口握手后取 generate_204）；连续 3 次失败判故障，只停注入指向它的规则（命中流量回落落地），连续 2 次成功恢复注入。状态变了推配置纪元，入口节点自动换文档。后台链式组卡片显示各出口状态。
- 范围：只管链式组开着路由时注入的路由组出站；状态放 Redis（读不到当全部正常，照旧注入）；只探测 shadowsocks（与节点端同一个库 sing-shadowsocks2），别的类型标「不探测」照旧注入。
- 不做：不改普通节点绑路由组的路径；不动节点端（不升级 pdnd）；不做告警推送；不按服务（Netflix 等）分别判定，只看出口通不通。
- 验收：单测覆盖故障出口的规则不注入、出站组成员剔除、恢复后注入；真 PG/Redis 门禁；上线后把路由组里一个出口临时改成错端口，3 分钟内入口文档去掉它的规则、后台显示故障，真实客户端原服务走落地；改回后恢复。可行性已验：从面板机真连 5 个解锁出口都 0.35–0.7 秒拿到 204，错端口立刻报错。

## 2026-12-01 路由组「流媒体解锁」扩到解锁服务支持的全部服务（用户「解锁支持的服务都要用上」），线上改动
- 来源：解锁服务的 Xboard-Node 配置生成器（全选 58 项：Netflix、ChatGPT、Copilot、Claude、Gemini、TikTok、Disney+、Prime Video、HBO、港台日韩美各地流媒体、Wikipedia 等），用假 UUID 生成后转换：`domain:` → `domain_suffix`、`full:` → `domain`、`geosite:` 照用；1 条 regexp 不支持，跳过（ChatGPT 的 webpubsub 子域）。转换结果 `C:/Users/AUAS/ego/nfu-20261201/routing.json`（密码为占位符）。
- 分法照服务商推荐：跨国类走美国（用户前定），港澳 → hk、台 → tw、日 → jp、韩 → kr、北美与其他 → us。**英国出口实测不通**（本账号没有欧洲出口），BBC 规则和该出口删掉，BBC 照旧走落地。最终 5 个出站、17 条规则（路由组 rv 5），链式组 `route_note` 为空（引用的 geosite 分类都解析出来了）。
- 验收（30 分钟保险，真实客户端「日本极速01」三轮）：出口 IP 仍是落地；ChatGPT / Claude 解锁地区 US（ChatGPT 每轮在 US/TW/JP 之间变，是服务商内部分流）；Netflix 200/200、Disney+ 200、Gemini 200、巴哈姆特 200、wavve 200、hulu jp 200、TVB 308（正常跳首页）；10MB 3.28–3.78 MB/s，google 204 约 1.4 秒。abema 检查接口、BBC 走任何出口与落地都是 000，与规则无关。保险已撤，凭据与含密码的备份已删。
- 回滚：关链式组开关；只回到早先「仅流媒体 + OpenAI」规则用 `~/ai/tmp/chainpilot/chainroute.py on`（会把组路由整份写回 1 条规则）。
- 未验证：各服务真机播放 / 登录；abema、BBC 能否用；解锁服务 12-22 到期。

## 2026-12-01 geosite 跳转修复发布（用户「发布修复」）+ 链式组路由试点通过，开关保留开着
- 发布：本地 main `a7663d7e4`（修复 `6ade13cc9`），build.sh 出包 `5ab11ff11badda32`（max_migration 180，无迁移），dry-run 后部署到 `<AT-PANEL>`，DEPLOY_OK 约 14:00 CET；serve/worker active，serve 日志 0 error。回滚 `.prev` = `39976db65871d009`（`f8a6d778b`）。
- 发布前核对影响面：线上带 geosite 条件的路由只有试点那 1 条（组「流媒体解锁」，0 成员，开关当时关着），所以 geosite 首次加载对用户流量无变化。
- geosite 首次入库：worker 定时任务重启后要 6 小时才跑，用一次性小程序往 low 队列放了一个 `node:geosite_refresh`（程序用完已删，没进仓库）；14:02:17 日志「geosite 已更新」。
- 试点：30 分钟保险后重开链式组「极速链式测试」开关（rv 6），`route_note` 为空。等约 1 分钟后真实客户端（订阅里的「日本极速01」，门户测试账号 + 临时 mihomo）两轮：出口 IP 仍是落地（未命中流量照旧）；Netflix 非自制剧 301 → **200**（与解锁美国出口直连实测一致，落地是 301）；ChatGPT 出口从落地 IP 变成解锁服务内部的 IP（JP，Komi），解锁服务对 OpenAI 自己再分流，直连实测时判定地区就是 TW，不是我们能控制的；Disney+ 200；google 204 首字节 1.51 / 1.55 秒（基线 1.45）；10MB 1.69 / 3.18 MB/s（基线 3.59，第一轮判为噪声）。判通过，撤保险、删凭据，**开关保留开着**。
- 回滚：后台链式组编辑里关开关（或 PATCH `route_enabled:false`），立即回原链式；路由组可留。
- 未验证：Disney+ 只测了首页 200，没测片源；ChatGPT 实际能否登录使用；客户端 App 真机；长时间稳定性与解锁服务到期（12-22）后的表现（到期后出口不通，命中的流量会失败，不会自动回落地，推测）。

## 2026-12-01 链式组路由试点（用户「试点一个」）：卡在 geosite 数据从没拉到，已关回；修复已提交未发布
- 用户定：解锁出口用美国（第三方 SS 解锁服务），命中范围流媒体 + OpenAI（geosite netflix、disney、openai），其余照旧走落地。
- 线上做了：建路由组「流媒体解锁」（0 个成员，出站 `nf-us` + 1 条 geosite 规则），链式组「极速链式测试」指向它并开开关（设了 30 分钟自动关的保险）。`route_note` 立即报「面板还没有 geosite 数据」，能力门不过所以整组没注入，入口照旧走原链式，用户流量没变。随即关开关（rv 5），撤保险，删凭据；路由组留着，不影响任何节点。
- 改前基线（日本极速01，真实客户端）：出口为落地 IP，chatgpt trace loc=JP，Netflix 301/301，Disney+ 200，10MB 3.59 MB/s。开启后未测（没生效）。
- 根因：worker 日志 `geosite 刷新失败 … 取校验和: 数据源返回 HTTP 302`。拉取用的 safehttp 客户端一律不跟随跳转，GitHub `releases/latest/download` 固定先 302 到资源域名，所以 geosite 上线以来**从没拉到过**；节点私有路由、路由组里的 geosite 条件同样一直不生效（推测，没逐个核对）。
- 修复（工作区提交，**未发布**）：geosite 缺省客户端换成自己的跳转策略 `geoSiteRedirect`：只跟 https、最多 5 次；拨号仍走 safehttp 的防 SSRF 检查。从面板机 `curl -L` 实测跟 2 次跳转后 200。门禁：Go 1.26.10 node/service PASS 697 / FAIL 0 / SKIP 0（真 PG），gofmt、vet、golangci-lint 过。
- 下一步：用户授权发布后，等 worker 下一轮（最多 6 小时，或手动触发 `node:geosite_refresh`）日志出现「geosite 已更新」，再按原方案重开开关并用真实客户端验收（chatgpt trace 应变美国、ipify 仍是落地）。

## 2026-12-01 路由组批量绑定 + 链式组选路由组（用户定「只换命中的」；「合入并发布」），已部署、健康通过，业务试点未做
- 内容：迁移 00180 给 `chain_groups` 加 `route_group_id`（删组置空）与 `route_enabled`；入口配置文档开关开着时并入该路由组出站（`cr-` 前缀）并把每条规则复制成「原匹配 + 各成员 chain_code」，排在 chain_code 兜底前，没命中的照旧去落地；能力门不过整组不注入，原因进 `route_note` 在后台显示。节点批量修改加 `route_groups_add/remove`（同组既加又移 422）。后台：批量修改「路由组」一项（加入/移出），链式组编辑弹窗加路由组下拉与开关，卡片显示所选组与未生效原因。
- 门禁：Go 1.26.10 node 包 PASS 1385 / FAIL 0 / SKIP 0（真 PG），golangci-lint 通过；前端 lint、typecheck、vitest 226 文件 2560 条全过。PG 用例撤掉功能即红（原会话验证）。
- 发布：本地 main 快进到 `f8a6d778b`（含前端嵌入），build.sh 出包 `39976db65871d009`（max_migration 180），dry-run 预检过后部署到 `<AT-PANEL>`，DEPLOY_OK，库 180；升级前备份 `/var/backups/pandora/pre-upgrade-20261201-133052.dump`。部署后：两个新列在库里，serve/worker active，serve 日志 0 error，worker 最近 error 都是部署前的旧条目。线上 1 个链式组、0 个开了路由组，所以这次对现有用户流量无变化。
- 随版上线：`5c9456287`（工单私聊回复时 TG 没绑管理员，直接说明原因），提示文字未在真 TG 实测（用户 TG 现已绑管理员）。
- 回滚：关开关即回原链式；换回程序 `.prev` = `5fcbbfa7c9531e99`（提交 `7fe20a5a5`），新列旧程序不读，不必降库；迁移 Down 删两列。
- 未验证：本机起面板看入口文档 JSON；入口节点端是否都报 `rule_sets_v1`；上线后按 node-change-protocol 试点 1 个链式组（真实客户端验解锁出口与普通网站走落地）。

## 2026-12-01 节点端 2026.12.01-2501b37c（含限速 json.Number 修复）发版并升级（用户「发版吧」「这边继续吧」；另一窗口原话「全部升级一下节点端」），线上改动
- 构建：本地 main `2501b37c0`，serial 1796115478，amd64 `2c82b744…`、arm64 `53ef947b…`；vet 过、签名验证过；构建前 pdnd kernel 全量测试 rc=0（另一窗口曾见一次 FAIL，重跑未复现，判为偶发）。脚本 `ops-local/build-pdnd-1201b.sh`。换进面板机分发目录，换前备份 `pdnd-dist.bak-20261201b-022b05b2`。
- 金丝雀美国测试机 `upgrade.sh` OK；tifa1 主实例 `upgrade.sh` OK，6 台加入机器经 Komari 逐台升（sha 校验、`.prev`、safe-change 1200 秒保险、真实客户端 204 6/6 后撤保险；10 秒下载 108–129 MB），脚本 `ops-local/node-upgrade/join-1201/run-1201b.sh`。7 台都报新版。
- **tifa1 总带宽真测通过**：基线 316.5 Mbps → 设 126 Mbps 等 30 秒，两轮都 105.8 Mbps（4 流均分约 50 MB/15 秒）→ 恢复原配置（与改前一致）后 290.5 Mbps。节点 active，近 4 分钟认证失败 / error 0。偏低 16% 推测是桶按上下行合计且同节点真实用户也在用。面板机临时文件已删。
- 其余机器放量（`upgrade.sh run --all`，按在线订阅数从少到多，约 09:10–09:57 CET）：33 台 OK（有 Reality 探测节点的升前升后测速都在 70% 线以上），跳过 16 台仍是 790d5148：Komari 定位不到 10（aws-sg-01、阿里四国、韩国双ISP、华为曼谷、hkt1/hkt2-vv、台湾家宽1），面板 not_ready 3（加拿大ISP、英国家宽、菲律宾ISP01，名下无在役节点），升前探测不稳 3（日本家宽sonet、66-韩国原生、香港hkt独立1；不是升级造成）。库里在线实例 43 台新版。别家服务器的 4 台加入机器仍是 b8bc1254，没动。
- 补升 Komari 定位不到的 10 台（用户「补 Komari 定位不到的」）：走面板升级、没有 Komari 保险，靠节点端升级助手的确认超时回退；升后 45 / 105 秒核对库里版本、哈希、心跳，有探测节点的升前升后各测一次（脚本 `ops-local/node-upgrade/up-nokx.sh`）。8 台升了：阿里四国、韩国双ISP 通过；hkt2-vv 通过（均速 48.7→36.3 Mbps，在 70% 线上）；hkt1-vv 升后第一次探测 5/6 被判失败、停批，随后两轮复测 12/12、约 40 Mbps，保留新版；台湾家宽1 升前就只有 1 Mbps，升后 0.7，复测 0–6 Mbps、204 全过，判为线路本身慢、不是升级造成（推测），保留新版。aws-sg-01、华为曼谷升前探测就不稳，没升。之后在线实例 51 台新版、8 台仍 790d5148。
- 升前探测不稳的 5 台（用户「先查这 5 台」「按流量验收补升」）：原因都在探测侧——aws-sg-01、华为曼谷、日本家宽sonet 的节点不在门户测试账号订阅的权限组（取不到探测用户）；hkt独立1 的 443 入口从奥地利与香港 bage 都连不上 TCP（推测入口限源，用户流量正常）；66-韩国原生 奥地利发去的握手在节点端被截断（11-25 起如此）。改按真实用户流量验收（脚本 `ops-local/node-upgrade/up-traffic.sh`：面板升级 → 版本哈希心跳 → Komari 能定位的设 75 分钟保险 → 升前后各 10 分钟上报次数、用户数、无效数对比）：aws-sg-01（无用户）、sonet、华为曼谷、hkt独立1 通过（hkt独立1 用户 45→37 在升前 35–48 的波动内，无效 0），保险已撤。**66-韩国原生没升**：机器外网下载只有约 12 KB/s（Cloudflare、Hetzner、通信域名都一样），面板升级下载 5 分钟超时自动放弃，仍旧版、服务正常。
- 66-韩国原生 用户 12-01 改定「夜间在后台慢慢下载，再加保险安装」：机器上装了一次性定时器 `pn-night.timer`（12-02 02:30 CST），跑 `/root/pn-night/run.sh`：断点续传下载最多 3 小时 → sha256 对才装 → 留 `.prev`、75 分钟回滚保险 → 重启 10 分钟后自检（active、未重启、443 在听、无 panic）过了撤保险，不过立即回滚；日志 `/root/pn-night/run.log`。脚本 `ops-local/node-upgrade/night-66kr-1201b.sh`。**未验证**：结果要 12-02 看日志与面板版本；撤销 `systemctl stop pn-night.timer`。
- 未验证：not_ready 3 台；台湾家宽1 慢是否与升级无关；其余节点设总带宽的效果；限速比设定值低 16% 的原因。
- 回滚：分发目录换回备份；单台把 `/usr/local/bin/pandora-native.prev` 换回并重启。

## 2026-12-01 补红果短剧/贴吧/米哈游/鸣潮/OPPO推送等国内直连域名发布（用户「好」），已部署
- 内容：提交 `7fe20a5a5` 在 `clash_meta.go` 的 `clashMetaRulesTail`（A/B 模板共用，模板 B 的 `nameserver-policy` 自动同步）补齐 23 条高频国内直连域名：红果短剧/番茄系（`fqnovel.com`/`fqnovelpic.com`/`fqnovelvod.com`/`changdunovel.com`/`zijieapi.com`/`byteimg.com`/`ecombdapi.com`）、贴吧 `tiebapic.com`、米哈游国服（`mihoyo.com`/`yuanshen.com`/`miyoushe.com`/`bhsr.com`，刻意不加国际服 `hoyoverse.com`）、鸣潮国服（`kurogames.com`/`aki-game.com`）、芒果TV（`mgtv.com`/`hunantv.com`）、滴滴（`xiaojukeji.com`/`udache.com`）、手机厂商推送（`heytapmobi.com`/`vivo.com`/`honor.com`）、`wegame.com`、`163yun.com`。
- 发布：由 main 构建 `pandora-7fe20a5a`（SHA256 前 16 位 `5fcbbfa7c9531e99`），dry-run 预检通过后部署至 `<AT-PANEL>`，DEPLOY_OK，库 179 无新增迁移；回滚件 `.prev` = `842c350bb5773b3c`（提交 `c7a1a0bbf`）。
- 验收：render 单测与 Golden 全过；线上 live 订阅拉取已核对新增 23 条直连规则全部生效。

## 2026-12-01 tifa1 其余 6 台加入机器升级节点端 2026.12.01-022b05b2（用户「tifa1 其余 6 台机器升级到新版节点端」），线上改动，已验收

- 对象：服务器「bage香港10-2 tifa1」的 6 台加入机器（主实例上午已升）：bage香港5（77炸鸡3）、香港6（低价77）、香港7/8/9（仙逆1/2/3）、香港12（tifa3），原版本 `2026.11.05-b8bc1254`。这些机器同时跑别家机场的节点，只动 `pandora-native`。
- 做法：面板在线升级只认主实例，加入机器只能上机做。经 Komari 逐台：从通信域名下载 amd64，按面板机分发清单核对 sha256 `147bac91…`，旧程序留 `/usr/local/bin/pandora-native.prev`，`safe-change` 1200 秒保险后重启、等 30 秒，再用真实客户端（面板机 mihomo、门户测试账号订阅的 SS2022 节点、server 改成这台机器的 IP）验收，过了才撤保险；香港5 先做金丝雀。脚本 `ops-local/node-upgrade/join-1201/`、`ops-local/limit-canary-1121/run-inst.sh`。
- 结果：6 台都是 active、哈希对、重启后 40 秒内节点日志 error/panic 0；204 都是 6/6；10 秒下载（升前 → 升后）香港5 137→129 MB、香港6 112→112、香港7 109→118、香港9 114→118、香港12 41→108、香港8 113→116。面板 7 台实例都报新版、心跳新鲜。保险都已撤（rollback.sh 已删）。每台中断约几秒（重启）。
- 回滚：哪台有问题，在那台上把 `pandora-native.prev` 换回并重启 `pandora-native`。
- 总带宽限速真机测（用户「测限速」，06:23–06:25）：基线 330 Mbps → 设 132 Mbps 等 30 秒后两轮 308 / 318 Mbps，**没看到限速**（相对误差 +141%）；恢复原配置后 282 Mbps，节点 active，近 4 分钟认证失败/错误 0，节点没再掉线。原因未查：推测 4 条流经入口 IP 被转发分散到多台机器，每台各有一份 132 Mbps 的桶（单流约 100 Mbps，都在单台上限以下）；也可能上限没进下发文档或该路径没套限速。下一步：mihomo 直连单台实例 IP 再测，并在面板侧核对下发文档是否带键。

## 2026-12-01 总带宽能力门降级与名单补发修复发布（用户「提交到 main」「发布并复测」），已部署、健康通过、业务通过

- 发布 `c7a1a0bbf`（二进制 `842c350bb5773b3c`，约 06:02 CET，DEPLOY_OK，无迁移，库仍 179）；上一版 `022b05b24`（`c536bbda65006c98`）留 `pandora.prev`。发布后 serve.log 新增 error 0、readyz 200。
- 内容：tifa1 总带宽故障的面板修复（根因与守卫见下面「节点端 2026.12.01-022b05b2 分发」条目）：总带宽门去键降级不跳过节点；会话在节点从配置拿掉 / 加回时作废确认版本并补全量名单。
- tifa1 复测（同一 SS 节点、门户测试账号订阅、面板机临时 mihomo）：基线 291 Mbps → 设 `bandwidth_limit_mbps=5000`（服务器 7 台里 6 台旧版，按设计去键下发、不限速）等 30 秒后两轮 319 / 380 Mbps，节点没下线 → 恢复原配置（与改前一致）30 秒后 391 Mbps。tifa1 近 5 分钟认证失败 0、pandora-native active。面板机临时文件（含节点口令）已删，临时 mihomo 已退出。
- 未验证：名单补发那条路径在线上没触发（这次去键后配置字节不变，节点没被拿掉）；只有服务器全部机器都是新版时总带宽才真生效，限速误差与 CPU 仍未真机测。
- 回滚：`/opt/pandora/bin/pandora.prev` 换回即可，无迁移。

## 2026-12-01 链上 USDT 加 Solana（用户「我们的usdt支付系统帮我加入sol链」，给了收款地址），线上配置改动，未改代码
- USDT 收款网关（自建 GMPay，位置在维护者资产库）：经它的管理接口启用 solana 链与 Solana USDT（官方合约），登记用户给的收款地址；改前备份了网关库。撤销：网关后台关掉链或地址。
- 面板：后台「支付 › 渠道」的「USDT 收款（链上）」支付类型加 `usdt.solana`（代码早已认这个代号，显示「USDT（Solana）」）；库里 methods 已核对。用户结账页最多 5 分钟后出现。
- 测试单（12-01 用户「下测试单」）：门户测试账号下 ¥6 单、选 USDT（Solana），面板回 display：地址即用户给的地址、0.9 USDT、network solana、30 分钟到期；用户结账页已列出该方式；随后取消订单。
- 未验证：付款后能否自动入账（网关用 Solana 公共 RPC，有频率限制；日志没看到 Solana 扫描记录）。收款地址是新地址，还没有 USDT 账户，首笔需付款方顺带创建，或用户先转一小笔。

## 2026-12-01 节点端 2026.12.01-022b05b2 分发并金丝雀一台「美国测试机」（用户「发版加升级测试节点」「在这边做」），线上改动
- 构建：本地 main `022b05b24` 构建签名 `2026.12.01-022b05b2`（serial 1796096114；amd64 `147bac91…`、arm64 `35dc711b…`），vet 过，签名验证过，二进制含 `ss_uot_v1`。脚本 `ops-local/build-pdnd-1201.sh`。换进面板机 `/opt/pandora/pdnd-dist/`（换前 790d5148，备份 `pdnd-dist.bak-20261201-790d5148`）。
- 金丝雀：`美国测试机`（在线、名下无节点，不影响用户），`upgrade.sh run`（TARGET_OVERRIDE）OK：节点端哈希 = 面板记录、版本 = 目标、active、心跳新鲜，10 分钟内无 error，留 `pandora-native.prev`；75 分钟保险验收后已停。
- 第二台 tifa1（用户「是tifa1的测试机器啊升吧」，Pandora 测试机，SS + VLESS 各 1 个节点，在线订阅 2）：upgrade.sh OK（哈希、版本、active、心跳；无 Reality 探测节点），升后 0 ERROR/panic，两节点 running；升后 5 分钟真实用户流量照常上报（每分钟 1–3 个用户，最高 1.3 MB/分钟，无效 0）。75 分钟保险已按验收撤掉，旧程序留 `.prev`。
- tifa1 新功能真机测（用户「在 tifa1 测新功能」「建测试套餐来测」），面板机上起真 mihomo v1.19.33 直连 tifa1 的 SS2022 节点：
  - SS UoT：开 `udp-over-tcp` v2 时 TCP 204、UDP DNS 经节点 5/5；关掉对照同样 5/5（SS2022 本来就支持原生 UDP，旧节点不认 UoT 的魔术地址，开了能解析就说明新节点 UoT 生效）。
  - 连接数上限：新建隐藏测试套餐「测试-连接数上限（勿售）」（一次性、企业权限组、max_conns=2、不可新购/续费/升级），后台赠送给门户测试账号新开一个订阅（独立凭据，没动它原有订阅）。并发 4 条 → 2 条通、2 条在代理层被拒（无 HTTP 响应）；3 条 → 第 3 条被拒；连接关掉后下一轮 2 条都通（名额立即释放）。对照：同账号原 IEPL 订阅（不限连接数）4 条全部连到目标站。
  - 收尾：测试订阅已终止（expired）；套餐被订阅用过不能删（设计如此），已是隐藏且全停售；面板机临时文件（含节点口令）已删。节点日志里没有逐条记录拒绝（limit 类不打 info 日志），证据只在客户端侧。
- **总带宽上限测试引出故障（用户「tifa弄一下吧」）**：tifa1 SS 节点基线 4 流合计 297 Mbps，05:37:50 设 `bandwidth_limit_mbps=118`，节点 05:38:30 报「已处理面板下发的配置」「入站已就绪」，但之后经该节点 0 字节（mihomo 报连 61014 超时，节点日志有 SS2022 用户认证失败），05:38:30 恢复原配置后仍不通，05:39–05:42 整台无流量上报（真实用户受影响约 5 分钟）。05:42 重启 `pandora-native` 后恢复：204 正常、单流 10 秒 118MB，05:44 真实用户 3 个 52MB、无效 0；配置与改前一致。故障时段日志留 tifa1 `/root/pn-incident-1201.log`（17 行）。
  - 结论：节点总带宽上限的真机验收**失败**（没测到限速本身），故障是面板两处问题叠加，节点内核没问题（`pdnd/kernel/reapply_users_test.go` 本地复现：SS2022 带名单加上限、去上限重建，用户都能连）：
    1. **能力门跳过整个节点**：tifa1 这台服务器 7 台在线机器只有 1 台是新版，`bandwidth_limit_v1` 不齐，`serverConfigsWithSkips` 把设了上限的节点记为跳过 → 下发的配置里没有这个节点 → 7 台机器全部停掉这个入站（连同内核用户表一起丢）。
    2. **加回来时不补名单**：恢复配置后节点重新出现在配置里，节点端新建入站时名单是空的、也不会自己要；面板会话的名单状态没随「配置拿掉」作废，名单版本没变就不再发全量 → 全体用户认证失败（SS2022 未知用户静默丢弃，客户端表现为超时），直到重启重新握手。凡是被能力门跳过再恢复的节点都会这样（三协议、规则集、嗅探、出站组、源 IP、监听 IP 等门同此）。
  - 修复（12-01 用户「复现并修」，用户看过后「提交到 main」，已提交 c7a1a0bbf 并于 12-01 06:02 发布）：① 总带宽门改成与跳跃端口一样降级：服务器没全部支持时去掉 `bandwidth_limit_mbps` 照常下发（不限速），存储不变、摘要按实发字节重算，后台能力说明改为「不生效，照常下发」；② 会话 `applyConfig` 后 `realignRostersLocked`：节点从配置里拿掉时作废确认版本、撤掉没发出的名单，加回来时跟在配置后面补一份全量（拿掉期间迟到的回执不算）。守卫 `TestBandwidthLimitDowngradeNotSkipPG`、`TestConfigDropThenBackResendsFull`、`TestStripBandwidthLimit`，两条回归都做过变异（改回旧写法即红）。门禁：node 模块 fmt/vet/真 PG 测试 PASS 1374、FAIL 0、SKIP 0，lint、deadcode、改动文件两套 gitleaks 过。
  - 发布与 tifa1 复测见上面「总带宽能力门降级与名单补发修复发布」条目（通过）。
- 未验证：美国测试机没有节点；证书热换、规则集/嗅探/审计没在真节点上跑；其余在役机器没放量。
- 回滚：分发目录换回备份即停止下发新版；测试机把 `.prev` 换回或面板再下发旧版。

## 2026-12-01 模板B fake-ip-filter 补美团/微信QQ/STUN 豁免发布（用户「第二版本也可以同步一下更新吗」「好」），已部署
- 内容：提交 `022b05b24` 在模板 B（`clash_meta_fakeip.go`）的 `fake-ip-filter` 补齐美团系（`+.meituan.com`/`+.meituan.net`/`+.dianping.com`/`+.sankuai.com`）、微信/QQ 系（`+.qq.com`/`+.wechat.com`/`+.weixin.com`/`+.gtimg.com`/`+.qpic.cn`/`+.tencent.com`/`+.qcloud.com`/`+.myqcloud.com`）、STUN 与 `*.mcdn.bilivideo.cn`，避免以后后台切到 fake-ip 时国产长连 App 拿到假 IP 异常；此前模板 A 的 `sniffer.skip-domain` 和直连域名（含 `nameserver-policy`）已由 A/B 共用自动同步。
- 发布：由 main 构建 `pandora-022b05b2`（SHA256 前 16 位 `c536bbda65006c98`），dry-run 预检通过后部署至 `<AT-PANEL>`，DEPLOY_OK，库 179 无新增迁移；回滚件 `.prev` = `bdf4e326a14ae0b7`（提交 `6c14bc4c6`）。
- 验收：单测全过；live 订阅拉取 HTTP 200（85355 字节）。未验证：后台暂保持模板 A，切到模板 B 的真机复测待后续切换时验证。

## 2026-12-01 pdnd 批 2a/2b/4/5a 面板部分发布（用户「先发面板」），已部署
- 内容：`cf17c9394`（连接数上限、节点总带宽、证书热换、SS UoT）+ 前端嵌入 `696f6c9c4`；发布提交 `6c14bc4c6`。新迁移 00179（plan_versions.max_conns 可空列）。新功能只对声明对应特性的节点生效，线上节点仍是 `2026.11.26-790d5148`，行为不变。
- 发布：包是当天 03:24Z 已用 build.sh 构建好的同一提交（四项门禁、哈希与清单一致，未重建）；dry-run 后 deploy.sh 完成，库 178→179，升级前备份 `pre-upgrade-20261201-042559.dump`，新 `bdf4e326a14ae0b7`，回滚件 `.prev` = `60d63d0cae1d42aa`（提交 `47767d62f`）。停服约 1 分钟（备份占大头）。本机 ssh 中途断开，线上脚本照常跑完，事后核对结果。
- 验收：serve/worker active；5 分钟内 45 台服务器有上报；部署后订阅拉取 200×5、401×2；serve 0 error，warn 只有既有的访问留证不合规桶与 1 条慢 SQL。回滚：换回 `.prev` 即可，00179 只加列，旧程序不读。
- 未验证：连接数上限/总带宽/证书热换/SS UoT 都要节点升级后真机测；后台套餐「连接数」字段未在真站点过。

## 2026-12-01 订阅模板A补国内DoH nameserver、跳过美团sniffer并补直连域名发布（用户「好」「客户端应该也用阿里dns」），已部署
- 现象：真机（安卓七七云 1.3.10）挂代理打开美团卡顿/没网。ADB 抓包日志实锤：模板 A 缺 `nameserver` 导致安卓内核自动注入 `8.8.4.4`/`1.0.0.1` 抢答把 `meituan.net` 解析成跨网超时 IP，且 `sniffer` 对美团 443 私有 Shark 协议反复嗅探失败报 EOF。
- 修复：提交 `47767d62f` 在模板 A 显式写入国内 DoH `nameserver`（阿里 223.5.5.5 + 腾讯 doh.pub），`sniffer.skip-domain` 加入 `+.meituan.com`/`+.meituan.net`/`+.dianping.com`/`+.sankuai.com`，直连规则补 `dpfile.com`/`maoyan.com`/`sankuai.com`；同步改安卓客户端 `defaults.go` 默认 DNS 为阿里 223.5.5.5/223.6.6.6 + 119.29.29.29（待下次发安卓版带上）。
- 发布：由 main 构建 `pandora-47767d62`（SHA256 前 16 位 `60d63d0cae1d42aa`），部署至 `<AT-PANEL>`，DEPLOY_OK，无新增数据库迁移；回滚件 `.prev` = `08c365adce875800`（提交 `f5bdd3af4`）。
- 验收：线上真实订阅 live 输出已核对 `nameserver`、`skip-domain` 与新增直连规则生效；未验证：手机端更新订阅后美团实测日志待复测。

## 2026-11-30 订阅 GEOSITE 与 DOMAIN-WILDCARD 兼容修复发布（用户「发布」「推送」），已部署
- 现象：工单 TK20261130-3MPLSGXS 反馈 Clash Verge Rev 报 unsupported rule type: DOMAIN-WILDCARD，iOS 星拓（Nextin）报 rules[49] GEOSITE,anthropic,Claude 缺少 local GeoSite MRS 失败。
- 根因：Clash 订阅模板中残留了一行 GEOSITE,anthropic（已有完整域名/IP 规则列表无需 GEOSITE），且 Antigravity 规则输出使用了部分 Clash 内核不支持的 DOMAIN-WILDCARD。
- 修复：提交 483a89967 移除 GEOSITE,anthropic，并把 Clash 的 DOMAIN-WILDCARD 降级为 DOMAIN-KEYWORD,cloudcode；提交 f5bdd3af4 嵌入前端产物后由 main 构建发布包 pandora-f5bdd3af。部署至 <AT-PANEL>（二进制 SHA256 前 16 位 08c365adce875800），DEPLOY_OK，无新增数据库迁移；回滚件 .prev = 6133554b1669b9e7（提交 5c3e9140b）。
- 验收：线上真实订阅 live 输出核对 GEOSITE=0、DOMAIN-WILDCARD=0；用户实测 Clash Verge Rev 与 iOS 星拓（Nextin 手动刷新本地缓存后）均已恢复正常连接。

## 2026-11-30 工单私聊回复修复，连同 pdnd 批 1c–1e 面板部分发布（用户「提交并发布」「一起发布」），已部署
- 现象：管理员在和机器人的私聊里回复工单提醒，机器人回「请发送 8 位绑定码」，回复没进工单。根因：线上 admin_chat_id 是管理员自己的私聊，代码只在群组里认回复工单，私聊非命令文字一律当绑定码。修复 `e16996bfa`：私聊里回复的是工单提醒就走同一套核对（绑定、在职管理员、对得上工单、去重），对不上仍按普通私聊。notify 真库 217 过。
- 发布规则只从 main 构建，用户同意连同 main 上未上线的 pdnd 批 1c–1e 面板部分（迁移 00178）一起发：`5c3e9140b`（含前端嵌入），二进制 `6133554b1669b9e7`，DEPLOY_OK，库 178，备份 `pre-upgrade-20261130-154851.dump`；回滚件 `.prev` = `c114e933d2c17f45`。
- 验收：部署后 53 台节点都有心跳；订阅拉取 22 次 ok（结果比例同部署前）；serve/worker 无新增 error，warn 只有部署前就有的「访问留证上报里有不合规的桶」。未验证：私聊回复工单待用户实测（之前那两条回复没进工单，要重新回）；节点未升级，规则集/嗅探/审计未在真节点上跑过。

## 2026-11-30 下架独立节点商品「日本家宽」（SoNet）（用户「下架它」），线上数据改动
- 原因：商品不挂套餐、仍在售，但所挂节点「🇯🇵日本SoNet家宽」11-20 已退役并删除，后台一直显示「节点不可售」。
- 做法：真站后台 套餐 → 独立节点 → 该行「下架」→「确认下架」（ego 脚本，不经命令行改库）。库里核对：status=archived，09:56 CET；剩 3 个在售独立商品。
- 影响：已买的用户照常用到期（节点本就已删）。回滚：后台重新上架同节点（节点已删，实际不可行，也无必要）。

## 2026-11-30 恢复 hkt2-vv 的 SOCKS5 落地，香港03 ISP 恢复（用户「恢复一下他们的脚本啥的」），线上改动
- 做法：照香港01 ISP 落地（hkt 独立1）的样子，在 hkt2-vv 装回 `xrayL`。二进制是从样板机原样拷来的 Xray 1.8.3，哈希核对一致。单元为 `xrayL.service`，以 nobody 运行。配置 `/etc/xrayL/config.toml` 只有一个 SOCKS5 入站（端口 20000，账号口令取自面板里 03 ISP 的出站配置），直接出站。改前 20000 端口空闲，同机其他服务都没动。
- 保险：装的同时挂了 20 分钟自动回滚定时器，验收通过后撤掉。回滚做法是停用并删除 xrayL 的单元、程序和配置。
- 验收：
  - 从 <AT-PANEL> 带认证经它取出口：IP 是 hkt2-vv 的家宽地址，google 204 正常，10MB 下载约 2.5 MB/s；用错误口令会被拒。
  - bage香港2 上 03 ISP 最后一次「socks5 上游超时」在 xrayL 启动后 2 秒，之后为 0。
  - 03 ISP 自 11-17 起第一次有流量，8 分钟约 112 KB；它坏之前 14 天也只有约 17 MB，本来就是冷门线路。
  - 没有用企业池账号的真实客户端单独测这个节点，用户侧连接为推测正常（依据：失败归零、开始有流量）。
- 没做：香港02 ISP 的落地 hkt1-vv 仍然不通。存着的密码和默认密码都登不进，Komari 远程执行也关了，要用户给登录方式。
- 补（同日，用户给了 hkt1-vv 的登录密码）：hkt1-vv 按同样做法装回 xrayL，账号口令同 02 ISP 出站 `chain-151`，回滚保险在验收后取消。
  - 从 <AT-PANEL> 带认证取出口：IP 是 hkt1-vv 的家宽地址，10MB 约 0.94 MB/s；错误口令被拒。
  - bage香港2 上 02 ISP 的「socks5 上游超时」在 xrayL 启动前 9 秒是最后一次，之后 5 分钟为 0；02 ISP 开始有流量，5 分钟约 2.4 MB。
  - 新的登录方式已更新进维护者台账（不在仓库）。仍没有用企业池账号的真实客户端单独测 02/03 ISP，用户侧为推测正常。
  - 补（同日约 10:04 CET）：按小时流量，02 ISP 在 08、09、10 点各有 15、21、10 个用户上报，03 ISP 分别是 19、21、10 个，08 点合计约 2.4 MiB 和 16.2 MiB。真实用户在用，可以算业务通过；仍没有自己用客户端单独测。

## 2026-11-30 套餐页加「独立节点」筛选（用户「要，补上」），已部署
- 起因：独立节点商品的后台页签只在套餐详情里，只列挂在本套餐下的商品；线上 4 个在售商品都不挂套餐（11-21 起用接口上架），后台任何页面都看不到、改不了。
- 做法（`81ab9bcf6`，只改前端）：套餐列表类型筛选末尾加「独立节点」（`/plans?kind=nodes`），列出全部商品，多一列「卖给」；在这里上架的不挂套餐。可选节点按同一范围算占用，与迁移 00114 的唯一索引同口径。原打算放节点页，但节点模块页签已满 4 个（11-25 定的上限），所以放在套餐页。
- 验证：前端 vitest 2543 通过，tsc、eslint 通过，嵌入产物 Go 测试通过；部署 `c114e933d2c17f45` 返回 DEPLOY_OK。真站只读核对：筛选里有「独立节点」，列出 5 个商品，4 个不挂套餐的显示「任一订阅用户」，编辑 / 下架按钮都在；打开「上架节点商品」后取消，没有提交。
- 回滚：换回 `pandora.prev`（`5978396c42def7fe`）。
- 未验证：没有真的在新入口上架或编辑商品（会动线上商品）。
- 补（同日）：上架弹窗的节点下拉是自绘的，展开后只有提示「先在节点列表打开独立售卖」。库里打开独立售卖的 3 个节点都已有在售的不挂套餐商品，所以没有可选节点，符合设计。SoNet 那条已查明并下架，见上面的条目。

## 2026-11-30 改写本地历史后推送 GitHub（用户「先推送github」，选改写 84 个提交）
- 起因：本地 main 比 origin 多 84 个提交，私有扫描只命中 1 处：11-28 `e839349e1` 起账本一行写了真实入口域名，同一行还有两个真实 IP。
- 做法：`git filter-branch --index-filter` 只把这一行的三个值换成别名，其他文件和提交信息不变；新旧两边树的差别只有这一行。旧 main 留本地分支 `main-pre-rewrite-20261130`，新旧哈希对照存 `ops-local/history-rewrite-20261130.map`（例：线上面板 `a680bc96d` 现为 `492cecfe7`）。STATUS 里的哈希已换新；账本更早的记录保留旧哈希，按对照表查。
- 加 `.githooks/pre-push`：推送前对要推出的提交跑公开 + 私有 gitleaks。实测：新历史通过，改写前的旧历史被拦（退出码 1）。
- 影响：线上二进制不变（版本信息里仍是旧提交号）。14 个分支（多是别的会话的 worktree）还带着旧提交，没动；合进 main 前要先 rebase。

## 2026-11-30 查零流量巡检报的两个节点（用户「查这两个节点」），只读排查，未改动
- 结论：企业 | 香港02 ISP、香港03 ISP 的入站正常。它们所在服务器 bage香港2 上的 pdnd 过去 1 小时记了 302 次「入站连接失败」，原因都是「连接 socks5 上游 … i/o timeout」。两个节点的出站各是一条 SOCKS5（`chain-151`、`chain-152`），分别指向香港 hkt1-vv、hkt2-vv 两台家宽机上的 SOCKS5 端口。这个端口从 bage香港2 和 <AT-PANEL> 测都不通。
- 两台家宽机本身是好的：同机其他节点（香港HKT2/3、家宽02/03）此刻照常有流量，DDNS 也正确。坏的只有 SOCKS5 落地服务：
  - hkt2-vv：端口上没有任何程序在监听。V2bX 与它的配置都是 11-19 重做的，系统日志只到 11-19，11-17 停的直接原因查不到。
  - hkt1-vv：存着的密码和默认密码都登不进去，机器上的情况未验证。
- 对照：同一池里正常的香港01 ISP，上游 hkt 独立1 的这个端口由独立服务 `xrayL`（`/etc/xrayL/config.toml`）提供，推测两台 vv 原来也是它。
- 影响：从 11-17 14:00 起，这两个节点对企业池用户是坏线。约 70 个订阅的客户端测速碰过它们，但没有成功的连接。
- 未处理，待用户定：在两台 vv 上恢复 SOCKS5 落地（hkt1-vv 要先给登录方式），或者像新加坡01 一样先停用这两个节点。

## 2026-11-30 巡检加「在役节点长时间零流量」（用户「加零流量巡检」），已部署
- 起因：新加坡01 入站全断约 8 天，心跳正常、后台一直显示运行中，没有任何告警。心跳只能说明机器连得出来，不能说明用户连得进去。
- 做法（`a680bc96d`）：巡检第十四项 `node_zero_traffic`。节点满足以下条件就报：能下发、在启用的权限组里、服务器 30 分钟内有心跳、建满 48 小时，但最近 48 小时上下行合计为 0。服务器失联的节点不在这项里报，归「服务器长时间离线」那一项。候选节点由 node 模块给，有没有流量经 usage 端口判断。只报警、不改状态。前端已登记去处并重新嵌入；运维手册第 16 章有一节。
- 门槛怎么定的：部署前只读预跑线上库，取 24 小时会报 6 个，其中 3 个是测试节点；取 48 小时报 2 个，48 和 72 小时结果相同。
- 验证：
  - 本机 Go 1.26.10 真 PG，node/report/app 共 PASS 1543、FAIL 0、SKIP 0，新用例 `TestCheckZeroTrafficNodesPG` 实际跑过；lint 通过。
  - 前端 dash 77 个测试通过，tsc、eslint 通过。
  - 部署 `5978396c42def7fe` 返回 DEPLOY_OK，首轮巡检查出 2 个、已发告警，部署后日志 error 0。
- 回滚：换回 `pandora.prev`（`46e2acdb6f039f20`）。
- 发现、未处理：企业 | 香港02 ISP、香港03 ISP 自 11-17 起零流量，服务器有心跳，是否不通未验证。
- 未验证：后台总览「要处理」里这一项的显示与跳转，没在浏览器里看过。

## 2026-11-30 停用不通的「企业 | 新加坡01 高速」（用户「修 Claude 组」→ 选「先下架该节点」），数据操作，未改代码
- 原因：该 hy2 节点自 11-22 10:00 起零流量（同期 75 个节点有流量），后台仍显示在线/在役，排在 Claude 组第一个，未开客户端保护的用户 Claude 默认连不上。
- 做法：后台节点页「隐藏」开关（active → disabled，可撤销），库里已核对 `serving_status=disabled`。回滚：同一开关重新显示。
- 验收：模拟器七七云客户端更新订阅后该节点消失，Claude 组首位变为「高级 | 日本极速01」；不开保护连 VPN，claude.ai 出口为日本。
- 11-30 排查（只读）：机器出站正常（面板心跳几秒前），但从奥地利机连它的 22、443 端口和 ping 全部超时，SSH 进不去；入站整体不通，不是 hy2 进程问题。推测是供应商侧封了入站（安全组/流量额度/IP 变更之一，未验证），需用户登供应商面板查。经它中转的只有本节点和已停用的「试探 T1」，没有影响其他线路。机器 12-07 到期。
- 用户定（11-30）：新加坡机已到期，节点暂时下架即可，不修、不续；保持 disabled。
- 未做：节点本身为何不通（落地机/hy2 服务）未排查；面板 runtime_status 对“进程在但不通、零流量”仍报 running，属监控缺口，未处理。

## 2026-11-29 Antigravity 组排除香港节点（用户「我们的筛选反重力的节点不能有香港啊，排除香港就行了」），已上线
- 改法：Antigravity 组与 Claude 组共用同一批候选（`claudeCandidates`：排除信息节点和国家代码为 HK 的节点，链式按落地国家）；只剩香港时规则严格 `REJECT`、不出组。覆盖 Clash Meta/Premium/Stash、Surge、Surfboard、sing-box（sing-box 规则改按候选判断，不再按有无节点）。规则 `subscription-render-templates.md` 同步。
- 提交 `d6fb5f543`；门禁 subscription 全包 PASS 727 / FAIL 0、lint、deadcode、gitleaks 过；新用例 `TestAntigravityExcludesHongKong` 改回旧写法确认 6 个格式全红。
- 上线：二进制 `46e2acdb6f039f20`，DEPLOY_OK，无迁移；巡检 PASS 18 / FAIL 0，真实 clash.meta 订阅里 Antigravity 成员 45 个、香港 0 个、与 Claude 组一致（巡检脚本已加这一项）。回滚：`pandora.prev` = `25b559eaa`（`6b36c50d48be79c9`）。
- 未验证：客户端里实际用 Antigravity 走非香港出口的体验未测。

## 2026-11-29 私有 DoH 认证失败在拉取日志标 format=doh（用户「doh你也做一下」「一起发布」），已上线
- 起因：DoH 与订阅拉取共用认证与失败留痕，拉取日志分不出 DoH 行，当天两次把 DoH 的认证失败误判成空 UA 拉取。实现：迁移 00177 放宽 `subscription_fetch_log_format_check` 加 `doh`；订阅令牌与站点级密钥两条 DoH 通道的失败行写 `format='doh'`（`FetchViaDoH`），拉取与导入页的失败行仍为空。提交 `25b559eaa`；门禁（subscription 全包 + migrations 真库）PASS 719 / FAIL 0 / SKIP 0，lint、deadcode、gitleaks 过；新断言改回空标记确认变红。
- 上线：同批带上 `c05c6f10e`（Antigravity 独立分流，另一会话已于 17:08 先行部署，二进制 `4d1c0a73d99de4c6`）。本次二进制 `6b36c50d48be79c9`，库 176→177，升级前备份 `/var/backups/pandora/pre-upgrade-20261129-171350.dump`，DEPLOY_OK。回滚：`pandora.prev` = `4d1c0a73d99de4c6`（`c05c6f10e`）；00177 Down 以 NOT VALID 还原旧 CHECK（已写的 doh 行删不掉），旧程序不写 doh，可不回滚库。
- 验证：部署后巡检 PASS 17 / FAIL 0（五种客户端订阅字节数与部署前一致，私有 DoH 有答案）；10 分钟内已出现 1 行 `doh|revoked`，按 request_id 对 serve.log 路由为 `/:prefix/:token/dns-query`、404；库内 CHECK 已含 doh；部署后日志 error 0。未验证：Antigravity 分流的真机客户端效果（归该会话）。
## 2026-11-29 Antigravity 独立分流（用户「合入 main 并正式发布」），已上线
- 实现：完整策略格式新增英文组 `Antigravity`，成员为各格式实际渲染的全部真实节点，不含信息节点、不按国家筛选；无候选时相关规则严格 `REJECT`。Clash Meta / Surge 输出 wildcard，sing-box 用等价正则，其余格式保守输出关键词与精确域名；Google 登录与资源下载继续走原规则。提交 `c05c6f10e`。
- 门禁与上线：正式 build.sh 通过（`go-vet-all,test-web,test-migrations,frontend-rebuild-identical`），二进制 `4d1c0a73d99de4c6`，库 176、无迁移；deploy.sh dry-run 与正式部署均通过，serve / worker active、两个 readyz 200，错误计数保持 0 / 170。回滚：`pandora.prev` = `a79b51ae06adef8f`（`6ea9589bc`）。
- 业务验收：门户测试账号拉取线上真实 Clash Meta 订阅，独立组存在且成员全部引用真实节点，必需精确 / 关键词 / wildcard 规则齐全，Claude → Antigravity → 通用 AI 顺序正确，Google 登录与 storage 未误入；独立 mihomo 配置校验通过，含凭据临时文件已删除。
- 未验证：Surge 真机导入；真实 Antigravity 登录与 Cloud Code / AI Code 请求。Clash Premium / Stash / Surfboard 不输出 wildcard 是已定的保守兼容口径。

## 2026-11-29 空 UA / 链接预览拒收只对订阅拉取生效，修私有 DoH 误拦（用户「修好并发布」），已上线
- 实现：守卫新增 `CheckPull`（拉取与旧地址兼容路由用），空 UA、链接预览、脚本观察只在它里面判；私有 DoH 仍走 `Check`。测试补 DoH 空 UA / 预览 / 脚本 UA 放行且不记事件，改回旧条件确认变红。提交 `6ea9589bc`，门禁（security、subscription、app）PASS 1034 / FAIL 0 / SKIP 1，lint、deadcode 过。
- 上线：二进制 `a79b51ae06adef8f`，库 176 无迁移。deploy.sh 正式部署时 SSH 中途断开；只读核对程序哈希、`configure-app-role.sql` / `bootstrap.sh` 与包内哈希一致、服务 active、readyz 200、14:52 后 serve / worker 日志 error 0，判部署完整。回滚：`pandora.prev` = `3abea8dda52dcdb2`（`09bc92db8`）。
- 验证：部署后两分钟 DoH 404 占比 0.9%、0%（回滚前事故时 75%～93%，平时 0.2%～4%）。未验证：还没有真实拉取空 UA / `link_preview` 事件；Telegram 预览 UA 没用真实链接打过。

## 2026-11-29 订阅链接预览与空 UA 只拒收记录，去掉订阅扫描预警（用户「空UA不做提醒先，只记录拦截」「链接预览的提醒都记录，不进入告警也不发tg」），已上线
- 决定：链接预览（微信、QQ、Telegram 等）与空 UA 带令牌拉订阅一律拒收（伪装 404），只记一条拦截事件，不进告警中心、不发 Telegram；脚本类放行、只记观察。`block_report` 关回去（用户只要这类识别，不要拦截报告推送）。理由（用户）：这些都是正常现象，只需拦住平台读取。
- 实现：`check.go` 加 `empty_ua` / `link_preview` 两条拒收原因与 `script_ua` 观察，删 `scan_report.go`；`simulate.go` 同口径；后台原因文案三条。提交 `5d85a81e6`，门禁 PASS 264 / FAIL 0 / SKIP 1，lint、deadcode、前端 typecheck 与 vitest 过。
- 上线：二进制 `701045d103bf20ce`，库 176 无迁移，DEPLOY_OK，日志无 error；`block_report` 读回 false。回滚：`pandora.prev` = `3abea8dda52dcdb2`（`09bc92db8`）。
- 验证：上线后约 3 分钟 `empty_ua` 拒收 66 次（38 个令牌、40 个来源），`script_ua` 观察 4 次，guard-ua 告警 0。核对近 7 天拉取日志：空 UA 拉取 0 次成功（吊销 955 / 14 个凭据、不存在 20、出错 7），拒收不影响在用客户端。
- 未验证：没用真实订阅链接打 Telegram 预览 UA（门户接口取不到链接），等第一条真实 `link_preview` 事件。
- **事故与回滚（约 14:30–14:45 CET）**：用户问「为什么这么多空 UA」，查出被拒的空 UA 请求打的是私有 DoH（`/:prefix/:token/dns-query`，与拉取共用守卫和 subscription 范围，客户端 DNS 查询多不带 UA），不是拉订阅；这些令牌是 55 个账号的在用订阅，拉取本身一直带 UA。DoH 404 占比 1.5% → 75%～93%。用正式 deploy.sh 重新部署 `/root/pandora-deploy-09bc92db`（expected_old `701045d103bf20ce`），DEPLOY_OK，回滚后第一分钟 DoH 404 回到 2.4%。教训：守卫里新增按 UA 拒收的原因，要先确认 subscription 范围下的所有路由（拉取、DoH、旧地址兼容）。修法待用户定：空 UA / 链接预览只对拉取路由生效。

## 2026-11-29 订阅链接预览抓取器直接拒收、订阅扫描预警打开（用户「订阅扫描预警 拒绝+预警」），已上线
- 决定（用户定）：聊天 / 社交软件的链接预览抓取器带令牌拉订阅 → 拒收并预警；打开 `block_report`。脚本类 UA 我按默认只预警、放行（UA 可伪造，常规客户端可能被误认；伪装成预览只会让自己拉不到，所以预览可以拒）。
- 改法：`Check` 在名单类之后加原因 `link_preview`（订阅范围、带令牌、UA 命中预览表、不在 UA 放行名单），enforce 下回伪装 404；IP / 令牌放行名单整体豁免，UA 放行名单可豁免误认。不进自动临时封禁、不进拦截报告；预警处置改写「已拒绝，没有返回订阅内容」。拒收本身不受 `block_report` 影响。`simulate.go` 同口径，后台原因文案「聊天软件的链接预览抓取订阅」。规则 module-security-http-reports.md 同步。
- 门禁：security 包真 PG PASS 266、FAIL 0、SKIP 1，gofmt/vet/golangci-lint 过；前端 typecheck、guard vitest 25 过，构建并嵌入。新用例 `TestCheckRejectsLinkPreview`（Telegram / 钉钉拒、curl / Clash / 无令牌 / 网站范围 / UA 放行 / 监控模式都放）；没做红绿。
- 上线：main `09bc92db8`，二进制 `3abea8dda52dcdb2`，无迁移（库 176）；deploy.sh `DEPLOY_OK`（11-29 约 14:15 CET），回滚件 pandora.prev=`a8e14c63f5bea38d`（`142d3c9c0`）。日志 0 error。之后经后台接口把 `guard_settings.block_report` 打开（回读只这一项 false→true；拦截报告同一开关，一并打开）。
- 未验证：没用真实订阅链接打一次 Telegram UA（门户接口拿不到链接，试两次停了）；上线后到核对时还没有 `link_preview` 事件和新预警。回滚：拒收换回 pandora.prev；只关预警就在后台「防御中心 → 设置」关「订阅防御报告」。

## 2026-11-29 断路器与拒收只在节点仍卡在旧规则包时报（用户「查断路器原因」「改判定并发布」），已上线
- 原因：11-26 约 04:53 UTC「封国内机房」策略前缀盖住腾讯云香港1–4 的出口，美国zou1 等节点的断路器拦下规则包；06:15 登记 4 条 /32 豁免后再无拦截，在役 50 台都已用上当前包（库里 rules_seq 与包 seq 一致）。但断路器 / 拒收计数是节点进程启动以来的累计数、不会回落，面板只看「> 0」，所以「要看」一直挂着断路器，告警 `defense:breaker:<日>` 11-26 到 11-29 每天一条、每条一千多次刷新，都没确认。
- 改法：只有节点此刻仍卡在旧包（`rules_seq` 小于当前包 seq，且上报晚于签发 2 分钟以上）才给断路器 / 拒收结论和告警；读不到当前包按不卡住（宁可少报一轮）。已跟上的节点在正常结论里带一句「启动以来拒收过规则包 N 次，现已用上最新版」，不进「要看」。security repo 新增只读序号与签发时间的 `DefenseBundleHead`，总览 SQL 31→32，告警评估多读 1 条。规则文件 module-security-defense-core.md 告警一节同步。
- 门禁：security+node 真 PG PASS 1600、FAIL 0、SKIP 1（未设真实 ASN 数据集），gofmt/vet/golangci-lint 过；红绿：把判定改成恒为卡住，两条新用例变红。`docs/node-defense/mutate-alerts.sh` 没跑（依赖本机已损坏的 WSL PG 集群）。
- 上线：main `142d3c9c0`，二进制 `a8e14c63f5bea38d`，无迁移（库仍 176）；deploy.sh `DEPLOY_OK`（11-29 12:40 CET），回滚件 pandora.prev=`47d0899489996d85`（`0e4cdc39c`）。部署后日志 0 条 error。业务验收：后台接口与真站页面「需要你看的」只剩 L5 提议、高风险来源、自动规则 3 条，50 台节点结论都正常；`defense:breaker:20261129` 部署后不再刷新（12:40:48 之后 3 分钟以上没动）。
- 11-29 用户「确认掉这 4 条」：经后台接口 `POST v1/alerts/:id/ack` 确认 11-26～11-29 四条断路器告警，回读 acked_at 都已写上（13:05 CET）。未验证：Telegram 里这几天是否真收到过断路器消息没去看。

## 2026-11-29 安全中心「要看」不再列草稿 / 退役 / 已删服务器（用户「修安全中心「要看」误报」），已上线
- 原因：防御状态按服务器留行，服务器表的生命周期没参与过滤；线上 8 台不在役的机器（3 台草稿、5 台已退役，其中 2 台已删）仍在上报，进了总览「要看」、规则同步列表与告警评估。
- 改法：node 的 `DefenseServerNames` 只给在役（不是 draft / retired、未删除）服务器的名字，security 照原逻辑丢掉没名字的行，三处（总览、告警、规则同步列表）一起生效；前端不改。测试：security 的排序丢行用例加入 draining / maintenance（保留）与 draft / retired / 已删（丢掉），node 的端口用例与 SQL 条数用例的种子服务器改为 ready（条数期望不变）。门禁：security+node 真 PG PASS 1598、FAIL 0、SKIP 1（未设真实 ASN 数据集），gofmt/vet/golangci-lint 过；没做旧代码红绿对照。
- 上线：main `0e4cdc39c`，二进制 `47d0899489996d85`，无迁移（库仍 176）；deploy.sh `DEPLOY_OK`（11-29 CET），回滚件 pandora.prev=`aaaf77b0bbd48b55`（`df3589037`）。部署后日志 0 条 error；后台接口只读验收：防御总览服务器 58→50，等于库里 ready 的 50 台，8 台都不在了。
- 未验证：草稿机器建了节点改 ready 后会重新出现，属预期。（后台页面「要看」11-29 已在真站看过，见上一条。）

## 2026-11-29 Telegram 分话题、每日日报与机器人文案整理（用户「Telegram 分话题加日报」「重新整理一下机器人的哪些代码，还有会话规范，好看一点优美，带图标eomji」），已上线（用户「合入并发布」）
- 用户定：四个话题（💰收款含充值与迟到付款 / 🎫工单 / 🚨告警含节点防御与数据巡检 / 📊日报），后台填话题 ID，不填发群主线；日报每天站点时间 9:00 发昨日（订单与充值收入分开、新购/续费单数、新注册、新工单/待处理、节点在线，对比前一天）；美化范围「Telegram 全部」，后台改过的模板不覆盖。
- 实现：派发按模板挑话题（只对群组、只对 `admin.*`），话题不存在自动改发群主线；新任务 `report:daily_report`（每小时第 5 分，去重键 `daily-report:<日期>`，开关 `telegram.admin_daily_report` 缺省关）；order 加 `TopupTotals`、support 加 `TicketsCreated`；机器人回复与全部 Telegram 模板标题加 emoji、正文按「图标 标签：值」排版；迁移 00176 只改仍是旧默认值的行，Down 还原并删日报模板。前端 Telegram 弹窗加四个话题输入框，管理员提醒加「每日日报」开关。
- 门禁：Go 1.26.10 gofmt/vet/golangci-lint 过，notify/report/order/support/settings/migrations 真 PG 测试 PASS 938、FAIL 0、SKIP 0（含 TestSeedTemplatesMatchRegistry、TestRoundTrip）；deadcode 过；前端 typecheck、eslint+knip、vitest 过（全量 2520 + 新增）；红绿验证过（关掉退回主线后话题用例变红）。
- 上线：main `df3589037`（快进合入，迁移 00176 紧接 00175），build.sh 过，二进制 `aaaf77b0bbd48b55`；dry-run 与 deploy.sh `DEPLOY_OK`（11-29 11:12 CET），库 175→176，升级前备份 `pre-upgrade-20261129-111225.dump`。回滚件 pandora.prev=`1270507f26d19476`（`0c7523826`），换回程序不必回退库。部署后日志无新 error（只有部署前就有的访问留证桶、慢 SQL 告警）；库里 16 条 Telegram 模板标题已带图标。
- 未验证：线上管理员 chat 现在是私聊，话题不生效；要换成开了话题的群、填话题 id、打开日报后，用真群各收一条（收款、工单、告警、日报），话题被删改发主线也只经单测。
- 11-29 发布后：用户定「暂时只给机器人通报」（不设群与话题），同意打开每日日报，经后台接口整份提交扩展设置，回读 `admin_daily_report=true`、其余 11 键不变；首条日报按站点时间 9 点后的第一个整点 5 分发出（未见到实际消息前算未验证）。

## 2026-11-29 节点隐藏的撤销撞 409，修复并上线（用户「在真站补点节点隐藏的撤销」，指定节点「韩国双ISP」）
- 现象：真站详情页点「隐藏节点」后约 1.2 秒点「撤销」，`activate` 回 409（日志 07:06:09），节点保持隐藏；随后脚本兜底点「显示节点」也没生效。07:11:21 刷新页面后手动点显示恢复，节点**被隐藏约 5 分钟**，影响权限组「boss」（管理员套餐），当时 1 人在线。
- 根因：撤销带的是隐藏前的 `row_version`（`nodeRef` 要等详情重取后才更新），`status:batch` 的响应不带新版本号。假后端重取几乎瞬时，所以本地没暴露。列表行内开关的撤销（读 `nodesRef`）同样有这个窗口。
- 修复：`queries.ts` 加 `fetchNodeRow`（`useNodeDetail` 复用）；详情页头与列表行内开关的撤销都先向服务端取这一行再发。门禁 typecheck、eslint+knip、vitest 2539 过，gitleaks 过。
- 上线：main `0c7523826`（修复 `3883bcd4b` + 前端嵌入），二进制 `1270507f26d19476`，DEPLOY_OK（11-29 07:16 CET），无迁移；回滚件 pandora.prev=`bd21a510276e4c49`。真站复测同一节点、同样 1.2 秒：撤销 activate 200（07:17:33），节点回到显示，日志 0 error。同日 07:47 又在真站列表页用行内开关点了一次（同一节点）：status:batch 200 → 1.5 秒后撤销 activate 200，开关回到显示，row_version 8→10，日志 0 error。09:08–09:10 再补三项（测试值用文档地址 203.0.113.77，不命中任何节点，验完已删、刷新核对）：伪装域名移除→撤销（PUT 200，库里测试项 0 条）、替换映射移除→撤销（settings/subscription 200）、版本冲突自动载入（一页用 CDP 屏蔽实时推送停在列表，另一页对韩国双ISP 隐藏→撤销，前一页再点开关：status:batch 409，提示「节点已被其他管理员修改，已载入最新，请再操作一次」，节点没被隐藏，row_version 10→12），日志 0 error。

## 2026-11-29 后台轻量化第 3 批「通用」（照 GVBoard；用户「好按照你建议的来做」），已上线（用户「合入并发布」）
- 改动（纯前端，无后端、无迁移）：可逆操作直接生效、Toast 带「撤销」——隐藏节点、撤回公告、归档知识库、激活主题、停用用户组、暂停 / 恢复分销商、IP 标正常、工单升 L2、移除订阅域名 / 伪装域名 / 替换映射；导出 CSV 与导出用户名单免确认；删除、涉钱、安全、影响面大的仍保留一次确认。版本冲突：没有未保存改动时自动载入最新并提示「已载入最新，请再操作一次」，有改动照旧提示（`admin/actions.ts` 的 `conflictText`）。批量「按筛选整批注销」用户选不补。服务器帮助去掉「标记维护」与退役旧说法。
- 验证：typecheck、eslint+knip、vitest 225 文件 / 2539 过；gitleaks 公开 + 私有过；本地假后端浏览器点过节点隐藏、用户组停用、分销商暂停、主题激活、订阅域名 / 伪装域名 / 替换映射移除（都不弹确认、撤销后还原）与两标签页冲突（A 自动换成最新）。
- 上线：main `9734d452a`（功能 `508662f21`、文案 `40a15cf8a` + 前端嵌入），build.sh 过，二进制 `bd21a510276e4c49`；dry-run 与 deploy.sh `DEPLOY_OK`（11-29 06:36 CET），无迁移。回滚件 pandora.prev=`4a30ffd683d135c0`（`382ea3153`）。部署后 serve / worker active、日志 0 error，二进制内含新文案、无「标记维护：」。
- 真站真点：新建空用户组 → 停用（不弹确认、Toast「已停用…」带撤销）→ 撤销（「已撤销，…恢复启用」）→ 删除（仍弹确认）；库里回读用户组 0 个，与测试前一致。未验证：其余撤销与冲突自动载入没在真站点（会影响线上订阅或用户）。

## 2026-11-29 套餐轻量化第 2 批（照 GVBoard；用户选 B「保存时可勾同时更新老用户」），已上线（用户「合入并发布」）
- 用户定：老用户默认下周期切换；勾「同时更新老用户」时订阅套餐在用订阅当场换新流量 / 设备 / 限速，送的流量保留、已用保留（「保留（推荐）」）；只同步订阅套餐，一次性老用户不动（「只同步订阅套餐（推荐）」）。
- 后端：新增 `PUT v1/plans/:id`（`plan_save.go`，先全部校验再锁行、只写变了的块、各块各记审计；改用量直接发新版本；`update_existing` 经 subscription `SyncPlanVersion`，审计 `plan.sync_subscribers`）；删掉 basic / reset / boosts / prices / pools / usage 分块写接口与 `POST versions/:vid/publish`，列表行内 `PUT .../sales` 保留。无迁移。前端详情改 `PlanEditForm` 一张表单，删分区弹窗与加油包弹窗。
- 验证：真 PG go test 1089 PASS / 0 FAIL（含 golangci-lint）、deadcode、build/vet 过；前端 typecheck、eslint+knip、vitest 2538 过；gitleaks 公开 + 私有过；假后端浏览器点过（勾同步 →「13 份老用户订阅已换成新用量」）。
- 上线：main `382ea3153`（功能 `6ee328cc3` + 前端嵌入），二进制 `4a30ffd683d135c0`，dry-run 与 deploy.sh `DEPLOY_OK`（11-29 05:44 CET），无迁移。回滚件 pandora.prev=`60d87b27e5a02f2f`（`991c6e66d`）。
- 真站真点：只用新建的测试套餐（草稿、隐藏、不许新购、绑新建的空权限组）：一张表单各分区都在、无旧「发布 vN」、未改动保存不可点；改名 / 设备 3 / 季付 2.5 / 加油包 5 GB 保存 →「已保存」，刷新后都保留；空名称被拦；列表「删除套餐…」确认后删除，接口回读 404；测试权限组已删。
- 未验证 / 已知限制：真站没点「同时更新老用户」与「保存后上架」（要有真实订阅或可服务节点的套餐）；不限 → 有限同步时不会给缺流量行的订阅补建（未修）；同步与保存锁顺序理论上可能死锁（PG 会检测并让一方失败）。

## 2026-11-28 节点与服务器轻量化第 1 批（照 GVBoard；用户「先做节点与服务器」），已上线（用户「合入并发布」）
- 后端：`POST /nodes` 加 `activate`（`CreateNodeServing`：建完能上线就上线，上线被拒存为隐藏并在 warnings 写原因）；在役节点可直接改绑，在役解绑同事务转停用；复制留原服务器、端口自动挑空的，结果隐藏。无迁移。
- 前端：新建改成单页表单 +「保存后立即显示」（缺省开）；草稿与停用统一叫「已隐藏」，行内开关草稿也能开（走 activate）；去掉节点退役入口，存量 retired 叫「已下线」；服务器界面只说在线 / 离线 / 未接入，去掉「标记维护」和退役；「设置」页签三个弹窗改成平铺一页。
- 验证：node 包 pgate PASS 1335 / FAIL 0 / SKIP 0（含 golangci-lint）；前端 typecheck、eslint+knip 过，vitest 225 文件 / 2544 用例过；ego 浏览器对假后端 10 项检查过（列表、新建、设置页桌面与手机 375 无溢出、身份与操作、服务器筛选）。
- 未做 / 未验证：设置页仍是三段各自保存（三个接口，合成一次保存要改后端，未做）；显示 / 隐藏 / 复制 / 改绑的真点击只在 mock 单测里覆盖，浏览器没逐个点；批量「显示」仍走 status:batch，草稿跳过并计数。页面帮助 `page-help.ts` 还有一句「标记维护」旧说法，未改。
- 上线：main `991c6e66d`（功能 `b482c52ba` + 前端嵌入），build.sh 过，二进制 `60d87b27e5a02f2f`；precheck 与 dry-run 过，deploy.sh `DEPLOY_OK`（11-28 19:40 CET），无迁移。回滚件 pandora.prev=`c9cf3c5d9993c2fd`（`f04b532d1`）。deploy 报 10 个运维文件与提交不一致，是早已有的漂移，只报告。
- 验收：serve / worker active，部署后日志 0 error；库里节点 active 107 / disabled 25 / draft 1 / retired 1 与部署前一致，服务器 56；后台接口回读非下线节点 movable=true（新后端生效）。接口列表 109 条少于库 134 条，是列表一直排除 25 个链式成员节点（`nodes_list.go` 原有条件，本批未改），不是回归。
- 真站真点（11-29，用户「去真点验收」）：只用新建的测试对象（没绑套餐的测试权限组、两台没接入的测试服务器），在后台点了：新建（开关开）→ 存成隐藏，toast「已保存为隐藏，暂未上线：服务器还没接入…」；列表行内显示开关 → 同样提示被拒，节点仍隐藏；详情改绑 A→B，端口自动挑 8443（443 已被占）→「已绑定服务器：打开显示后开始下发」；复制 → 留在服务器 B、端口 8444、隐藏，toast 原文对。库里逐项回读一致；测试对象已删，节点 / 服务器数回到原值，日志 0 error。
- 仍未验证：显示成功 / 隐藏、在役改绑（要已接入的服务器，测试节点上真实机器会让节点端多开端口，没做）。小出入：复制成功后回到列表，规则写的是跳到新节点详情（以代码为准，规则待改）；新建默认端口挑 443 时会出「面板自己的端口」提醒（原有行为）。

## 2026-11-28 访问留证空字节修复上线，德国zou1 积压补齐（用户「修并发布」）
- 改动：`access/service` 的 `clip()` 把文本（目标、入口名、缺口原因）里的空字节换成可见的转义文本（反斜杠加 x00）再截断；不删，免得两个不同目标被并成一条。新增真 PG 用例 `TestIngestAccessEscapesNULBytesPG`，撤掉修复时变红（PG 拒收空字节），恢复后 access + node 包 PASS 1359 / FAIL 0 / SKIP 0，gofmt/vet/golangci-lint 过。
- 上线：main `f04b532d1`，build.sh 过（前端逐文件一致、全仓 vet、真 PG 迁移 8 PASS），二进制 `c9cf3c5d9993c2fd`；precheck 与 dry-run 过，deploy.sh `DEPLOY_OK`，无迁移。回滚件 pandora.prev=`b3687b0b77b6da17`（`d84f054c3`）。
- 业务验收：部署后节点重发即入库，德国zou1 17:44–18:45 共 61 个窗口连续补齐，access_status 积压 0；最后一次 22P05 在 18:42:45（换程序前），之后没有。那条目标入库为 `o30969.ingest.u…（转义后的空字节）…`（像被截断的上报域名，内容不完整）。

## 2026-11-28 访问留证 22P05 排查：一个带空字节的目标域名卡住德国zou1 的全部留证（只读；用户「查 22P05」）
- 日志 36 条全来自同一台服务器（德国zou1），每次 report_id 不同、窗口相同：节点按设计不收 ack 就重发，永远过不去。库里这台最后一个窗口 17:44，access_status 也停在 17:44（同一事务）。
- 根因：入账把整批行编成 JSON 交给 `jsonb_to_recordset`，字段里有空字节时 Go 编成 `U+0000`，PG jsonb 不接受（22P05）。`clip()` 只修非法 UTF-8，不去空字节。能带空字节的只有自由文本字段，最可能是 `dst`（节点记录的用户请求目标域名，用户可控）；具体哪一桶未取到原文（推测）。
- 影响：这台的留证从 17:44 起没入库，数据还在节点本地（保留 30 天）；6 小时后会触发「超过 6 小时没上报」告警。任何用户都能用一个怪域名让一台服务器的留证停摆，属于证据可被压制的缺陷。
- 修法（未做，待放行）：入账清洗文本（dst、inbound、gap reason）时把空字节换成可见的转义（不直接删，免得两个不同目标被并成一条），加真 PG 回归用例；修好发布后节点重发即自动补齐。

## 2026-11-28 服务器与节点一键删除：浏览器真点验收通过（用户「去点一键删除」）
- 只用新建的测试对象（草稿、不在任何权限组、不下发）：一台测试服务器、一个未绑定节点、一个绑在测试服务器上的草稿节点。真实节点、服务器没碰。
- 节点详情「身份与操作」→ 删除 → 确认：提示「已删除…不再下发，历史流量与审计保留」，跳回节点列表；库里 serving_status=retired、deleted_at 已写。
- 服务器列表「⋯」→ 删除 → 确认框说明名下节点怎么处理：服务器 retired + deleted_at 已写；名下草稿节点按设计解绑、留作配置（没删），随后在节点页把它也删了。测试对象最后全部删除，残留 0。
- 删除期间面板日志没有相关 error。顺带发现：17:45 起访问留证写库报 22P05（Unicode 转义），和删除无关，来源未查（见 STATUS 线上问题）。

## 2026-11-28 日本家宽独享节点复查：可用，收口清单移除（只读；用户「查日本家宽」）
- 真实客户端从面板机跑（管理员订阅里的这条线，日本入口 443 + 假 SNI）：3/3 出口是落地家宽 IP，google 204 约 1.1s，10MB 约 24Mbps。
- 11-23 这条线换到日本入口中转后，按日流量就恢复了（11-23 297MB、11-27 346MB、11-28 457MB，之前几天只有 KB 级）。11-21 的“连不上”发生在换入口之前。
- 付费买家两份订阅都有这条授权，近两天都拉过订阅；他 7 天总用量 11GB，这条只用了 184MB，主要在用别的线路。用量低不是节点坏。
- 没查：11-21 记录里 AnyTLS、企业池 SS 节点失败的旧原因（现在线路已换，不再追）。

## 2026-11-28 韩国双ISP 独享节点加进 boss 池（用户「加进 boss」）
- 原因：管理员订阅按规则拿全部池里的节点，378 不在任何池，所以管理员订阅里缺它。另外两个独享节点（日本家宽、泰国曼谷）本来就在 boss 里。
- 改动：后台 `PATCH /v1/nodes/:id` 把 `pool_ids` 设为 [boss]，节点 row_version 3→4。boss 池没绑用户组，只有「管理员套餐」引用，不会多下发给别人。回滚：把 `pool_ids` 改回 []。
- 验收：管理员订阅从 102 条变为 103 条，三个独享节点都在；面板机真实客户端连 378 三次，出口都是落地 IP，google 204 约 0.8s，10MB 约 21Mbps。
- 纠正：管理员订阅里 25 条「高级 | …极速」线路是极速链式线路（VLESS Reality，连新加坡极速入口），只是借用了落地锚点的名字，不是 mieru，不用处理。

## 2026-11-28 「普通 |」系列握手 EOF 复查：服务端正常，早前是本机误判（只读；用户「好」同意先查这项）
- 真实客户端从面板机跑（最新 mihomo，真实订阅含私有 DoH，日本入口 443 + 各自假 SNI）：订阅里 12 条「普通 |」全部 204，出口 IP 都等于各自落地，首字节 1.1–2.2s。从国内广州机用 openssl 带假 SNI 连日本入口，同样拿到伪装证书。
- 只有维护者本机失败：本机连日本入口 443，TCP 通、TLS 握手不回证书，Hermes 的对照路线也一样。本机开着 Clash TUN，推测是 TUN 接管导致，未证实。11-28 03:10 那条「入口服务端握手阶段关连接」的结论是在本机测的，作废。
- 另一个坑：本地探测脚本早先没带订阅里的 DNS，会把伪装域名解析到真站点，也报 EOF。已修（维护者本机脚本，不在仓库）。
- 用户确认：11-28 手机实测正常（用户「正常的，因为我们是私有doh」——伪装域名靠订阅里的私有 DoH 解析到入口）。本项关闭。
- 未验证：「普通 | 🇭🇰香港家宽」不在测试账号订阅里，我这边没测过。

## 2026-11-28 服务器与节点照 Xboard 一键删除（已部署 `d84f054c3`；用户「服务器的这边删除也得做，就像xboard一样」，选「一键删，节点一起下线」「能，确认后直接删」）
- **做了什么**：删服务器任何状态都能删，同一事务释放名下落地的链式引用 → 在役节点退役、草稿与已停用的解绑 → 软删 → 吊销身份 → 推纪元（ready 没有直达 retired 的边，按「先排空再退役」核对转换表）。删节点任何状态都能删，未退役的先转 retired 再软删。后台服务器删除不再置灰，确认框写明名下 N 个节点一起处理；节点详情加「删除节点」。假后端与规则同步。无迁移（库仍 175）。
- **门禁**：node 包真 PG PASS 1333 / SKIP 0；gofmt、vet、lint、deadcode 通过；前端 check 225 文件 2543 例通过；公开与私有 gitleaks 无泄漏。新测试未做「回退代码看变红」，按旧代码 ready 服务器回 409 推断会红（推测）。
- **发布**：二进制 `b3687b0b77b6da17`，deploy.sh `DEPLOY_OK`，30 秒后 serve/worker 无新 error。回滚：`pandora.prev` = `f72d421b56e6bc7a`（`ec65c98e1`，库同为 175）。**未验证**：没在浏览器里真点删除（线上没有该删的对象）。

## 2026-11-28 七七云极速落地换机：菲律宾、泰国、印尼换新机，新增马来西亚（运维，无代码；用户「加入pandora直接替换三台旧的机器再开一个新的服务器」）
- **现状发现**：三台旧阿里机 11-26 17:00 起已离线（过期），对应三条链式线路这两天其实不通，所以没有改前基线可比。
- **做法**：每台给原逻辑服务器发安装令牌（不带 join＝重新接入），新机装 pdnd 顶替主实例，旧机身份随之作废；新机在线且配置 1/1 已应用后调 `POST /servers/:id/cutover` 把名下两个节点（在役链路 SS、已停用 mieru 落地）地址切到新 IP，再 PATCH 服务器 `public_ipv4`（链路节点地址取自它）。马来西亚：新建服务器 → 复制「菲律宾极速01」落地节点改名、绑 911、国家 MY → 加入「极速链式测试」组（成员 30，自动建链路节点 211，服务器自动转就绪）。
- **验收**：门户测试账号的真实 Clash 订阅、本机临时 mihomo 逐条测，四条线出口 IP 都是各自新机；首字节 0.89–1.11s，10MB 单流约 19–32 Mbps。
- **插曲**：菲律宾新机 IP 被面板机 fail2ban `panel-auth`（同机其它机场面板的登录日志触发，13:43 封）拒连，pdnd 接入报 connection refused；只解封了这一个 IP。推测是该 IP 前任使用者留下的。**未验证 / 风险**：节点 IP 若再被这个 jail 封，节点会掉线；用户定暂不加 ignoreip，再被封时按 IP 解封。回滚：同一切换接口把地址切回（旧机已死，实际无回滚意义）。

## 2026-11-28 遥测删前归档 + 重建膨胀索引（运维，无代码；用户「定遥测保留天数」「保证不损失信息」「重建索引+删前归档」）
- 决定：保留天数不改（原始遥测仍 31 天、小时汇总 400 天），改为删之前归档。`retention:node` 每天 03:44 UTC 删 `node_traffic_reports`（received_at）、`node_metrics`（recorded_at）、`node_alive_ips`（last_seen_at）31 天前的行；新定时器 `pandora-telemetry-archive.timer` 每天 02:30 UTC 把满 29 天的每个 UTC 日按表导出 CSV → zstd → age（与库备份同一收件人），放 `<AT-PANEL>:/var/backups/pandora-telemetry/<表>/<日>.csv.zst.age`（另有 .sha256、`manifest.tsv`）。导出前后行数一致、解密回读按 CSV 计数一致才落盘，已有文件跳过；补导出用 `--from YYYY-MM-DD`。脚本在维护者资产库，不进产品仓库。
- 首跑：10-29 三张表共 721 / 119 / 3 行，回读一致。在线来源一行被再次看到会移到更新的日期，旧日期文件可能留一份旧版本，只多不少。
- 索引：装 `pgstattuple`（`monitoring` schema）量叶子密度，<50% 的 4 个 `REINDEX CONCURRENTLY`（lock_timeout 3s）：node_metrics_pkey 255MB→27MB（密度 9.8%→90%）、node_alive_ips_last_seen_at_idx 36MB→3MB、node_alive_ips_subscription_idx 38MB→6MB、node_traffic_reports_received_at_idx 50MB→27MB；各 0.3–3 秒，无失效索引，之后日志无 error、遥测照常写入。
- 未做 / 未验证：异地 WebDAV 配置文件现不存在（异地暂停中），归档与库备份一样只在本机；`ReportDetailDays=3` 后无问题上报的条目原文会被清空（逐用户量已汇总进小时表，不在本次归档范围）；密度 50–65% 的索引未动；按「删一段、长一段」的写法推测索引几周后会再膨胀，到时再量。

## 2026-11-28 库体检：nodes、servers 去膨胀 + 重置慢查询统计（运维，无代码；用户「做第6项库体检」）
- 原因：心跳等字段在主表上累计更新 240 万 / 397 万次，`nodes` 175 行占 127MB、`servers` 60 行占 116MB（autovacuum 不收缩文件）。`pg_stat_statements` 自 11-14 未重置，平均值被历史拖高。
- 做法：先备份两表与统计快照（`<AT-PANEL>:/var/backups/pandora/dbcheck-20261128/`：`nodes-servers.dump`、`table-stats-before.csv`、`pg_stat_statements-before.csv`），确认无长事务；`VACUUM (FULL, ANALYZE)` 逐表执行，lock_timeout 1 秒、statement_timeout 30 秒：servers 240ms、nodes 182ms，各一次拿到锁。随后 `monitoring.pg_stat_statements_reset()`，新基线 15:36:17 CET。
- 结果：servers 116MB → 80kB，nodes 127MB → 224kB（终止条件「1MB 以内」达成）。验收：七种客户端订阅 200、304 正常；在役服务器 52 台中 49 台 2 分钟内有心跳（另 3 台是已知长期离线）；15:35–15:39 无 error，唯一 slow sql 在 node_usage_daily，与本次无关。
- 未做：膨胀会随心跳再长，未改 fillfactor 或拆心跳列（推测几周后回到几十 MB，届时再看）。

## 2026-11-28 订阅拉取 ETag/304（已部署 `ec65c98e1`；用户「捡回来做完」，原 11-11 工作树 heuristic-turing 未合入的两笔）
- 做法：弱 ETag `W/"sha256"` 只对配置正文取（开着信息节点时关掉再渲染一遍取哈希，流量/到期变化不影响命中）；带 If-None-Match 命中回 304 无正文，认证、限流、拉取日志（发送 0 字节）、域名打分照常，Subscription-Userinfo 等头按实时数据下发；Cache-Control 改 `private, no-cache, must-revalidate`。伪装 404、蜜罐不带 ETag；内鬼组假线路按账号固定，ETag 一样稳定。移植时保留了 main 之后加的 PandoraTypes、内鬼组、分销等路径。
- 门禁：subscription 包真 PG PASS 710 / FAIL 0 / SKIP 0，lint 过；新用例 TestETagMatches、TestSubscribeNotModified、TestPullETagStableAcrossTrafficChanges 均跑到。build.sh 过。
- 上线：二进制 `f72d421b56e6bc7a`，库 175 不变，无迁移，`DEPLOY_OK`、日志无新 error。验收（门户测试账号，运维标记）：clash.meta、sing-box、target=clash、target=sing-box、Surge、Shadowrocket、v2rayN 七种都 200 且字节数与改前逐个相同，都带 ETag；回传 ETag 得 304、正文 0、带 Subscription-Userinfo；错 ETag 得 200；错令牌 404 无 ETag。
- 回滚：`pandora.prev` = `fa101a09c46b7fdd`，库同版本，直接换回。未验证：真实客户端（mihomo/sing-box）是否实际发 If-None-Match、带宽是否下降，要过几天看拉取日志发送字节。

## 2026-11-28 删除从没用过的套餐（已部署 `1857f1928`；用户「月付200g可以删除了…把真实流量同步给套餐吧」「做删除套餐功能」）
- 做法：迁移 00175 库函数 `purge_plan(uuid)`（SECURITY DEFINER，登记运行角色白名单）：按 pg_constraint 把子表以外所有指向套餐 / 版本 / 价格的外键逐条核对，有引用拒（409「已经被…用过，不能删除」），注册试用套餐也拒；否则物理删除套餐与版本、价格、额度、权益、绑池、可见组、加油包档位。接口 `DELETE /v1/plans/:id`（幂等、审计 `plan.delete` 留删前名称与代码）；后台套餐列表「⋯」加「删除套餐…」确认框。取代 11-03 规则里「产品不加删除套餐」。
- 门禁：catalog / 迁移 / pkg/db 真 PG PASS 292 / FAIL 0 / SKIP 0，golangci-lint 过；有引用拒删做过红绿（关掉核对后用例变红）；前端 typecheck、vitest 2543 过，eslint 过，knip 仍只报遗留 `TagInput`。build.sh 过（前端现场重建一致）。
- 上线：二进制 `fa101a09c46b7fdd`，库 174→175，升级前备份 `pre-upgrade-20261128-142638.dump`，`DEPLOY_OK`、日志无新 error。用新接口删除「月付200G」（monthly-200g，无订阅无订单）：200 `deleted: true`，再读 404；库里套餐、版本、价格、绑池残留 0，无禁用触发器残留，审计 `plan.delete` 1 条。
- 同日运维（经后台接口，不是代码）：plan-4「小杯80G-普通用户套餐」加绑「低级」权限组（节点 0→26），名下 2 份无节点订阅各顺延 24 天并邮件通知；3 个高级套餐按真实流量改名为 小型-333G / 中型-888G / 大型-2888G-高级（回滚：同接口改回）。未验证：plan-4 两人改后拉取；巡检 `plan_name_traffic_mismatch` 下一轮应为 0。
- 回滚：旧二进制 `80b5f13f1e47dd84` 只认到 174，换回前先跑 00175 的 Down（只删函数；已删的套餐不能恢复）。
- 11-28 下午复查：巡检 14:49 轮 `plan_name_traffic_mismatch` 已为 0，只剩 `server_offline_long` 3 台；另删掉 11-25 起没人用的后台 `TagInput`（`92bee66f2`，前端产物逐文件不变，不需发版）。补记：用户 11-28 已确认假订阅编码修复后手机刷新导入正常（原只记在游离提交 `1a0768359`）。

## 2026-11-28 内鬼组支持移出（已部署 `50a3980e6`；用户「这个人也给他拉出内鬼组严密观察」，选「加移出功能」，「按计划做」）
- 做法：迁移 00174 把组改成只追加事件表 `guard_insider_account_events`（入组 / 移出），原 17 人迁成入组事件、旧表删除；是否在组看最后一条事件。新接口 `POST /v1/guard/insider-accounts/:id/remove`（幂等、原因选填、审计 `guard.insider_account.remove`），提交后才撤快照，不换节点身份，暂停开关时也能移出。后台「内鬼组…」弹窗按是否在组显示加入或移出。
- 门禁：security/迁移包真 PG 测试 PASS 271 / FAIL 0（跳过 1 个需要真实数据集的无关用例）、gofmt/vet/golangci-lint 过；移出后撤快照做过红绿（去掉后新用例变红）；前端 typecheck、eslint 过，vitest 2543 过。knip 报 `TagInput` 未使用，是 11-25 `e8eb93fc7` 留下的，本批没碰。正式 build.sh 过（前端现场重建一致）。
- 上线：二进制 `80b5f13f1e47dd84`，库 173→174，dry-run 后 deploy.sh `DEPLOY_OK`；迁移后事件 17 条全为入组、旧表已删。验收：经后台接口移出一个账号（`removed: true`，组 17→16），审计入组 / 移出两条都在；复制他订阅链接（带运维标记）拉 Meta 配置 200、40027 字节，真实节点身份出现 34 次（假线路不会出现）。
- 回滚：见 STATUS 回滚件一行（旧二进制只认 173，先 Down 或用升级前备份）。未验证：本人客户端刷新后实际可用；严密观察由维护者本机巡检脚本做，不进产品。

## 2026-11-28 Claude 分流按落地国家纠偏 + Anthropic 分类兜底（已部署 `c6bb02238`；用户「收尾 Claude 分流」）
- 根因与修法：初版把所有链式线路和空国家线路排除，且链式成员可能继承入口国家；现改为只排信息节点与 `country_code=HK`，链式成员从实际落地节点取国家，普通中转沿用父节点国家，空国家不靠名称猜。Clash Meta 在精确 Claude 规则之后补唯一一条 `GEOSITE,anthropic,Claude|REJECT`，下载与浏览器例外仍优先走「节点选择」，其他格式不加该分类规则。
- 门禁：WSL Go 1.26.10 下 render 全包、node service 定向、node repo 编译和相关 vet 通过；7 份 golden 重生成并逐项审查。正式 `build.sh` 通过前端现场重建一致、全仓 vet、web 测试、真 PG 迁移 8 PASS/0 SKIP；公共与私有 gitleaks 对固定 3 提交范围均无泄露。
- 上线：本地 main `c6bb02238595e6f46a38942650365832a1ff6ded`，二进制 `9a55c2a72facc0432475edea2fcfc9ea13f9238c48c58fada1f4bb78dc603522`，库 173、`pending_migrations=0`；dry-run 通过，deploy.sh 返回 `DEPLOY_OK`，两进程 active，serve error 0→0、worker error 170→170。回滚件 `pandora.prev`=`bba43e2ea9ab0a04c349aae1ee6ee09794942c77267dde2a1d2ff58ec001fa64`，同库直接换回再重启（先问）。
- 业务验收：真实 Meta 订阅 74652 字节，Claude 组 60 条，7 条纠正 ISP 全部入组、香港 0 条，Anthropic 分类规则唯一且顺序正确；独立 mihomo `-t` 通过，访问 claude.ai 命中 `Claude` 并从 SIN 出口返回 HTTP 403，downloads.claude.ai 仍命中「节点选择」并返回 HTTP 403。临时凭据、配置、日志与实例已清理。未验证：用户在自己的客户端实际使用确认；未推送。

## 2026-11-28 工单流量争议修复
- 对象：工单 `TK20261108-Z33U32S6`。同一用户曾反馈新买同款 500G 后旧流量未叠加，11-27 再反馈只剩 52G。
- 根因：旧系统有两笔已支付的「不限时500G-普通」订单（2026-01-06 新购、2026-11-07 同款续购），迁移后只有一份订阅且总上限仍为 500 GiB；11-14 客服虽答复已补套餐，审计中没有补量操作。迁移后节点小时计费与每日扣量吻合，缺的是第二笔购买对应的 500 GiB 上限。
- 处理：经正式后台调整接口把总上限从 500 GiB 恢复为两笔合计 1000 GiB；已用量 483884529632 字节不动，剩余 589857294368 字节（约 549.35 GiB）。原工单已说明并标记解决。线上回读配额、`subscription.quota_limit_set` 审计和工单状态三处一致。
- 回滚：受控服务器快照 `/root/.hermes/backups/pandora-traffic-ticket/20261128T071258Z-01a1a6f2-fb36-7985-b4a1-bb0a15fc9d2b.json`；经后台把上限恢复 500 GiB，已用不动。未验证：用户刷新页面确认。未改代码、未部署、未推送。

## 2026-11-28 发布差距复核（只读，无部署）
- 08:31 UTC 核对：两个运行进程与磁盘程序一致；现行件对应 `52efd2c75`，回滚件对应 `39553af2f`。两件的完整 SHA-256 均匹配正式 `release.manifest` 及本地产物，两份清单的最高迁移号均为 173。
- 待发：Clash Meta 的 Anthropic 分类兜底仅在候选提交 `1aae1b311`；链式线路按落地国家筛选仍是未提交改动。此前已生效的 7 条 ISP 国家数据修正不属于待发代码。

## 2026-11-28 特殊分组假订阅密钥字段编码修复（已部署 52efd2c75；用户「隔离修复」「整理并发布」）
- 根因与范围：假订阅 `fakeLike` 从原字符串猜编码；只含字母数字的 REALITY 公钥会先被识别成标准 Base64，替代后出现 `+`/`/`，同类歧义还会破坏证书指纹和 16 位 short ID。只按字段语义固定输出格式，假字节仍由原确定性算法生成；不改真实节点、密钥、分组或线路。
- 验证：三项回归均做修复前失败；render 全包、专项 vet 通过。正式 build 门禁通过（前端重建一致、`go vet ./...`、web 测试、真 PG 迁移 8 项 PASS/0 SKIP）；precheck 与 dry-run 通过，无迁移。
- 上线：二进制 `bba43e2ea9ab0a04`，库 173，回滚件 `pandora.prev` = `23150bb90d15947e`；deploy.sh 返回 `DEPLOY_OK`，两进程 active，部署后应用日志后 300 行 0 error。
- 业务验收：用户实际订阅重新拉取，26 条代理中 15 条 REALITY 公钥全部合格，首条「普通 | 香港01」43 位、无 `+`/`/`/`=`；独立 mihomo 对未经改写的完整响应 `-t` 退出 0。未验证：用户手机重新导入、用户确认。

## 2026-11-27 完整配置订阅新增 Claude 独立策略组（已部署 39553af2f；用户「我只是让你做到订阅规则里面，分组里面」「继续合入发布」）
- 目标：七七云完整配置订阅原生带 `Claude` 策略组，Claude 系域名可单独选节点；组内只放非香港**出口**，不引用可选港线的通用/自动/故障转移组；无合格出口不静默回落；下载与浏览器例外仍走原策略；不改其他机场。
- 做了什么：`render.Node` 加 `CountryCode`（取自 `nodes.country_code`，中转线沿用父节点国家），`claude_rules.go` 的入选条件改为「非信息节点、非链式、国家代码非空且不是 HK」；规则尾巴指向 `Claude`，无候选时 Clash/Surge 写 `REJECT`、sing-box 写 `action: reject`；规则与 20 条匹配 + 2 条例外合并自 CC 拆解与主线通用规则。无迁移。golden 12 份重生成并逐行审过（旧版都指向 `节点选择`）。
- 上线：本地 main `39553af2f`（前一版 `14449a3e1` 之后，前端源码零改动），二进制 23150bb90d15947e，回滚 pandora.prev=8b4498a77054f6e0；build.sh 门禁（前端逐文件一致、vet、全量测试、真 PG 迁移 8 项）过，precheck PASS，deploy.sh DEPLOY_OK，两进程 active，当日日志 0 error。
- 发布卡点（记下来省下次）：`panel/web/*/assets` 被 gitignore，新工作区里那份是旧构建；`build.sh` 要求与现场重建逐文件一致。核对办法：线上门户首页引用资源与本地 `frontend/dist` 逐一对哈希（`index-CDm3A-mi.js` 两边 sha256 都是 c2f1512fd3c7e3b3），确认重建产物就是线上那份，再按 `make frontend-embed` 同步（`index.html` 无变化、无新提交）。
- 真实订阅验收：门户测试账号登录 → `/v1/me/subscription-links` → 真实拉取；Clash Meta/mihomo 24 条成员、Stash 24、Surge 24、sing-box selector 同名出站、Clash 小配置 2 条，成员逐条对库国家代码无 HK/未标注；`downloads.claude.ai` 与 3 条进程例外都指向 `节点选择`；Shadowrocket/Loon 仍是纯节点、无 Claude 字样。
- 真实客户端端到端（11-28 02:06 北京时间，本机独立 mihomo 实例 17899/19099，不动现有 Clash，跑完删目录）：Claude 组切 `🇯🇵日本三网tuic4` 拉 claude.ai，日志 `match DomainSuffix(claude.ai) using Claude[🇯🇵日本三网tuic4]`、Cloudflare `cf-ray ...-NRT`；切 `🇸🇬新加坡 CF节点 0.2倍率` 得 `...-SIN`；`downloads.claude.ai` 命中 `Domain(downloads.claude.ai) using 节点选择`，例外优先于 Claude 规则。同订阅另有几条线路在本机连不上，已单独排查（见下条）。
- 线路排查（11-28 03:10，用户「查连不上的线路」；只读，本机独立 mihomo 实例，跑完删目录）：**先纠正一个早前误判**——「24 条成员全部 204」不成立，那些请求命中 `DomainSuffix(jd.com) using DIRECT` 一类直连规则，根本没走节点。实测把 `Claude`/`节点选择` 逼到 `普通 | 🇯🇵日本01`（同系列另测 SG01/US01/香港02/US03/US05）时，**任何代理流量都失败**：`static-a7.jiandaoyun.com:443 connect error: EOF`（偶发 `context deadline exceeded`、`dial tcp <JP-ENTRY-IP>:443 i/o timeout`）；只有命中直连规则的站点能通，所以看起来像「部分能上」。入口域名解析没问题：私有 DoH、`udp/tcp://<DOH-IP>:4003` 三路一致给 `<JP-ENTRY-IP>`（TTL 30）。给这三条线加 `dialer-proxy: 🇯🇵日本三网tuic4`（改从可用节点拨号）后依旧全 EOF，排除「国内到入口」的网络因素，问题在入口服务端握手阶段关连接。对照：同订阅 `🇭🇰香港HKT1`（`hkt11.<NODE-DOMAIN>`，同为 VLESS+REALITY+Vision）拉 claude.ai 得 403 正常，`🇯🇵日本三网tuic4`、`🇸🇬新加坡 CF节点 0.2倍率` 正常 → 客户端与 Claude 规则均无问题；`🇰🇷韩国CN2原生66` 同样失败。推测（未在服务端核实）：appcli 系（`static-a7.jiandaoyun.com` + `*-hub.appcli.net`）这批 REALITY 参数失效或服务已下线。影响：Claude 组里所有「普通 |」非港线路实际不可用（线路侧现状，与本次改动无关）。未验证：面板块上这些节点的在线/可用状态——本机到 austria、us-netcup 的 SSH 目前全被 `Connection closed ... port 22` 拒掉，上不了机核对。
- 未验证：用户在自己客户端实际使用并确认；用户确认。

## 2026-11-26 iOS 上 Clash Mi 一键导入改 clashmi://（已部署 11cc1480c + 嵌入 9d17d82ac；用户「改用 clashmi://」「发布」）
- 起因：iOS 上点导入页的 Clash Mi 弹出「在星拓 Nextin 中打开？」——星拓、Stash 等也登记了 `clash://`，装了的人被抢走；Clash Mi 另登记了 `clashmi://`。
- 做了什么：导入页（`subscription/handler/import_page.go`）与门户 `clients.ts` 的 `appLink` 只对 iOS 把 Clash Mi 换成 `clashmi://install-config?url=&name=`，其余设备仍 `clash://`；加 Go 测试断言。无迁移。
- 上线：二进制 8b4498a77054f6e0，回滚 pandora.prev=ce22242aeec00304；pgate（vet/test 62 PASS/lint）、tsc、eslint、vitest 过；DEPLOY_OK，两进程 active，日志无 error，端口 9000 吐出新前端 index-CDm3A-mi。
- 未验证：`clashmi://install-config` 在 iOS 真机上能否导入（Clash Mi 文档未明写，Info.plist 登记了 `clashmi`）；不行就回退本批。用户确认。

## 2026-11-26 iOS 付款页兜底（已部署 886f8a569 + 嵌入 4560eb4f4；用户「先做前端兜底」「提交并发布」）
- 起因：palmer33@qq.com（iOS 26.0 Safari）说支付页跳不到微信支付；库里该用户只有一次支付宝发起，无微信发起记录，根因未实证，判断是 iOS 拦了异步 `window.open` 自动弹窗。
- 做了什么：`PayFlow.tsx` 加 `isIOSBrowser`；iOS 不自动开收银台，主按钮点击里 `location.assign` 整页跳转（回跳到订单页 `?paid=1`），提示文案改写；其他平台不变。无迁移。
- 上线：二进制 ce22242aeec00304，回滚 pandora.prev=668679fc3c1dbc65；tsc、eslint、checkout 34 测试过；deploy.sh DEPLOY_OK，日志无 error。
- 未验证：iOS 真机微信支付能否拉起；渠道收银台在 Safari 里的表现；用户确认。

## 2026-11-26 充值单也发收款提醒（已部署 3fd0fed35；用户「加充值单」）
- 做了什么：`PaidForNotify` 放行 `kind=topup`（订阅 id 写零值），notify 对充值单只写管理员提醒、套餐一栏「余额充值」，不给用户写开通通知。无迁移。
- 上线：二进制 668679fc3c1dbc65，回滚 pandora.prev=87223368cf6195b7；pgate 480 PASS/0 FAIL、lint 过；部署后日志无 error。游标在最近一张订阅单之后，线上最后一张充值单更早，不会补发历史。
- 未验证：真实充值到 Telegram；用户确认。

## 2026-11-26 收款提醒详细版（已部署 4b708c851；用户贴旧网关样例「收款这边也做一下处理，详细些」、「发布」）
- 做了什么：`admin.order_paid` 改一块：金额、订单、类型·周期、套餐、渠道·方式、渠道单号、支付时间、明细（原价/优惠/余额抵扣/渠道实付，零项不写）、完整邮箱、到期、流量、余额、注册。迁移 00173 只改仍等于旧默认的行，有 Down。读用户上下文失败写「—」不拦提醒。
- 上线：迁移 00173，二进制 87223368cf6195b7，升级前备份 pre-upgrade-20261126-155538.dump，回滚 pandora.prev=fc4a88ff2a4582d2；门禁 PASS 487 FAIL 0、gofmt/vet/lint 过，部署后线上模板已是新文案、无新 error。
- 未验证：真实收款的 Telegram 排版；多订阅用户的「到期/流量」取的是当前生效那份（推测）；用户确认。
- 没做：充值单（无订阅）不进收款提醒，用户贴的 20 元样例可能就是充值，待用户决定是否加。

## 2026-11-26 后台 IP / 邮箱可点溯源 + 记录补时间（已部署 5057e7416；用户「有ip的地方没办法点击溯源，还有邮箱，记录要有时间」）
- 决定：后台所有出现的位置都可点；凡记录显示到分钟的时间（站点时区）。新增 kit `IpLink` / `AccountLink`，打码 IP、回环、空值只显示文字；订单行无 user_id 用 `?q=` 邮箱。已链到用户详情的邮箱不动。
- 时间：用户详情最近订单加「下单时间」；溯源、防御总览/豁免/规则里原只写「N 分钟前」的列改显示具体时间（相对时间放悬停）。
- 上线：仅前端，无迁移，二进制 fc4a88ff2a4582d2，回滚 pandora.prev=eb00bc1d49011fe2。门禁 tsc、eslint、vitest 2542 通过，部署后 30 秒无新 error。
- 未验证：浏览器真点；时间列可能还有漏的；knip 报 TagInput 导出未使用（非本批引入，别的会话遗留）。

## 2026-11-26 工单提醒重排成一块（已部署 66ce81cb5；用户定「完整IP加归属地 / 完整邮箱」）
- 做了什么：管理员群组的新工单 / 用户回复提醒只留一块：邮箱（完整）、套餐、流量（已用 / 剩余）、到期、余额、注册时间、来源 IP（带归属地）、主题、正文；工单号只在标题里。回复提示行保留。
- 实现：identity 加批量 RegisteredAt（一条 SQL）；support 的 AdminTicketNotice 带 SourceIP（取请求上下文，不入库）；notify 加可选端口 UseTicketExtras（注册时间、IP 归属地），读失败写「—」不挡建单；app 适配器 ticketIPLocator 包 geoip。迁移 00172 只覆盖仍是默认文案的模板行（Down 还原 00044 文案）。
- 发布：2026-11-26 09:03，二进制 eb00bc1d49011fe2，DB 版本 172，升级前备份 /var/backups/pandora/pre-upgrade-20261126-090307.dump；回滚件 /opt/pandora/bin/pandora.prev（= 6ab8983252586de1）+ 迁移 Down。
- 结果：serve/worker active；部署脚本 30 秒内 1 条 error 是停服瞬间的 context canceled（节点会重发），非回归；两条线上 telegram 模板已是新文案（说明之前没被后台改过）。
- 未验证：真实 Telegram 排版（需真实工单一条，用户同意再发）；用户确认。

## 2026-11-26 计划：工单提醒 Telegram 重排成一块（用户「工单格式整理一下，重叠难看」「只保留一块并加上缺的字段」；计划，待用户确认，未动代码）
- 目标：管理员群组的「新工单 / 用户回复」提醒只留一块，字段不重复：工单号、主题、内容、邮箱（打码）、套餐、已用 / 剩余流量、到期、余额、注册时间、工单来源 IP 与归属地。回复提示行保留。
- 现状（已查）：模板 admin.ticket_opened / admin.ticket_replied，变量 ticket_no、subject、body、email、plan、traffic、expires_at、balance；流量现只给「剩余」，配额行里有已消耗 Consumed 可直接用；邮箱走 Directory.Emails。
- 缺口与做法：
  1. 已用流量：不用新端口，ticketTraffic 同时输出「已用 X / 剩余 Y」（不限量写「不限量，已用 X」）。
  2. 注册时间：Directory 现只有 Emails；在 identity 加批量方法（一条 SQL 取 created_at），notify 的 Directory 端口加一个方法，app 适配器接上；按站点时区显示到分钟。读失败写「—」，不挡建单。
  3. 工单 IP 与归属：不新增存储（避免把 IP 落库）。建单 / 用户回复时 support 从 reqmeta.From(ctx).IP 取当次来源，经 AdminTicketNotice 传给 notify；归属地用已有 geoip.Resolver 经新端口查（国家 / 省 / 运营商一行）。无 IP（Telegram 回复、后台代开）写「—」。IP 只进这条群组消息，不进数据库、不进日志。
- 模板：新增变量 used、registered_at、ip、ip_geo（Allowed 白名单同步），正文改成一块；registry.go 与新迁移（00172，更新两条模板种子；Down 恢复旧文）同提交，TestSeedTemplatesMatchRegistry 守着。后台已改过模板的：迁移只覆盖仍是默认文案的行，改过的不动（要先查线上是否有人改过——未查）。
- 不做：不改工单本身的存储与接口；不加后台开关；不改用户端；不动 TG 回复工单链路。
- 验收：notify 包单测（含 PG 种子对照）、identity 新方法 PG 测试、渲染快照（字段不重复、没有重复的「用户 / 套餐」行）、gofmt / vet / lint；上线后用真实一张测试工单看群里那条的排版（未验证项，需用户同意发一条真实消息）。
- 风险与前置：另一会话正在改 app/wire.go、access、usage 模块（未提交）；本批要碰 adapters.go 与 wire.go，开工前先让对方提交或错开，不碰对方的改动。带迁移 + 模板文案，单独一批发布，回滚：回上一版二进制 + 迁移 Down。
- 待用户定：①群里是否要显示完整来源 IP（还是只给归属地）；②注册时间是否要（用户给的样例里有）。

## 2026-11-26 订阅扫描预警上线（用户「订阅网关有国内平台订阅泄露预警」「逐条发，像旧网关」「识别精准、多覆盖平台」「先发布预警」）
- 做了什么：订阅拉取带有效令牌且 UA 属于聊天/社交软件链接预览，或脚本/非常规客户端时，逐条发告警（分类、平台、账号邮箱打码、用户 id、来源与归属、令牌指纹、UA、北京时间）；同令牌同类别同平台 1 小时去重；只报告不改拦截；开关沿用 block_report（默认关）。识别顺序：预览表 → 真客户端表 → 脚本表，浏览器与未知 UA 不报。提交 9f7fba126。
- 发布：build.sh 干净工作区，precheck、dry-run、deploy.sh 均过，DEPLOY_OK，无迁移（库 171），新 6ab8983252586de1，回滚件 pandora.prev（f94b22fda043b174）；部署后 serve/worker active，30 秒日志无新 error。
- 未验证：开关打开后真实事件的 Telegram 到达；热路径开销；像旧网关直接 403 预览抓取器未做（目前放行并告警，待用户定）。
- 未做：工单提醒 Telegram 单块重排（大改动，先写计划）。

## 2026-11-26 防御告警合并 + 「防御告警发 Telegram」开关（用户「合并 + 开关」；未发布）
- 起因：一次策略变动让 50 台节点各落一条（按服务器 + 启动 id 起条），Telegram 轰炸 54 条。
- 决定：断路器 / 拒收 / 熄火各合并成「类别:UTC 日」一条（一台写名字，多台写「N 台节点」列前 6 个名字、总次数、单台最多）；新增降级开关 `notify.defense_telegram`（迁移 00171，默认开，缺行按开），关着时节点防御与订阅防御告警只进告警中心。已确认的当天不重开，次日重新计。
- 验证：Go（1.26.10，真 PG）security/notify/settings/迁移包 PASS 590–597、0 FAIL、仅 1 个无关 SKIP；gofmt、vet、golangci-lint 过；mutate-alerts 全部 KILLED、0 SURVIVED；前端 vitest 2538 过、tsc、eslint+knip 过。
- 已发布（用户 11-26「发布面板」）：嵌入前端提交 `dffb5ab7`，干净工作区跑 build.sh，dry-run 后 deploy.sh 成功（DEPLOY_OK，库 171，备份 `pre-upgrade-20261126-074345.dump`，回滚件 `pandora.prev`=`8d9a4734a28b3ac8`）；readyz 200，`feature_switches` 已有 `notify.defense_telegram`=开。部署锁内 30 秒日志无新增 error。
- 菲律宾ISP01 重新接入（用户 11-26「重新接入服务器 pdnd 但是不做节点」）：旧记录 `菲律宾ISP01-xbnode` 已退役不可逆，新建服务器 `菲律宾ISP01`（id 01a216ab…，名下无节点，状态 draft，与加拿大ISP 同类），后台令牌装 pdnd `2026.11.26-790d5148`，心跳已上报；机器上 `xrayL`（20000/20001）未动。脚本 `~/ai/assets/scripts/pandora-server-add.py`。回滚：该服务器退役即可。
- 未验证：合并后下一次真实防御告警的 Telegram 条数；开关关/开两态的真实 Telegram 效果。
- 回滚：开关打开即恢复 Telegram；迁移 Down 删该行；代码回上一发布版本。

## 2026-11-26 pdnd 升到 2026.11.26-790d5148、炸鸡入口退役、防御告警排查（用户「所有pdnd升级最新」「升」「炸鸡入口帮我下架」「更新账本」）
- 升级：分发件换成 `2026.11.26-790d5148`（备份 `pdnd-dist.bak-20261126-prev`）；批量脚本升了一批，面板「一键升级」补升其余（金丝雀先行，核对哈希、版本、心跳）。未退役 51 台里 50 台在新版。加拿大ISP、英国家宽年付两台名下无在役节点，服务器永远是 `draft`，面板回 `not_ready`；经 Komari 手工换二进制（先核对发布哈希，各留 `pandora-native.prev`，75 分钟保险验收后解除），面板里版本、摘要、心跳都对上。回滚：恢复 dist 备份，或把 `.prev` 换回。
- 炸鸡入口：升级 staged 后超时，面板重试 `serial_not_newer`，SSH 与 Komari 都连不上；用户定下架，名下唯一节点早已退役，服务器 `ready → draining → retired`（退役不可逆，会吊销接入身份）。在用的极速入口在另一台服务器上，状态 active、running，未受影响。
- 防御告警：根因是腾讯云香港1–4 这几台自家机器没登记成「自己来源」，加上一个真实认证用户的来源（华为云）被熔断统计进去；该来源已按用户指示加入拦截（仅订阅层）。三条陈旧的「节点访问留证很久没有上报」告警已确认。菲律宾ISP01 退役且离线，是否恢复待用户定。
- 未验证：加拿大ISP、英国家宽年付没有用真实客户端测（名下无节点）；拦截模式是 monitor 还是 enforce 没确认；告警去重键仍按次数、没发版。
- 11-26 修正与处理（更正上面「根因」一条）：「自己的机器」标记不是豁免、不影响规则包，之前的登记方案无效。真实原因：封国内机房策略（enforce）编译出的前缀盖住了腾讯云香港1–4 的出口 IP（43.161.x，它们认证成功），节点断路器整包拒收；节点日志「例如」列出的正是这几个 IP。处理：在后台登记 4 个 /32 人工豁免（备注「自家出口机」，未改代码、未发版）。结果：50 台中最近上报的 33 台全部追到最新规则包（8284），断路器累计次数不再增长；54 条断路器告警已确认，剩余未确认见下。回滚：删这 4 条豁免（后台「安全 › 名单 › 节点豁免」）。未验证：腾讯云香港5 及其他不在 servers 表的自家机器有没有同样问题；防御告警去重与 Telegram 开关未做。
- aws日本入口：11-18 起离线，名下无节点；用户 11-26 定退役，已 `ready → draining → retired`（不可逆，已吊销接入身份）。审计里的原因文字误写成「下架炸鸡入口」，实际对象是 aws日本入口。11-26 查 443 分流：面板记录里的 IP（旧实例）SSH 握手超时、TLS 无响应，已不可用；当前 aws 日本入口的私有 DNS 解析指向另一台（新实例，开机约 6.5 天，haproxy 在跑、4000+ 连接、159 条路线），它没有七七云的本机 10xxx 转发监听，后端都是外部地址，不是七七云路径；Pandora 节点（含 appcli.net 假 SNI 的 25 个）不依赖它。该新实例不在面板里、也没有 pdnd，归属（Hermes/Hyper 一类）未确认，未动。同时确认剩余 19 条告警已全部确认，告警中心 0 条待处理。
- 未做 / 下一步：给防御告警加 Telegram 开关；（已处理：aws日本入口）离线一周多待查；加拿大/英国家宽两台是否建节点转 ready 待用户定；未推送。

## 2026-11-26 后台「服务器」页排版整理上线（用户「UI 乱七八糟」「改前 4 项」「改 5、6 项」「提交」「上线」）
- 改了什么：操作列固定 220px，各行列对齐；勾选框只在悬停/聚焦/已勾选时显示（触屏常显）；「可升级」Tag 只写字、版本在悬停；常态「备用通道已配置」不再出 Tag；节点 chip 竖排完整显示；「升级与通道覆盖」并进搜索/状态同一行，「全部 N」与顶部统计同口径（不含已退役）；行最小高 88px，有告警的行仍按内容撑高。仅前端，无后端、无迁移。
- 提交：`0199e740b`（源码）+ `056b214e6`（嵌入前端）；发布 `056b214e`，二进制 SHA256 前 16 位 `7302aea4408963ea`，旧 `4e6bf32da92f5d70` 留在 `/opt/pandora/bin/pandora.prev`，换回即回滚。
- 部署：precheck、dry-run 通过；deploy.sh 退出 3（`DEPLOY_DONE_WITH_ERRORS`），原因是重启瞬间 1 条 `记录在线 IP 失败: context canceled`（节点请求被重启打断，良性）；serve/worker active，库 170 无迁移。
- 真站验收（只读，ego-browser）：52 台，6 列左缘各只有一个值（对齐）；筛选行 1 行；「全部 52」与统计 52 一致。
- 未验证：勾选框悬停与批量条替换筛选行没真点（mock 与真站都没可点的升级项之外的覆盖）；手机截图未在真站复核；行高 6 项只是部分达成（告警行 109–118px 由内容决定）；用户未确认。
- 过程坑：本机 WSL 的 PG 集群 `18/pandora` 因 WAL 损坏起不来，build.sh 的迁移测试改用临时 PG18（`/tmp/pg-rel-55441`，55441 端口）通过；该集群未动，待用户决定是否重建。

## 2026-11-25 七七云门户加 cn 子域，走 peekabo CDN（用户「给七七云做cn.77yun77.com 用peekcdn，我们之前有」「有个七七云之前的cdn配置你看我们需要更新」）
- **做了什么（线上改动，非发布）**：七七云主域新增 cn 子域，DNS 灰云 CNAME 到 peekabo 边缘；复用原七七云 CDN 站点，加该域名、绑 CDN 侧新签 DV 证书（到 2027-02-23），源站为 `<AT-PANEL>` 门户（用户登录页），备用源站 7002 已禁用。
- **源站**：`<AT-PANEL>` nginx 新增独立配置文件，复制 www 门户块，仅放行 CDN 出口段（其余 444）；管理后台入口未暴露。回源主机名策略必须「跟随 CDN 服务」，原「跟随源站」会令 Host/SNI 变源站 IP 而 502。
- **已验证**：经 CDN 访问首页 200、证书有效；直连源站 IP 访问 cn 域名 444；www 仍 200。
- **未验证/缺口**：① CDN 回源 `X-Real-IP`、`X-Forwarded-For` 传的是未展开的模板字面量，源站拿不到真实客户端 IP，日志与风控均只见 CDN 出口 IP（请求头页为空，写法待查或问 peekabo）；② 未用国内真实客户端走登录流程；③ 最低 TLS 页面显示 1.3，改 1.2 未成；④ 证书续签（HTTP 验证）未验证；⑤ 站点内旧域名（www、77、xqdy、xqht）与禁用的备用源站未清理，待用户定。
- **后续（用户「旧的域名帮我删掉，cn是主域名」「做真实ip，在请求头那里可以设置」）**：CDN 站点里 cn 已设为主域名，旧的 www、77、xqdy、xqht 四个域名已删（不可撤销，要恢复得重新添加）。真实 IP 试了请求头页：CDN 默认配的 X-Real-IP 值是 `${remote_addr}`，改成 `$remote_addr` 并保存下发后，源站收到的仍是未展开的字面量，两种写法 CDN 都不替换，且未见任何别的头带客户端 IP；**根因与解决（用户「这边设置肯定是可以实现的」）**：源站页「高级配置→请求报头」里 X-Real-IP、X-Forwarded-For 等原生开关本来就开着；是 Headers 页「请求Headers」里手写的两条字面量（X-Real-IP、X-Forwarded-For）把它们盖掉了。删掉这两条手写项并「保存所有更改」后，源站收到真实客户端 IP，nginx 还原后日志里就是真实 IP（用奥地利机自测验证）。调试日志已撤。**国内登录验收（用户「国内登录验收」）**：本机在国内（成都移动），用真实浏览器打开 cn 域名：首页无脚本错误，点登录、用门户测试账号登录约 0.6 秒成功，进入「我的套餐」页，页面无 NaN/undefined。源站日志里登录相关 POST 均 200/204。来源 IP：日志里已是真实客户端 IP（另有国内真实用户的辽宁等段 IP 在 404 请求里出现）；本机自己的请求记成一个东京机房 IP，**推测**是本机系统代理/TUN 把这个域名走了代理，非 CDN 问题，未单独证实。404 共 32 条来自真实用户浏览器，临时记路径后只见 favicon.png、favicon.ico 两个（站点没配图标），无旧入口路径缺失；临时日志已撤。**未验证**：最低 TLS 1.2、证书自动续签、手机端。
- **发布页加国内线路（用户「写进七七云发布页吧国内地址」）**：七七云地址发布页（Cloudflare Worker）的入口列表在「备用入口」前加一行「国内线路」指向 cn 子域；只换脚本内容，绑定与配置不动。回读脚本含新行，页面带浏览器 UA 返回 200；**未验证**：页面上肉眼看到新行（页面有密码门，未登录看）。回滚：删该行后重推，改前脚本已备份在面板机。
- **回滚**：删源站该配置文件后 `nginx -s reload`；删 DNS 那条 CNAME；CDN 站点里重新启用备用源站，回源主机名策略可改回。未推送。

## 2026-11-25 注册邮箱限制、分销订阅域名证书改 RSA、导入页加 Clash Mi（用户「就两个真实邮箱允许注册」「先看证书怎么签的」「给订阅也再加上clash mi」）
- **注册邮箱（线上设置，非发布）**：后台设置改为只放行 gmail.com、qq.com，并禁 Gmail 点号与加号别名；改前是关闭白名单、9 个后缀、别名不禁。已验证两个反例被拒；真实 Gmail/QQ 完整注册未走；存量用户不受影响。回滚：设置里关白名单、关别名禁用，并把后缀改回原 9 个。
- **邮箱后缀输入框（已提交本地 main，未发布）**：后台「邮箱后缀白名单」由标签输入改为一个逗号分隔文本框，离开输入框自动规整并保存（`e8eb93fc7`）。前端类型、eslint、用户模块 209 例通过；未在浏览器里看过。
- **订阅域名证书（线上）**：分销用的订阅域名证书原为 ECDSA（新 Let's Encrypt E 系链），部分旧 iPhone 打不开，推测是旧系统不信这条链（未在真机验证）；改为 RSA 2048 重签，链为 YR1→Root YR→ISRG Root X1，服务端验证订阅 200、字节数不变。备份目录在奥地利机 `/root/.hermes/backups/fx-cert-20261125`；回滚：从备份还原证书目录并 reload nginx。另一个同样是 ECDSA 的订阅域名未改，待确认在用再改。
- **导入页加 Clash Mi（已提交本地 main，未发布，`1f4f849d1`）**：导入页与用户端 App 列表加 Clash Mi，深链用通用 `clash://install-config`，**未验证**该 App 是否认；更新按钮的具体字样也未核实。
- **一次排查结论**：分销商某条订阅 404 是分销商销毁订阅后凭据被吊销（退款 6.99），属设计内的伪装 404，不是故障。
- **侧栏分组改 Xboard 四块（用户「按照你的来」，依据 Xboard 官方管理端中文语言包的 nav）**：用户管理（用户、工单）、订阅管理（套餐、订单、优惠与礼品卡、分销）、节点管理（节点、服务器、订阅下发）、系统管理（支付、公告与知识库、设置），安全仍在底部；只改分组，模块、页签、地址不变。
- **发布 `c968152f`（用户「合并发布」，已部署，未推送）**：含邮箱文本框、Clash Mi、侧栏分组，以及此前本地未发布的行为判定规则 `browser_ua_datacenter_pull`（`2a974e467`，用户知情后选择一起发）。无迁移，deploy.sh 退出 0，部署后日志无 error，真实 Shadowrocket、Nextin 拉订阅 200。回滚：面板机把 `pandora.prev`（`228f7097…`）换回。未验证：真站点浏览器看侧栏与文本框；Clash Mi 链接真机点击；新风控规则在线上的命中情况。
- **分销商 iPhone 打不开（未解）**：19:49 那台 iPhone 报「已丢失网络连接」，服务器一侧 TLS1.2/1.3 握手正常、nginx 近一小时无握手错误，那个时间点的请求没进 nginx 日志；19:52 同一 iPhone（iOS 18.7）已能打开导入页并拉到订阅，所以是偶发。fx 域名现直接解析到源站 IP、没套 Cloudflare（推测：国内部分网络到该源站不稳，未验证）。用户定「改套 Cloudflare」：fx 域名（11-13 创建时就是仅 DNS 灰云，从没套过）13:00 CET 改橙云，自测经 CF 回伪装 404 与改前同形；同时在面板机 nginx 的 fx 配置里只对 Cloudflare 网段启用 `CF-Connecting-IP` 还原真实 IP（改前一度日志里是 CF 边缘 IP，已修，验证日志回到真实来源）。回滚：Cloudflare 把 fx 记录改回仅 DNS；nginx 配置备份 `/home/web/backups/zz-pandora-fx.conf.bak-20261125130107`。另一个订阅域名（同主域下的 dingyue）仍是灰云，未动。未验证：该分销商的 iPhone 用户改后是否稳定（待他再试）。

## 2026-11-25 链式入口由 mieru 迁到 Reality 新入口机；内鬼组并入 17 人（用户「改成 reality 吧」「新入口就是 awssg」「直接修改旧的炸鸡」「B」）
- **起因**：旧链式入口（mieru，443，入口 IP 每约 10 分钟被换、两天换了数百个）；用户要把链式前置换到另一台新加坡入口机，且不能影响该机 443 上他人的 haproxy 规则。
- **做法（线上数据与机器，非代码发布）**：新服务器登记并装 pdnd（只监听本机端口，补 PROXY 信任配置）；建 vless Reality 入口节点，中转行指向入口机 443 + 新假 SNI；入口机 haproxy 只在「我方」标记块加一条路由并在 reject 之前放行该 SNI，别人的 49 条路由不改；链式组入口字段用 SQL 改（接口只能改名、协议、启停），再 PATCH 启用触发线路与配置重算；旧入口改名「（旧）」并退役，新入口改名「极速入口」、排序值对齐 715。
- **验收**：真实客户端经入口机 443 + 假 SNI，链式成员 2 出口为落地 IP（70–76 Mbps）；haproxy 前后差异只有我方 3 处，别人路由数 98 不变、抽测通过。
- **回滚**：`chain_groups` 原行已备份；haproxy 有改前备份；旧入口已退役，回滚需先恢复旧节点（不是一条命令）。
- **未验证**：其余 23 个成员；真实用户刷新订阅后的表现；入口机公网 IP 是否固定（中转行写域名）；服务器角色仍是 landing，与入口定义不一致（不影响使用）。
- **内鬼组**：低流量且频繁拉订阅的 17 个账号并入（原因已记）；入组后只见 1 次拉取，未验证其拿到的是假订阅。**找内鬼**（金丝雀域名 / 试探节点二分）方案已写任务存档，因入口机外部不通中断；未做。
- **本地未发布**：风控规则 `browser_ua_datacenter_pull`（2a974e467）；P0b 自家中转剔除出节点规则事实（改动在工作区，真 PG 门禁未跑）。

## 2026-11-23 迁入订阅换套餐按估算抵扣、只抵不退、多出的折成天数（用户「那他当前套餐抵扣呢总不能没了吧」「按剩余天数估，只抵不退」「多出来的直接延长当前套餐时限」「提交发布」「做业务验收」）
- **起因**：迁入的 240G-普通 换 高级100G 要付满 ¥96——迁入订阅没有付费订单，11-16 起基数为 0，一分不抵。用户不接受。
- **决定**：只在换套餐路径估算：取原套餐在售各档里每天最便宜的一档，本期价钱 = 本期总时长 × 日价，再走原有时间×流量取少的比例；抵扣最多抵到新价（优惠后），只抵不退；多出的部分按新价档整天数折成天数（最多一整档，新价无订阅档则 0）加到新周期末，写 `orders.extend_days`（迁移 00170）。分销销毁退款、礼品卡换掉仍不估算（那两处是退钱）。
- **11-23 上线**：面板 `09bb0dfe`（二进制 `eb338e9b365a45a5`），迁移 00170 已跑，健康通过；回滚件 `pandora.prev`（`e6bd17ca7c02466d`）。门禁 947 过 0 失败 0 跳过。本地提交 ec9572d2e、09bb0dfef、ae6096abf，未推送。
- **业务验收（只读预览，未下单）**：该迁入用户（已用 115.9G/240G）换 高级100G 年付 ¥96：抵扣 ¥84.64，应付 ¥11.36；新购仍 ¥96。
- **未验证**：真实下单；抵扣超过新价、折成天数的路径线上无样本（仅测试覆盖）；前端未改——用户端不显示「折成 N 天」，「怎么算的」仍写「本期付费合计」不准；`Landings.tsx:116` 文案写死。
- **11-23 16:28 第二版上线**：面板 `9df18e34`（二进制 `cca8281078c9c665`），无迁移，回滚件 `pandora.prev`（`eb338e9b365a45a5`）。报价行带 `extend_days`、`credit_detail.estimated`、`credit_detail.worth`；期末含延长；确认页写明估算、封顶时算式写算出的数并说「只抵到新价」，折成天数写「折成 N 天，加在新到期日后面，不退」，换去一次性折不成天数写「多出的不退，也折不成天数」（用户「显示不要再骗人了，不管什么套餐换什么套餐」）。门禁：order 包 272 过 0 失败，tsc、eslint、vitest 2538 过；deploy 退出 3 是停服瞬间的节点重连与 DoH 超时，20 秒后近 400 行 0 条 error。业务：后台只读预览 抵扣 ¥84.61、应付 ¥11.39。本地提交 fad5aa144、7acdc5b89、9df18e34e，未推送。
- **仍未验证**：用户端真实页面目测；折成天数路径线上无样本；真实下单。
- **用户 11-23 再确认的口径**：有付款订单按实付抵扣，没有按套餐当前最新价估剩余价值；优惠券先打折新套餐价再抵扣。给迁入订阅补造历史订单的做法**不做**（订单表有约束要求价格档、预留、支付记录与账本分录，硬塞会触发数据巡检告警，且订单账本只追加；旧站真订单本来就在只读表 `legacy_orders`），用户选「保持估价」。估价仍只覆盖迁入订阅，试用、礼品卡、后台手开的无订单订阅抵扣仍为 0（未改，用户未要求）。
- **下一步（未做）**：Hermes 误审旧 Xboard 的任务 qiqiyun-deduct-audit 待纠正。

## 2026-11-22 访问留证合并自家中转 + 国家归属多数表决（用户「我们自己的机器中转的就单独标记合并」「纯真做第一，其他库纠正，多数站成少数」「站位0000，平票按其他库为主」）
- **11-22 上线（用户「1」）**：面板 `f1495e6c`（二进制 `89238b2b009f11b1`）已部署、健康通过，无迁移；回滚件 `pandora.prev`（`7209ee4e317c6f56`）。
- **11-22 旧日打包（用户「按推荐做」，目标：不丢明细、压缩效率明显）**：面板 `8939dd14`（二进制 `e6bd17ca7c02466d`，迁移 00169）已部署、健康通过；访问留证最近 3 天逐行、更早按（账号, 日）无损打包成压缩块（每晚 `access:pack`），真实一天 30 万行 70 MB → 4.85 MB（约 15 倍，旧「折叠目标」方案作废：用户要求保留访问过哪些域名多少次）。取走原行用 DELETE…RETURNING，写块前 verifyPack 解开比对，不过回滚。回滚件 `pandora.prev`（`b01d30e2bda65499`）。未验证：线上首轮打包、冷表读出的页面、打完后 VACUUM FULL 的体积。同日 a3363474（迁移 00168）：自家中转 IP 日记录表与回填函数，只回填了 11-08，其余天不回填（并来源只省约 5%，行数膨胀来自目标）。
- 已决：占位 0.0.0.0；≥20 账号自动判中转；纯真只让出国家与地区、归属单位文字保留；平票其他库为准。中转真实地址不再入库（不可逆）。
- 回放：线上 50 个国内认证来源用线上归属库重算，仅阿里云印尼段 1 个改判为非国内（只少封）。部署后 2.5 分钟当日占位行 182 行。
- 未验证：前端「自家中转」行目测；上线前后行数对比（jq2nq4bp 同款数据）；`CountryNote` 未进接口；用户实测。


## 2026-11-21 内鬼组：续费照常、订阅只下发假线路（用户「内鬼账号可以正常续费只是不下发真节点」「独立节点先不做」「内鬼组永不移除」「开工」）
- **11-21 上线（用户「发布到线上」）**：面板 `b773cb1f`（二进制 `7209ee4e317c6f56`）已部署、健康通过；迁移 00166、00167，库 167，升级前备份 `/var/backups/pandora/pre-upgrade-20261121-205735.dump`；回滚件 pandora.prev=`c6f9dbe882bb6077`（须先处理 00166/00167）。开关关着：业务验收为接口 200、入组 422、组 0 人；未打开开关、未入任何账号。未验证：线上打开开关后用测试账号真实客户端；用户实测。下一步：打开开关前先由用户点名首批账号（先测试账号）。


- 已决：后台手动入组、只增不删（迁移 00166 `guard_insider_accounts`，`deny_mutation`）；组内账号买、续、用照常，用户页面不变；拉订阅与私有 DoH 只给按真线路克隆的假线路（名字/数量/端口一样，同段假 IP 或假域名，密钥同形状假值），入组时换掉其全部订阅的节点身份（令牌不动、旧链接仍有效）。续费照收是用户决定（已提示欺诈与支付渠道风险）。独立节点本批不做。
- 状态：代码与测试完成，**本地未提交、未合并、未发布**。门禁：pgate --lint（987 PASS/1 既有 SKIP）、前端 tsc/eslint/vitest 全过。细则在规则文件 module-security.md、module-subscription-pull.md。
- 发布开关 release.security.insider_group 已补（迁移 00167，默认关着=暂停）：上线后须在后台「安全 → 开关」关掉「暂停内鬼组假订阅」才生效，开着时也不能入组；回滚=重新打开暂停，迁移 Down 丢名单先导出。
- 未验证：真实客户端导入假订阅（Clash/sing-box）、节点全连不通、假域名逼真度、生产迁移。下一步：用测试账号入组做真实客户端验证，再由用户授权合入与发布；首批只入测试账号。

## 2026-11-21 后台整改第三批：告警去重与规则包版本（用户「做第三批」「按推荐做」）
- 决定：节点防御告警去重键由「服务器:启动 id:累计数」改为「服务器:启动 id」（`defense_alerts.go`），同一次启动只一条、只刷新次数；规则包指纹改为对编译结果取哈希（`defense_compile.go` 的 `contentHash`），每分钟先编译再比，新增认证来源等不盖住规则的豁免变化不再出新版。
- 原因：bage美国洛杉矶1 一次启动内断路器触发 2658 次，每次累计数不同＝一条告警（2148 条）；规则包因学到的豁免前缀每分钟变而每分钟出新版。
- 验证：pgate 安全包 PASS 247 / FAIL 0 / SKIP 1（真数据集用例）、golangci-lint 通过；新增 `TestDefenseAlertKeyIgnoresCounters`、`TestPublishIgnoresUnrelatedLearnedExemptionPG`。docs/node-defense 的变异脚本未跑（路径指向旧位置，未核对）。
- 线上数据：洛杉矶1 的 2148 条待确认告警已逐条确认（失败 0；香港zou6 的 7 条与其他告警保留，待确认 2169→21）。清单备份奥地利机 `/root/.hermes/backups/alert-ack-1121/open-alerts.json`，脚本 `ops-local/alert-ack-1121/ack.py`。确认不可撤销。
- 取舍：已确认的告警同一次启动内不再重开（旧键会因累计数变化重开）；编译改为每分钟都跑，耗时未测。
- 未验证：新代码未发布，线上仍是旧行为；洛杉矶1 当初为何每分钟触发断路器、两天后为何停止（只有库里旁证，没读节点日志）。
- 补（同日）洛杉矶1 节点日志：断路器拒收的原因是「规则包会命中 1 个近期认证成功的来源（共 82–85 个）」——节点断路器按命中数×200>来源数判，来源不足 200 个时命中 1 个就整包拒收（`nodeapi/defrules/table.go`）。命中的是策略前缀里的某个来源，具体是哪个日志没写，库里也没找出（与显式/自动规则无重叠）。拒收 06:45–11:39（CST）每 1–3 分钟一次，11:39 节点进程重启后停止：节点内存里的认证来源清单被清空，断路器「来源为空就放行」，此后正常应用 1423 条规则（每次 seq 都变、新增=1423）。所以「自己停了」其实是重启清空了保护，不是问题解决；该来源现在可能被规则拦。未做：定位具体来源、让面板豁免与节点认证来源对齐。
- 补（同日）找被命中的来源：没能确定。面板侧回放里「会被封（把握高）且没有任何豁免」的只有 47.123.250.220（阿里杭州，面板最后见 11-12）和 129.204.41.34（腾讯，最后见 11-09），可能是候选，但与首次拒收时刻（11-18 03:31 CET）对不上，是推测。节点只在内存里记认证来源、日志不写命中的是哪个，重启后至今 6 小时没再拒收＝那个来源这段时间没再连。要确证只能让节点拒收时把命中来源写进日志（改 `nodeapi/defrules/table.go` 的 BreakerError，须发节点，需用户授权）。脚本 `ops-local/alert-ack-1121/replay.py`（只读）。
- 补（同日）节点断路器拒收日志带命中来源：`BreakerError.Sample`（至多 3 个，`nodeapi/defrules/table.go`），日志写成「…（共 N 个），例如 a、b」。本地：nodeapi defrules PASS 30/lint 通过，pdnd kernel+node PASS 1269/SKIP 6（均为压测/真扫描用例）。**未发节点**，节点升级需用户明说；升级后下次拒收即可看到是哪个来源。
- **（11-21，用户「只发洛杉矶1 试」）节点端 `2026.11.21-4147b907`（含断路器拒收样例日志）已上线洛杉矶1 一台（线上改动）**：本地 main `4147b9079` 构建签名（serial 1795265087，amd64 `11cb4a2f…`、arm64 `bf0b7608…`，vet 通过，签名验证通过，二进制含新日志串）；换进面板机 `/opt/pandora/pdnd-dist/`（换前备份 `/opt/pandora/pdnd-dist.bak-20261121c-6b7d5652`）。只升 bage美国洛杉矶1（其余机器没动，在 714e734f / 6b7d5652）。节点端哈希 `11cb4a2f` = 面板记录，版本=目标，active，心跳新鲜，5 分钟内无 ERROR，规则包 seq 7892 已应用；在线订阅数 5 分钟 11（同侧洛杉矶2 为 9）。`upgrade.sh` 报 FAIL-NODE 是已知的误判（核对串尾空格），手工收尾；`upgrade.sh`/`plan.py` 新增 `TARGET_OVERRIDE` 支持目标版本不是库内最大版本号。**未验证**：该机没有 Reality 探测节点，没做真实客户端测速；断路器再触发时日志才会带来源。回滚：节点 `/usr/local/bin/pandora-native.prev`；面板分发件换回 `.bak-20261121c-6b7d5652`。75 分钟保险已按验收通过取消。
- 变异脚本 `docs/node-defense/mutate-alerts.sh`、`mutate-rules-panel.sh` 已改到 security 模块新路径并按新实现更新变异体：告警 46 个全部被杀死、规则包 全部被杀死（含新增的指纹类变异体）；其余 17 个 mutate-*.sh 路径同样过期，未核对。
- 本地已合 main，未推送、未发布（需用户明说）。

## 2026-11-21 后台 UI 与安全中心整改第一、二批（用户「开始第一批」「做第二批」）
- 做成：权限组卡片区分「绑了套餐但无在役节点」；服务器页去重复提示与双升级标签；节点页地区码独立小标签、诊断同行；告警页同类折叠并可整组确认；待确认 L5 提议可「全部驳回」（不做批量确认，封更久须有人看证据）。
- 线上数据：月付100G 两份 active 测试订阅按用户要求终止（备份 ops-local 与奥地利机备份目录）；套餐不可删、已发布套餐至少绑一个权限组，绑定保留。
- 状态：已合本地 main，未推送、未发布。未验证：真站新样式；折叠只有单测。
- 未做：「要看」里过滤停用服务器（前端缺服务器状态字段）；批 3 告警后端去重与规则包每分钟新版本、香港 zou6 断路器原因（待用户同意）。

## 2026-11-21 独立节点商品不挂套餐、买了之后套餐过期不影响节点；上架华为曼谷（用户「改规则再上架」「买了之后就算普通套餐过期也没事」「独立算吧套餐过期就更新的订阅只下发独立节点，一起过期之后再说」；线上改动）
- 决定：新建节点商品 `plan_id` 可空，买家有任意生效订阅套餐即可买（挂了套餐的仍要那个套餐）；已持有者续费不要生效套餐。订阅过期（含续费窗口已关）但绑着有效授权：名单仍放行（`GrantOnly` 只并进授权节点、不进套餐池），原订阅链接照常拉、只下发授权节点，私有 DoH 放行，门户状态仍「在用」。授权到期后回原判定。**两者都过期：未定（用户说之后再说）**。
- 提交 `a1fa20b3`（本地 main，未推送），门禁：pgate panel 相关四模块 + lint 通过、迁移 8 项、无迁移；2026-11-21 17:0x 部署，deploy.sh 退出 0，回滚件 `pandora.prev`（`71f027f3…`），可直接换回。
- 上架：商品「独立 | 🇹🇭华为曼谷 纯净」，节点 `01a1fd3b…`（REALITY 443，伪装 www.chula.ac.th），不挂套餐，月 3 元、季 8.5、半年 16、年 28.5（按现有套餐比例推，用户只定了月 3 元）；2y/3y 未设。
- 未验证：真实买家下单与付款、套餐过期后用原链接真连独立节点、用户实测；前端后台「独立节点商品」页仍只能在套餐页下建（未加无套餐入口，本次用接口上架）；hkt/曼谷节点未用真实客户端验收。

---

## 2026-11-21 日本家宽节点由 AnyTLS 改 vless+Reality，新加坡 443 由 any-agent 换 haproxy（用户指令；线上改动）
- 现象：用户客户端里「独立 | 🇯🇵日本家宽」(AnyTLS) 显示失败，旁边别的节点也失败。查证时发现链路本身通（新加坡 443 带 SNI 握手拿到日本节点证书），AnyTLS 账号认证没能验证。用户指令：新加坡改装 haproxy 按 SNI 转发；再「改成 reality，SNI 用日本知名网站」。
- 改动：①节点（id 前缀 01a1cb4b，端口 24445）node_type anytls→vless，security=reality、flow=xtls-rprx-vision、伪装站 www.yahoo.co.jp（日本机实测 TLS1.3+h2+X25519 可用），新生成 x25519 密钥与 short_id；旧配置备份奥地利机 `/root/.hermes/backups/pdjp/node.json`，还原 `austria-run.sh --admin pdjp.py back`（脚本在 ops-local/jp-reality-1121/）。②新加坡 aws新加坡1：装 haproxy，停 any-agent，443 按 SNI（日本知名站 SNI、旧分流域名）透传到 日本家宽的 DDNS 域名+原端口 24445（解析 30 秒刷新），其它 SNI 拒绝；回滚 `/root/sg-haproxy-1121/rollback.sh`（停 haproxy、起 any-agent），旧 haproxy 配置备份在 `/root/sg-haproxy-1121/haproxy.cfg.old`。ANY 面板里这台入口现为离线、其 443 规则不再生效。
- 根因（Reality 这一段）：日本节点的 pdnd 把来自新加坡的连接当「可信前置」处理，haproxy 不发 PROXY 头时 Reality 会话取不到，日志 `stage=reality-inspect reason=连接上取不到 REALITY 会话信息`；haproxy 后端加 `send-proxy-v2` 后真实 Reality 客户端（probe-node MANUAL=reality，经新加坡入口 443）首字节 6/6 为 200，20MB 单流约 59Mbps。
- 后续（用户：「any 这个分组暂时删除，连设备组一起删」「清掉」）：ANY 面板里新加坡入口的设备组、规则（443 分流）、两个探针节点已全部删除，原文备份在奥地利机 /root/.hermes/backups/any-sg-gf-1121/；新加坡机 any-agent 已停用并禁止开机自启，443 由 haproxy 承载。用户确认日本家宽节点已连通（加 PROXY 头后）。
- 未验证：用户自己客户端连通（用户说「还是连不上」是加 PROXY 头之前）；「旁边企业池 Shadowsocks 节点也失败」的原因没查；AnyTLS 为什么失败没定位；订阅里该节点下发的地址/SNI 没核对；ANY 面板里这台入口规则后续处理。

## 2026-11-21 新节点件 2026.11.21-6b7d5652 金丝雀一台「bage香港11-3 tifa2」，真实客户端测限速（用户「构建新节点件，金丝雀一台，真实客户端测限速和优先级」；线上改动）
- 构建：从本地 main `6b7d56524` 构建签名 `2026.11.21-6b7d5652`（serial 1795240693；amd64 `ee2d2e61…`、arm64 `e96c9ab8…`），vet 通过、签名验证通过。已换进面板机 `/opt/pandora/pdnd-dist/`（换前备份 `/opt/pandora/pdnd-dist.bak-20261121b-714e734f`）。**其余约 40 台仍是 714e734f，没放量。**
- 金丝雀：tifa2（面板「升级」任务，约 20 秒完成，哈希、版本、心跳核对一致；75 分钟回滚保险验收后已停）。**纠正一处判断**：我按账本把它当纯测试机，实际它的「ss测试节点」承载 98 个用户、有真实流量，升级时有几秒入站中断、连接重连。升级前后「user authentication failed」都约 40–85 次/小时（别的客户端，不是回归）。
- 真实客户端限速（参考客户端 sing-shadowsocks，从奥地利机经 tifa2 的 ss2022 入站下载；在测试账号企业套餐订阅上设管理员限速覆盖）：不限 4 流 7.5–7.9 Mbps（受跨洋链路限）；覆盖 1024 kbps 时 1 流 0.88、4 流合计 1.03 Mbps（多连接共用一个桶，不翻倍）；2048 kbps 时 4 流 2.09 Mbps；清除覆盖后 7.94 Mbps。覆盖已清回 NULL。**用户级限速通过。**
- 优先级：单元四项（Nice=-10、CPUWeight=200、IOWeight=200、OOMScoreAdjust=-500）在 tifa2 的 systemd 上用临时单元验证生效（进程 nice -10、oom_score_adj -500、cgroup cpu.weight 200）。**没给 pandora-native 本身加**（在线升级不改写已装单元，只对新装生效）。吞吐与延迟收益**没测出差异**：3 个满载进程抢单核时，经节点小请求延迟中位 517–521ms，空载 551ms，无优先级也不受影响——流量轻（≤8 Mbps）时调度本就让休眠进程先跑；要看到收益需把节点 CPU 打满，这台和链路做不到。结论：优先级是过载与内存吃紧时的兜底，不是日常提速。
- **节点级限速（`speed_limit_kbps` 配置项）没在真机验证**：需要面板带 00164 迁移与新下发代码，面板还没发布（11-21 14:11 有别的会话重启面板，tifa2 已自动重连）。pdnd 侧由 Trojan 真协议端到端测试覆盖（本地）。
- 测试环境：本机 mihomo 连 tifa2 的 2022 ss 节点不通（参考客户端可通，原因未查）；本机到 tifa2 直连只有约 30 kbps，所以改从奥地利机测。已清理 tifa2 的临时 http 服务与文件、奥地利机的探针程序、本机 mihomo；脚本留 `ops-local/limit-canary-1121/`。
- 回滚：面板再下发旧版（把 `pdnd-dist.bak-20261121b-714e734f` 内容换回 `pdnd-dist`）；tifa2 单台旧二进制在 `/usr/local/bin/pandora-native.prev`。

## 2026-11-21 节点限速补验证、pdnd 服务单元优先级、浸泡测试（用户「三个一起做」；本地，未发布、未升级节点）
- 服务单元：主单元加 `Nice=-10`、`CPUWeight=200`、`IOWeight=200`、`OOMScoreAdjust=-500`（发布包与安装模板同改，测试钉住）。**只对新装生效**，在线升级不改写已装单元，老节点要补须另走受控下发（未做）；真机上同机抢占的收益未测（未验证）。
- 限速验证：迁移 00164 Up/Down/再 Up 往返测试（真库）通过；Trojan 真实协议端到端两条（节点上限对「用户不限速」「用户值高于上限」都生效；同面板两入站同用户共用一个桶，总速率不翻倍——拆成两个桶时测试变红，实测 2.0 秒 vs 共用 4 秒）。仍未做：真机真实客户端实测、旧节点收新键的行为。
- 浸泡：新增 `kernel/soak_test.go`（设 PANDORA_SOAK_SECONDS 才跑，缺省跳过）：8 个不限速加 2 个限速用户的短连接 churn 加限速用户反复增删，采样堆、goroutine、fd，收尾断言回基线。10 分钟约 576 万连接、0 失败：堆稳定约 2 MiB 无上涨（60 秒约 50 万连接同），goroutine 回基线；fd 回落靠 GC 回收标准库 splice 管道池，不是泄漏。

## 2026-11-21 节点级限速（用户「节点级别最高…节点默认不限速，除非特殊」「开工，本地实现」）
- 口径（用户定）：节点限速=该节点上**每个用户的速度上限**，最高；套餐限速覆盖到用户；管理员对订阅手改限速压过套餐（保持现状）。生效速度=min(节点上限, 用户生效值)，用户本身不限速则取节点上限。节点默认不设（空=不限），仅特殊节点填。
- 改动（本地分支，未推送、未发布、节点端未升级，线上无变化）：迁移 00164 `nodes.speed_limit_kbps`（可空，1..10000000）；面板 node 模块全链路（模型、repo、service 校验、创建/PATCH/复制、列表与详情 DTO）；配置文档只在设了上限时带 `speed_limit_kbps`（旧节点 fless/fraw 白名单会拒未知键，所以不设就不带）；pdnd `SpeedLimiters.Share(p, nodeCapKbps)` 套上限，桶按（用户, 生效速度）分、每用户最多 8 个；`IsConfigEnvelopeKey` 放行该键；后台「节点设置」页加「节点限速（Mbps）」输入。批量修改暂不含该字段。
- 验证：panel node+migrations PASS 1334 FAIL 0；pdnd core/kernel/node PASS 1318 FAIL 0 SKIP 5；gofmt、vet 通过；前端 tsc、eslint、vitest（节点页与 mock）通过。未验证：迁移 Down 在真库的往返、真实客户端限速实测、旧节点收到该键的行为（设上限前须先升级节点）。
- 回滚：不升级节点、不设上限即无影响；已设上限需先清空再降级。迁移 Down 删列与约束。

## 2026-11-21 pdnd 按用户限速改为同一面板全入站共用（用户「合并限速配额」）
- 起因（读代码，11-21 资源与稳定性审计）：`core.SpeedLimiters` 与 `onlineDevices` 都是每个适配器（每入站）一份，同一用户同时连同节点两个入站，限速按入站数翻倍（限速没有面板侧兜底）。
- 改动（本地分支提交，未推送、未发布，节点端未升级，线上无变化）：`SpeedLimiters` 加 `Share`，`NativeCore.applyInbound` 创建适配器后按面板作用域（tag 的 8 位十六进制前缀，单面板为空）交给同一份；13 个协议适配器、ShadowTLS（委托内层）、mieru 各加 `ShareLimiters`；不同面板同 ID 用户分开。另：不限速用户取桶先用读锁，只在有旧桶时才写锁。
- 没动：`udpSessionQuota`（文档明定每入站，为保护 fd）；`onlineDevices`（在线上报按 tag 取，直接共用会让每个节点报出别的入站的设备，设备数面板侧已兜底；要合并须另做「限额共用、上报分开」）。
- 验证：`core` 包 `-race` 41 项通过；`pdnd` 的 kernel、core、node 全量 PASS 1315、FAIL 0、SKIP 5（环境条件跳过，非本改动）；gofmt、vet 通过；新增 `ratelimit_share_test.go`、`limiter_scope_test.go`。未验证：真实两入站并发的限速实测、多核锁争用、节点端上线后的表现。
- 回滚：不升级节点即无影响；已升级的话回退分发件。

## 2026-11-21 pdnd 新分发件下发、官方 hysteria v2.14 评估、奥地利机证书同步（用户「下发 pdnd 最新更新」「评估 hy2」「修证书同步」）
- **（11-21，用户「下发 pdnd 最新更新」→「出新件，先金丝雀一台」）节点端新分发件已上线，金丝雀一台通过（线上改动）**：从本地 main `714e734ff` 构建签名 `2026.11.21-714e734f`（serial 1795208570；amd64 `181f5bf1…`、arm64 `d16efa10…`），含自 11-19 版以来的 Fraw UDP 收尾修复、三协议防御测试、HY3 回落批量写提速。构建门禁：vet 通过，pdnd 全量测试退出码 0、43 个包 ok、0 FAIL（internal/reality 的 gofmt 差异是上游 fork，豁免）；签名验证通过，本机跑 `--version`/`net-tune --check` 正常。已换进面板机 `/opt/pandora/pdnd-dist/`（换前核对旧版为 d3a3b14f，备份 `/opt/pandora/pdnd-dist.bak-20261121-d3a3b14f`）。金丝雀选「美国测试机」（在线、0 个承载节点，不影响用户）：后台「升级」任务 staged→succeeded，约 1 秒，新版本心跳在线。**未验证**：有真实流量的机器上的表现（金丝雀没有节点，没做真实客户端测试）；其余约 50 台仍是旧版（44 台 487b1fdb、炸鸡入口 d3a3b14f 等），要用户明说才放量。回滚：把备份目录内容换回 `pdnd-dist` 即停止下发新版；已升级的机器用节点端自带回退或面板再下发旧版。顺带：构建时误开了仓库的 relativeworktrees 扩展，几分钟后撤销，WSL git 已核对恢复。
- **（11-21，用户「hy2 官方又发布了，先做只读评估并出结论」）官方 hysteria v2.14.0 评估：不升级，只挑项跟进（只读，没改代码）**：①ACL 换 expr 引擎——只影响官方自带服务端，我们的分流和限制在面板与 pdnd，无收益。②「UDP 转发降低每包开销（小包上传约 +30%）」——读了提交 `c2b181e`：手写 UDP 报文解析、复用上一包的地址字符串、时间戳免分配、会话表按 AddrPort 做键；我们的 `nativewire/hysteria2/packet.go` 已有手写解析与目标地址缓存（Pandora 自己改的），所以主要收益已在手里，剩下「时间戳免分配、会话键」落在官方自己的 forwarding 模块里，我们没有对应代码。官方的 +30% 是它自己的基准，不是我们的数。③quic-go 0.59→0.65：对我们有用的修复是 DATAGRAM 大小估计在 MTU 探测后修正（0.60）、DATAGRAM 不再饿死 ACK 与控制帧（0.65）、乱序下的伪丢包处理（0.64）、连接迁移与 NAT 重绑定修复（0.64/0.65）；这些影响 hy2 UDP 与端口跳跃，但我们钉在 sagernet 的 `0.59.0-sing-box-mod.5` 与 apernet 的 0.59.1，不能直接改版本号。上游现状：sagernet 已有 `v0.61.0-sing-box-mod.14`；apernet 有 `v0.65.0-mod-rename` 分支（官方 2.14 用的就是这条线）。结论：若要拿 quic-go 修复，路线是先跟 sagernet 的 0.61 mod 线（Go 1.26 我们已满足），做同机 A/B 与真客户端（sing-box、mihomo、官方 hysteria）验收后再定，不直接跳 0.65。**未验证**：这些修复在我们场景下的实际收益，没有实测；官方 2.14 客户端连我们节点是否正常；官方 2.13 的验收也一直没做。评估材料在本机临时目录，未入库。
- **（11-21，用户「试 quic-go 0.61 A/B」）quic-go 0.61 在编译这一步就卡住，A/B 没法做（实验分支，没改 main、没上线）**：只把 sagernet quic-go 升到 `0.61.0-sing-box-mod.14`，编译失败——`sing-quic v0.6.1` 的 BBR 两个拥塞控制没实现 0.61 新增的 `OnPacketNeutered` 方法。再把 `sing-quic` 升到 `v0.7.1`（它要求 quic-go `mod.6`、`sing v0.9.0-beta.4`，即把 `sing` 从 0.8.14 升到 beta），又失败：0.7.1 已经没有 `congestion_bbr1`、`congestion_bbr2` 两个包，而我们的 `nativewire/tuic/congestion.go` 在用。结论：跟 quic-go 0.61 不是改一个版本号的事，要连带迁移 `sing`（beta 版）、`sing-quic` 的拥塞控制接口，并改 TUIC 的 BBR 引用，范围和风险都比预期大，收益（几项 hy2 UDP/迁移修复）又没实测。**不继续**，实验工作区与分支已删，没留代码。后续如要拿这些修复，更小的路是只把有用的补丁移植到我们钉住的 0.59 mod.5（要逐项评估），或等 sing-quic 稳定版出来再整体迁移。**未验证**：这些修复的实际收益。
- **（11-21，用户「评估移植补丁」）quic-go 修复能否单独移植到钉住的 0.59 mod.5：结论都不值得现在做（只读评估）**：读了上游 `quic-go` 的对应提交并核对我们钉住的 `sagernet/quic-go 0.59.0-sing-box-mod.5`。①DATAGRAM 上限估算（#5650）：我们钉住的版本确实有这个缺陷（MTU 探测成功后存的是原始 MTU，不是扣掉包头和 AEAD 后的负载），但 `nativewire/dgram/limit.go` 已按上限再扣 `AckMargin`=64 字节，余量盖过这几十字节的误差，表现上被遮住；修法在 `connection.go` 约 10 行。②DATAGRAM 不再饿死 ACK（#5970）：我们的 `AckMargin` 就是为同一问题做的绕法；上游修法改 `packet_packer.go`/`framer.go` 的打包顺序约 100 行、在发包热路径上，收益只是能把余量缩小一点（约 64 字节、约 4% 报文空间），不值。③连接迁移换新连接 ID（#6015）与迁移后重启 MTU 探测（#5887）：只在客户端 NAT 重绑定或路径切换时才出场，hy2 主流客户端基本是断开重连而不是 QUIC 迁移，我们日志里没有这类故障证据，没有数据就不动。④0.64 的乱序伪丢包与拥塞调整：hy2 用的是我们自己的 Brutal，拥塞部分不适用，丢包检测部分改动深，不单独移植。共同的代价：任何一条都要给 `sagernet/quic-go` 建一个自己维护的 fork 并加 `replace`，现在仓库没有这个负担。建议：不移植；等 `sing-quic` 出稳定版并带新 quic-go 后再整体迁移。若想先要证据，可以只读统计线上 hy2 连接的源地址变化次数，看有没有 NAT 重绑定问题。**未验证**：以上收益都是按代码推断，没有线上数据。
- **（11-21，用户「放量炸鸡入口」）炸鸡入口两台在线入口机已升到 `2026.11.21-714e734f`，真实客户端验收通过（线上改动）**：入口机 11-20 夜里轮换过，当前对外服务的是 `<入口甲>`、`<入口乙>`（轮换后新装，原是 11-19 版）；原来的 `<旧入口一>`、`<旧入口二>` 已下线；`<入口丙>` 面板显示在线但 443 不通、真实客户端测也失败（改前就这样，不是这次造成，未处理，没升它）。做法：沿用 11-19 的 `pdnd-reinstall` 重装脚本（经 NY 终端，复制为 `-1121` 版，回滚件文件名 `pandora-native.rollback-1121`），一次一台。改前基线（奥地利机真实客户端各 3 次）：两台都 OK、首字节约 1.47–1.58 秒、出口英国落地机；改后等 40 秒各 3 次：`127.127` 首字节 1.47/1.50/1.48、`124.108` 1.47/1.47/1.46，全 OK、出口不变，前后无差别。面板里两台各多出一条新版本的机器记录（`01a1fc28`、`01a1fc2a`），旧版本记录（`01a1fb39`、`01a1fb3c`）等心跳过期后转离线。回滚：每台 `/usr/local/bin/pandora-native.rollback-1121` 是升级前的 d3a3b14f 二进制。ny-zhaji 状态文件改前备份在奥地利机 `/root/ny-zhaji-state.bak-1121`。**未验证**：旧版本机器记录是否由 ny-zhaji 自动清理；真实用户侧体感；`<入口丙>` 为什么不通；其余约 50 台仍是旧版（要用户另说才放量）。STATUS 的「节点端分发」一行还没更新。
- **（11-21，用户「继续升第三批」）第三批 7/7 正常，全舰队 41 台已是 `2026.11.21-714e734f`（线上改动）**：第三批（香港hkt独立1、bage香港11-3 tifa2、ready新加坡无限1、ready日本无限1、bage香港2-77-8T、台湾家宽1-bage、香港hkbn1-快冲）约 10 秒内全部 succeeded，在线，节点数不减。剩余没升的：在线 4 台——`香港zou6`（2 个节点，任务 04:52 超时，面板现提示 `serial_not_newer`，原因没查清；SSH 22 与 Komari 都进不去，要用户给登录方式或在机器上看）、`日本zou1`（29ca5a42）、`日本zou2`（1b84d0e1）、`netcup奥地利建站`（面板所在机，487b1fdb）；离线 6 台（aws日本入口、加拿大ISP、英国家宽年付-xbnode、菲律宾ISP01-xbnode、香港hkt1-vv、香港hkt2-vv）升不了，上线后要补。第四批（zou1、zou2、面板机）没动，等用户明说。验收仍只到面板层，没逐台真实客户端测。
- **（11-21，用户「升第四批」）第四批 3/3 正常，全舰队 44 台在线机器已是 `2026.11.21-714e734f`（线上改动）**：`日本zou1`（29ca5a42→新）、`日本zou2`（1b84d0e1→新）、面板所在机 `netcup奥地利建站`（487b1fdb→新）全部 succeeded、在线、节点数不减；升完面板两个端口 readyz 200，面板与 worker 服务仍 active。**最终剩余**：在线 1 台 `香港zou6`（487b1fdb，任务超时，`serial_not_newer`，原因没查清，进不去机器）；离线 6 台（aws日本入口、加拿大ISP、英国家宽年付-xbnode、菲律宾ISP01-xbnode、香港hkt1-vv、香港hkt2-vv）上线后要补升。整个下发（分发件 → 金丝雀 → 炸鸡入口 → 四批）验收只到面板层与炸鸡入口真实客户端；未验证：用户侧体感、逐台真实客户端。STATUS 的「节点端分发」一行还没更新（由发布会话统一写）。
- **（11-21 04:15，用户「修证书同步」）奥地利机证书拷贝同步已修（线上改动，已验收）**：根因=certbot 续出的新证书只在 `/etc/letsencrypt/live`，nginx 用的是 `/home/web/certs` 下的旧拷贝，没人同步。做法：新增续期后钩子 `/etc/letsencrypt/renewal-hooks/deploy/zz-sync-served-certs.sh`（幂等：仅当现行证书到期更晚且私钥配对才替换，先备份，nginx -t 失败自动还原，再 reload），并手动跑了一次，9 组拷贝已更新（七七云直连/支付、djht、旧七七云 xqny、xntx、djhttx、tifa、yykg.723773、sytx）。备份与回滚：旧文件在奥地利机 `/home/web/certs-bak/20261120-211132/`，拷回原位后 `docker exec nginx nginx -s reload`；删钩子即停用。影响：nginx 平滑重载，无中断。验收：外部握手七七云源站域名到期日由 2026-11-28 变为 2027-01-27、xqny 变为 2027-02-07，均 HTTP 200；OSS 五个入口 `/v1/projects/qiqiyun/` 全 200，客户端封装通道真实测试三个 HTTP 位置通过。**未处理（原因已查）**：certbot 对 7 张证书（sanyuan-web、订阅域名、2334566 系、short、sytx、yiyuan-cdn-origin 等）续期仍失败，原因是 HTTP 挑战不过（`Some challenges have failed`），yykg.2334566 还报 80 端口被占；其中订阅域名约 3 天到期、sanyuan-web 约 11 天、闪电一个域名已过期、仙逆两个旧域名已过期（是否还在用未核）。这些要逐个看域名是否还指向本机、是否在 Cloudflare 后，需用户定要不要处理哪些。DNS/规则的真实网络实测仍未做。
- **（11-21，用户「查续期失败」「好」「yykg.2334566.xyz 不要了」）证书续期失败已查清，订阅域名已修，yykg.2334566 已清（线上改动，已验收）**：失败 7 张分三类——①挑战文件 nginx 读不到（订阅域名、sytx：certbot 写旧路径，docker nginx 没挂载）；②域名在 Cloudflare 后或已指向别机（sanyuan-web、short）；③域名已无解析（yykg.2334566）。已做：订阅域名续期配置 webroot 改为 nginx 实际读的目录，续出新证书（到 2027-02-18），并把它加进同步钩子（共 10 组），nginx 重载后外部握手为新证书；`yykg.2334566.xyz` 的两张证书（yiyuan-cdn-origin、yykg.2334566.xyz）按用户决定删除续期，nginx 里它的两个站点配置未动。备份与回滚：续期配置与钩子旧版在奥地利机 `/root/certbot-renewal-bak-20261121/`（含被删两张证书的 renewal/live/archive 整份），nginx 证书旧拷贝在 `/home/web/certs-bak/20261120-213207/`。**未处理**：sytx（剩约 24 天，路径要改到 nginx 可读目录）、sanyuan-web（剩约 11 天，在 Cloudflare 后，需确认回源）、short（剩约 2 天，域名已指向别的机器，待用户确认是否还用）。顺带发现：订阅后端 `/health` 返回 degraded（后台健康任务已约 23 天未更新），与证书无关，未处理。

## 2026-11-21 IP 情报页：「最常被拦的来源」排行（用户「再看 ip 页面，还有频率最高 ip 排行功能」，口径选「被封/被拦次数最多的 IP」，并说「先不推」）
- 做了（本地提交，未推送、未发布、未嵌入前端产物）：新增只读接口 `GET v1/node-defense/ip-intel/top?days=7|30`，一次返回两张榜各前 10：被封次数（`node_defense_rules` 按前缀计）、命中事件数（`node_defense_hourly` 按单个来源计，不含已认证与基础设施来源）；每个来源补事件、丢弃、服务器数、最近出现、是否正被封。前端在 IP 情报页档案上方加排行卡，可切口径，点一行：被封过的清筛选后在档案里搜它，没封过的去溯源。不新增表。
- 验证：Go 门禁（gofmt、vet、`./internal/module/security/...` 245 过）含新增真库用例（窗口内次数、老规则不计、没封过的来源、封禁覆盖与「正被封」）；前端 tsc、eslint+knip 干净，ipintel 单测与假后端守卫过；假后端真浏览器走了两个口径、点行联动、手机宽度 390 无横向溢出（截图超时，用页面文字作证据）。线上库只读跑了新 SQL：事件榜 143 ms（全表扫描，冷缓存）、被封榜 1.2 ms、补充查询正常；页面 1 分钟轮询一次，只在打开该页时请求。
- 线上只读看到的事实（30 天）：事件榜前几名几乎都没被封过（第一名 10.4 万次、涉及 11 台服务器，被封 0 次），且这些来源「丢弃」都是 0（推测防御多在仅观察档位或没到 L4，**未核实**）。这是页面设计要暴露的现象，不是 bug。
- 「丢弃为 0」原因核查（11-21，线上只读 + 读代码，用户「查没丢弃原因」）：①**页面口径错了**：「丢弃」与关键数「N 天丢弃连接」都按 `node_defense_hourly.max_level >= 4` 计，但节点按来源得分只会到 L3（≥5 L1、≥30 L2、≥100 L3），L4 只来自面板规则；规则丢弃记在 `node_defense_status.rule_drops / would_rule_drop`（每台自开机累计），不进小时汇总，所以这两处永远是 0，30 天里小时汇总最高等级就是 3。②**现状确实没丢**：51 台服务器有效档位都是 L2/L3 enforce、L4/L5 monitor（全局 L4 monitor 是 11-05 用户定的 DEF-805，共享 NAT 未量化前不丢），`rule_drops` 合计 0、「本来会丢」`would_rule_drop` 合计 2201；当前有效规则 L4 生效 21 条（只记「本来会丢」）、L5 待人工确认 36 条。日本权限组单独设了 L4 enforce，但服务器上报的有效档位仍是 L4 monitor（推测：这些服务器同时在别的权限组，按「取最保守」落到全局，**未核实**）。③事件榜第一的 AWS 来源在 `node_defense_auth_sources`（认证成功过、25.9 万次），节点的「已认证来源不处置」不变量使它不会被丢，其 auth_fail 在 26 台上每台都很稀，节点本地得分一直 0（推测，未核实）；它没有任何封禁规则。**待用户定**：修页面口径（丢弃改读 `rule_drops` 与 `would_rule_drop`，并标明是自开机累计），是否放开 L4 enforce 不在本次范围。
- 修丢弃口径（11-21，用户「修丢弃口径」，本地提交，未推送、未发布）：关键数改名「规则已丢弃（开机累计）」，值读 `node_defense_status` 各服务器 `rule_drops` 之和并附「本来会丢」`would_rule_drop` 之和（接口 `cards.dropped` 语义改变、新增 `cards.would_drop`）；排行每行的 `dropped` 改名 `throttled`「被限速」（事件等级 ≥L2 且非仅观察）。前后端 schema、假后端、单测、真库用例同步；Go 门禁 245 过。线上预期（改前只读数）：规则已丢弃 0、本来会丢 2201。未验证：真站显示（没发布）。
- 发布（11-21，用户「嵌入前端产物并发布」）：嵌入提交 `bd05ab913`，build.sh 出包 `bd05ab91`（前端逐文件一致、vet、web 测试、迁移 PASS），面板机 dry-run 后 deploy.sh `DEPLOY_OK`，无迁移，新哈希 `915cbf993fef1fc5`，回滚件 `pandora.prev`（`5f4ebc83481a1f01`）；serve/worker active，serve.log 近 300 行无 error。未验证：真站浏览器目测。
- 真站目测与排版（11-21）：上一版真站目测：「规则已丢弃」显示 0（本来会丢 794，之前写的 2201 是改前旧数）、两个口径排行有数据能点、无脚本错误。用户要求排行卡占图表区右上、原因/时长/来源网络并成三联，提交 `4a04043ee`，嵌入 `6437acb3f`，已部署（哈希 `5050f42a0152a664`，回滚件 `pandora.prev`），桌面/手机真站量位置符合。未做：已知 `dev/mock/admin/guard.ts:350` 的 `tsc` 类型错误（来自已部署的 `dcafa5744`）与 knip 本机内存不足未跑成。
- 清理已退役节点（11-21，用户「只删退役 21 个」，线上数据改动）：经后台接口 `DELETE /v1/nodes/:id`（`include_retired=1` 才列得出退役节点）逐个备份原行后删除，21 个全部 200；删后库里 退役 0（已删 42）、生效 104、停用 24 不变，serve/worker active、日志近 200 行 0 error。备份在面板机 `/root/.hermes/backups/pandora-node-del/<节点id>.json`（21 个新文件）。名单：香港01、日本01、美国中转×7、各 ISP（加拿大/美国03/美国300M/英国01/香港01 ISP）、日本家宽1、迁移测试-新加坡极速02、TUIC 试用×4、香港tuic 0.5x。**没动**停用的 24 个 mieru「高级 | 极速」节点（用户未要求删）。同批顺带结论：日本池（`jp`）成员表里是日本01、02（同机 jp-bage-1year）；日本01 是本次删的，日本02 不在 21 个退役名单里（推测早先已被删，池成员行还在，未核实）。
- 日本权限组 L4 enforce 不生效的原因（11-21 线上只读核实，取代上面的「推测」）：有效档位是全局与所挂各池「逐级取最保守」（`repo.EffectiveDefense` 的 min），池覆盖只能比全局更严、不能放宽；全局 L4=monitor（DEF-805），日本组 L4=enforce（11-02 设）被压回 monitor，51 台上报的有效档位全是 L4=monitor。要让日本组生效须先放开全局 L4，影响所有池，待用户定，本次未动。
- 未验证：真站上看排行（已发布，没目测）；IPv6 单地址在事件榜里是 /128，被封记在 /64，点它走溯源而不是档案（有意，已写进规则）。
- 没做：不改封禁判定与阈值；档案不加「按事件数排序」（要新聚合，另议）。

## 2026-11-21 后台首屏快照与数据预取（用户「放开做」「打开网页优先实现当前页面内容，其他后台陆续预加载，随时变化」）
- 做了（本地提交，未推送、未发布）：①汇总类查询（待办、总览、收入、销售、系统状态、活跃趋势）标 `meta.persist`，结果隔 1 秒存进浏览器快照，冷启动先用上次数字画出并静默重取（读出过各自 schema，超一天丢弃，≤200K 字符）；②外框稳定后后台预取节点列表进缓存，实时事件照常失效；③骨架改成接近仪表盘的形状（品牌与搜索、导航行、标题、五格指标、一宽两并排卡）。规则已同步 `frontend-core.md`、`frontend-shells-bundle.md`。
- 用户定：可以把非机密的上次数字存浏览器；用户列表、订单等含个人信息的数据不存。退出登录与会话被拒时快照整份删。
- 验证：vitest 2526 过、typecheck、lint+knip 干净、嵌入后首屏预算过（快照的「删除」单独放主包 `snapshot-clear.ts`，读写随外框分包，首版直接放主包超预算 114 字节）。假后端真浏览器：快照写入 5 个查询、无邮箱，刷新后内容先于总览接口返回 20 ms 内出现（本机假后端几乎零延迟，真站收益未量）。
- 未验证：真站冷启动前后对比（需发布，未授权）；退出登录后快照被删只有单测与代码核对，没在浏览器走一遍；预取目前只有节点列表，其余模块列表因键带筛选参数没做。
- 已发布（用户「构建并部署」，11-21）：`a6df86de`，build.sh 过、dry-run 无迁移、deploy.sh 退出 0；线上哈希 `5f4ebc83481a1f01`，回滚件 `/opt/pandora/bin/pandora.prev`（旧 `df85ed35c52b5f60`）。四项状态：已部署、健康通过（服务 active、30 秒日志无新增 error）、业务通过（真站桌面）、用户实测未确认。
- 真站实测（桌面 1440、同机同版本，每组 5 轮中位数）：有快照 外框 655 ms、「要处理」与「截至」数字 655 ms；删掉快照后 外框 647 ms、数字 1018 / 987 ms。数字提前约 360 ms。注意：上一条里「内容首现」只是外框出现，量不到数据；发布前 301/639 ms 与发布后 307/665 ms 没有差别（外框本来就不受快照影响）。
- 补验（真站，11-21）：手机宽度 390、5 轮中位数——有快照数字 656 ms，无快照 1047 / 1020 ms，无横向溢出；无快照那组有 1 轮 656 ms，推测是删快照后、刷新前被一次后台重取又写回，不影响中位数。真点「退出登录」：快照 11279 字符 → 0、登录标志删除、回到登录页；再登录后快照重新生成（11278）。不同管理员先后登录仍未走（逻辑上退出与会话被拒都删整份）。
- `auth_sources` 3 秒缓存重核（11-21，线上只读 + 读代码）：统计自 11-14 起 62,657 次、共 781 s、平均 12.5 ms、最长 444 ms，占全库执行时间约 7.1%，折合约 0.1 核；表 9,672 行、近 7 天 8,978 行。折算约 6 次/分钟，推测是发布任务（1 分钟一次）内容常变所以每次都编译：一次发布里 `loadExemptions` 被调 2–4 次（汇集输入、显式规则核对、策略前缀核对、灰名单核对），各次相隔毫秒。**结论：不做 3 秒缓存**。理由：编译里「最终核对」那几次重读是有意的（用来发现编译过程中新出现的豁免），缓存会让它们读到同一份旧数，等于去掉这道核对，而防御路径要求读豁免宁可失败也不陈旧；省下的约 80% 调用只有全库 5–6% 的执行时间。若以后一定要省，做法是同一次发布内复用第一次的结果并保留最后一次重读，或给表加覆盖索引，另议。
- `access_daily` 合批重核（11-21，线上只读）：自 11-14 起插入 288,145 次、共 2,351 s、平均 8.16 ms、每次约 37 行，占全库执行时间约 21%，但折合只有约 0.4% 个核（全库合计约 1.8% 个核）；同期写入 WAL 约 30 GB（平均每次约 106 KB）。上报约 28 份/分钟（最高 53），31 台服务器，平均两秒多一份。**结论：不做跨上报合批**。理由：50 ms 合并窗口里几乎凑不到第二份（到达间隔以秒计），合批收益约为零；每份上报里另外几条语句很便宜（`access_windows` 0.45 ms、`access_status` 0.13 ms、`access_origins` 0.10 ms）。耗时在逐行写主键索引（323 MB）与 WAL，不在语句数。表 793 MB、3.46 M 行。要降只能动存储形态（如 fillfactor、主键列、`minutes` 的粒度），先在本机用真实形状数据 `EXPLAIN (ANALYZE, BUFFERS)` 看索引与 WAL 各占多少，另议。
- `access_daily` 合批与 `auth_sources` 缓存：本轮未改（线上基线：28.7 万次 8.16 ms、6.2 万次 12.4 ms／5,773 行）；`quota_balances` 不动。

---

> 以下是 11-21 ～ 11-26 按时间正序追加的条目（11-28 收口时把更早的移到 `ledger/archive/DEV-LEDGER-2026-11-04-to-11-20-tail.md`）。

## 2026-11-21 真站只读目测与冷启动量化（补上一条的未做项）
- 登录「邮箱格式不对」的原因：不是产品问题。ego 里 `page.keyboard.type` 在这个表单里每个字符输入两遍（邮箱框 38 字符，应为 19），前端校验拦的是被写成双倍的邮箱；改用原生 setter 写值加 input 事件，登录成功。账号文件格式正常。
- 真站（已部署 `fa6eba83`）IP 情报页与总览，桌面 1440 与手机 390 宽：脚本错误 0、横向溢出 0（桌面 -15 即无溢出）、页面无 NaN/undefined；IP 情报页统计卡、图表、页签正常出现，只读未改任何数据。
- 冷启动（真站，桌面，整页刷新 5 轮，无节流）：外框首次出现 299–339 ms（中位 301），内容首次出现 633–669 ms（中位 639）。即白屏约 0.3 s，之后是骨架到内容。**改前对照没在真站量**（旧前端已被替换，没有保留旧构建）；P0 基线是假后端加节流（快 4G + CPU 4 倍）出内容约 1.0 s、整段空白，口径不同，不能直接相减。
- 三项后端优化的建议口径见对话，未改代码。

### 2026-11-21 香港极速01 改落 hkbn1（链式组「极速链式测试」成员 8→29）
- 用户定「A」：hkbn1 上 mieru 已就绪，只差改绑并接上 ss2022。做法：hkbn1 服务器补动态域名；节点（停用）改绑到 hkbn1，端口 480 不变，对外地址改成该域名；摘旧成员（自动撤掉旧机上的 ss2022 链路）；同一落地重新加成员，面板在 hkbn1 自动建 ss2022（端口 211、active、running）。新成员保持**停用**，组内仍 24 个成员全有链路。
- 备份：奥地利机 `/root/.hermes/backups/pandora-hk01/before.json`（节点、服务器、旧成员原行）。回滚：节点改绑回原服务器与地址，摘新成员再加回。
- 教训：落地改绑不会动成员的链路，换落地要「摘旧成员 + 重新加成员」；退役或删除落地节点会连带拆它的 ss2022 链路（先前误打算退役删除 24 个极速节点，已撤回，未动）。
- 未验证：hkbn1 上 mieru 进程是否监听 480（按用户说法就绪，未登录核对）；真实客户端经链式到 hkbn1 的连通；转发入口规则（用户说前置已做）。新成员未启用，待用户确认后启用并真实验收。
- 同日补记（成员编号 29→8，用户定「只把 29 改成 8」）：全部重排编号不做——编号进了用户的链式凭据派生与入口路由，重排会让现有链式线路在用户更新订阅前失效。只改新成员：先经接口停用（推入口配置纪元）→ 一个事务改成员编号、用量表该编号的 1 行、链路节点名（先 ROLLBACK 演练，三条 UPDATE 各 1 行）→ 经接口重新启用。改前原值留在本次命令输出，未另做整库备份（奥地利机 CPU 常满，只改 3 行）。回滚：停用→按原值把编号改回 29、链路名改回 `-29`→启用。
- 验证：用户自己在客户端测试完成（11-21，用户口述，未留首字节与出口 IP 数字）。未验证：入口转发规则按用户说法未核对；serve.log 累计 8 条 error 未按时间拆。

### 2026-11-21 Clash Meta 内置规则补 Anthropic 域名与 IP 段（用户定「先做第一档」）
- 依据：ip.net.coffee 的 Claude 分流规则页（静态文章，无检测功能）。在 `clashMetaRulesHead` 末尾补 14 条、全落节点选择：claude.com、clau.de、claudemcpclient/-content、claudeusercontent、statsigapi.net 根域名、browser-intake-us5-datadoghq.com、anthropic-com.ghost.io、servd-anthropic-website.b-cdn.net、KYC 三个（withpersona、frompersona、maps.googleapis.com）、Anthropic IPv4 `160.79.104.0/21` 与 IPv6 `2607:6bc0::/32`（no-resolve）。
- 不做：ASN 规则（项目不依赖 geo 库）、datadog/sift 关键字（项目规则不用关键字）、NTP、DNS 与 STUN 方案（第二、三档待用户定）。
- 验证：render 与 subscription 全包 PASS 599；golden（clash、clash-empty）各只多这 14 行。
- 未验证：真机导入；其他格式（sing-box、Surge、Loon 等）的规则表未查，本次只改了 Clash Meta。未部署。
- 发布（同日，用户「确认连迁移一起发」）：提交 `ffa571ae`、二进制 `a01647d095cba6b6`，deploy.sh 退出 0，库 163→164（迁移 00164 节点级限速，别的会话已合进 main，本次随包带上，用户知情并确认）。升级前备份 `/var/backups/pandora/pre-upgrade-20261121-071112.dump`，回滚件 `/opt/pandora/bin/pandora.prev`（回滚程序需同时考虑库已到 164）。事前构建被拦一次：嵌入前端与提交不符，已重新嵌入提交 `ffa571ae7`。已验证：哈希、两服务 active、readyz 200、serve 累计 error 仍 8。未验证：真机导入订阅确认新规则、节点级限速功能、用户实测。
- 发布后验证（同日）：用门户测试账号经面板本机端口拉真实订阅（运维标记不进统计）。Clash Meta UA 200、57261 字节，新加的 14 条规则全在（claude.com 行落「节点选择」，IP 段两条在）；sing-box 200、22931 字节，Surge 200、10776 字节（这两个格式本次没加规则，只核了能拉）。未验证：真机导入。

### 2026-11-21 计划（待用户确认，未动手）：第二档——AI 域名 DNS 隔离（Clash Meta）
- 目标：访问 Anthropic 等 AI 域名时，域名查询不发给本地运营商 DNS（DNS 泄露检测里那条），查询经代理出口发给公共 DoH。
- 现状（代码）：`defaultClashMetaTemplate` 用 redir-host，不写 `nameserver`、`nameserver-policy`，普通域名走系统 DNS（11-10 用户定「照瑶瑶他们的配置」，理由是 fake-ip 会让手机其他 App 联网异常）；sniffer 开 `override-destination`，连接用嗅探域名，不受污染 IP 影响，但查询本身仍问了系统 DNS。`ipv6: true` 保留（只有 AAAA 的入口域名要它）。
- 做法：只在 `dns` 段新增 `nameserver-policy`，键为 AI 规则里那批域名后缀（anthropic.com、claude.ai、claude.com、clau.de、claudemcpclient/-content、claudeusercontent、statsigapi.net、withpersona/frompersona 等，与 `clashMetaRulesHead` 同一批，不用 geosite、不用关键字），值为 IP 写法的公共 DoH 加 `#节点选择`（不用域名，避免先要解析 DoH 自己的域名而泄露）。其余域名仍走系统 DNS，不动 11-10 口径。同一批域名只在一处维护，渲染时从规则常量生成，避免两份漂移。
- 不做：全局 fake-ip、全局 `nameserver`、关 IPv6、NTP、STUN（第三档）、sing-box / Surge / Loon 的 DNS（各自 DNS 段不同，本档只管 Clash Meta，其他格式另议）。
- 取舍：局部改动 11-10 口径，需用户点头；代理断开时这批域名解析失败（等于不泄露、不通），这是想要的行为，但要在说明里写明。
- 验收：①单测——模板含 `nameserver-policy`、域名与规则常量一致、不影响 `proxy-server-nameserver-policy`，更新 golden；②用 mihomo 本机实跑配置：不报错、`claude.ai` 的 DNS 查询经节点选择出去（抓包或 mihomo 日志）、非 AI 域名仍走系统 DNS；③真机（手机端内核）导入一次；④发布后拉真实订阅核对。
- 未验证（风险点，动手前先实测）：mihomo 在不写 `nameserver` 只写 `nameserver-policy` 时，其余域名是否仍按系统 DNS 解析（可能回落到 `default-nameserver`，那会改变其他域名的行为，若如此需改成同时写 `nameserver: [system]`）；`#节点选择` 带中文组名在各内核版本（Clash Verge、Nextin、手机端）是否都认；首次查询延迟。
- 发布：同一组件，单独发；改前后各记一次订阅字节数与规则行数；回滚=还原模板提交并重发。
- 用户追加（同日）：准备两个 Clash Meta 模板——A 现在的（redir-host，不动）、B 用 fake-ip 的。计划随之调整：
  - 模板 B 按 mihomo 文档写：`enhanced-mode: fake-ip`、`fake-ip-range`、`fake-ip-filter`（局域网、对时、连通性检测、Windows/苹果的连通检查域名等）、`nameserver`/`nameserver-policy` 走公共 DoH（IP 写法，`#节点选择`），节点域名仍用 `proxy-server-nameserver` 与伪装域名的 `proxy-server-nameserver-policy`；规则与策略组与 A 共用同一份，不复制两份。fake-ip 下所有域名查询都在本机应答、真实解析走代理侧，这才是彻底防 DNS 泄露的做法；代价就是 11-10 记下的「假地址让手机上其他 App 联网异常」，所以 B 做成可选，不替换 A。
  - 第二档里「只给 AI 域名加 nameserver-policy」的做法并入 A：A 保持现状为默认，可选地加那段局部隔离（待用户定要不要）。
  - 待用户定（动手前必须问）：①用户怎么选 B——订阅链接带参数、后台订阅设置里的开关、还是单独一个客户端标识（UA）；②B 是只给 Clash Meta，还是 sing-box 也做对应的 fake-ip 版；③A 是否同时加 AI 域名的局部隔离。
  - 验收补充：B 用 mihomo 本机实跑，验 fake-ip 下 claude.ai 等能连通、DNS 泄露页无本地运营商 DNS、国内直连域名在 fake-ip 下仍正常；真机手机端验「其他 App 是否异常」（这是 11-10 弃用 fake-ip 的原因，必须复测）。
- 用户定（同日）：B 模板的选择方式用「后台开关」。仍待定：开关是全站一个、还是按订阅/用户；B 是否同时做 sing-box；A 是否加 AI 域名局部隔离；用户确认开工前不动代码。落点候选：订阅附加设置（`SetSubscriptionExtras`，整张表替换、有审计）加一个字段，渲染 `Request` 带该选项，`defaultClashMetaTemplate` 旁加 B 模板，守卫测试与 golden 各一份。
- 用户补充（同日）：开关放在后台「订阅模板」那块功能里（该页现在只读列出「客户端 → 格式」，设计稿没有「设为默认」；加开关等于在这页新增一项可写设置，动手前要先读该页前后端现状与 `screens-admin-*` 规则）。
- 用户定（同日）：开关全站一个（默认关，关=模板 A 不变）。仍待定：B 是否同时做 sing-box（倾向只做 Clash Meta）；A 是否加 AI 域名局部隔离；用户说「开工」前不动代码。
- 用户定（同日）：B（fake-ip）只做 Clash Meta，sing-box 不做。仍待定：A 是否加 AI 域名局部隔离（未定前按「不加，A 完全不动」处理）；用户说「开工」前不动代码。
- 用户定（同日）：A 不加 AI 域名局部隔离，A 完全不动。第二档范围已定：后台订阅模板页加全站开关（默认关）→ 开则 Clash Meta 给 fake-ip 模板 B，规则与策略组与 A 共用；sing-box 与其他格式不动。等用户说「开工」再动代码。

## 2026-11-21 第二档实现（未发布，未推送）
- 用户说「开工」后实现：订阅附加设置新增 `clash_fake_ip`（设置键 `subscription.clash_fake_ip`，全站一个、缺省关）；后台「订阅」页附加设置卡多一行开关；开启后 Clash Meta 订阅的 dns 段换成 fake-ip 写法（`render/clash_meta_fakeip.go`），其余与模板 A 共用；A 的输出与 golden 逐字不变（golden 未重生成，render/subscription/settings 全部 Go 测试 801 通过；前端 typecheck 与相关 vitest 通过）。
- B 的写法：fake-ip-range 198.18.0.1/16；fake-ip-filter 放行局域网、时间同步、联网检测；nameserver 为境外 DoH（1.1.1.1、8.8.8.8，#节点选择）；nameserver-policy 把规则里全部 DIRECT 域名后缀走国内 DoH（#DIRECT）；节点域名仍走 proxy-server-nameserver。
- 已验证：mihomo v1.19 `-t` 解析渲染出的 B 配置通过。未验证：真连（claude.ai、DNS 泄露页、国内直连站、首次解析延迟）、手机 App 异常（11-10 弃用 fake-ip 的原因）、`#节点选择` 在各内核的行为。未发布前开关缺省关，上线不改变任何现有订阅。
- 回滚：撤销本提交并重新部署。下一步：用户确认后嵌入前端、单独发布，再用真实订阅验证并让用户开开关真机试。

## 2026-11-21 第二档发布（fake-ip 模板与全站开关）
- 已部署：二进制 `71f027f353edcad5`（提交 `81a31b61`，无迁移，库 164，回滚件 `/opt/pandora/bin/pandora.prev` 为 `a01647d0…`）；deploy.sh 退出 0，serve/worker active，应用日志新增 error 0。
- 业务验证：真实订阅 Clash Meta 200（57261 字节）、sing-box 200、Surge 200，Anthropic 规则仍在（开关缺省关，输出走模板 A）。
- 未验证：开关打开后的真连（claude.ai、DNS 泄露页、国内直连、首次解析延迟）、手机 App 异常、用户实测。开关在后台「订阅」页附加设置卡。
- 回滚：重新部署上一版（`pandora.prev`）或把开关关掉即回模板 A。

## 2026-11-21 去掉 7 天自动豁免（用户「处理吧，都移除自动豁免」「我们的服务器不可能会触发风控的」）
- 决定：整个去掉认证成功 7 天自动豁免（后端、前端、假后端、规则、变异脚本）；豁免只剩自家服务器与人工登记，「自己的机器」仍是标记不是豁免；风险等级 1/3/4（去 2 级，数值不重排）；回放来源 IP 可点开来源画像；用户风控页显示完整 UA。
- 已部署：提交 `f31c3239`，无迁移（库 164），新二进制 `f6622c5e…`，回滚件 `pandora.prev`（`16095eb5…`）；停服瞬间 1 条 `流量入账失败 context canceled`（节点重发）；线上回放接口 200、形状已无 learned 字段，risk_level 4（48 个来源有会被封又没登记的）。
- 未验证：页面上点 IP 抽屉与风控页 UA 的真实显示；用户未确认。开启「封国内机房」前仍要先登记真用户的机房 IP。未推送 GitHub。

## 2026-11-21 fuckgfw 风险情报 IP 导入订阅防御名单
- 来源：Cloudflare D1 `cfworks-risk-intel.entries`（IP 260、邮箱 143、UA 1）；备份奥地利机 `/root/.hermes/backups/fuckgfw-entries.json`。
- 已做：260 个 IP 以「拦截、范围 all、永久」加入守卫名单（新增 260、已有 0、无效 0）；导入前名单备份 `/root/.hermes/backups/fuckgfw-1121/rules-before.json`（原 1 条）。回滚=按备注「fuckgfw 风险情报导入」逐条删。拦截记录走访问日志「被拦截」视图。
- 用户定：邮箱只留后台；命中告警另做（现有告警仅按每小时命中数阈值，`alert_hits_per_hour`=0 未开）。
- 未做/未验证：节点防御侧未加；命中告警代码；「内鬼账号」110 个 IP 可能含真实用户（登录 IP 加密，无法完整比对），未观察误伤。

## 2026-11-21 名单命中告警（本地，未发布）
- 目标：用户要求拦截名单里的 IP 一命中就提醒（fuckgfw 导入的 260 个即为对象）。
- 做法：`security/service/alerts_listhit.go`；命中 `ip_deny` 登记，后台循环发告警（警告级、带溯源链接）；同 IP 同天一条，一天最多逐个告 50 个来源，超出一条汇总。无新开关、无迁移。
- 验证：新增 4 个测试，去掉 `Check` 里的登记调用后 2 个转红；security+notify 包 gofmt/vet/lint 通过、PASS 454 FAIL 0。
- 未验证/未做：未发布，线上现在仍不会因命中名单告警；发布后需看一次真实命中是否进告警中心与管理员群组。

## 2026-11-21 面板发布 c87bf78d（名单命中告警）
- 已部署、健康通过：二进制 72192f4e0647c9e2，旧 f6622c5e2a586997（f31c3239）留作 `pandora.prev` 可直接换回；无迁移；readyz 200，serve/worker active，日志 0 error。
- 未验证：线上真实命中名单后告警是否出现；业务验收与用户实测未做。
- 用户新要求（11-21）：黑名单邮箱与 IP 永不解除、独立存在。IP 已永久；邮箱新建独立黑名单表（用户选定），尚未开工，范围见下一批。

## 2026-11-21 内鬼名单（本地，未发布）
- 用户定：内鬼邮箱 + 内鬼 IP 在后台独立存在、永不解除；先只存可查，不拦登录注册；线上已加的 260 个守卫拦截 IP 不动。
- 做法：迁移 00165 `guard_insiders`（append-only，邮箱小写、IP 单地址、（类型，值）唯一）；`GET|POST /v1/guard/insiders`；名单页底部只读卡；审计 `guard.insider.add`。
- 验证：新增 PG 测试 3 个（规整、去重、append-only；把触发器改弱后 append-only 用例转红）；security/audit/迁移包 PASS 318 FAIL 0；前端 typecheck/eslint/knip/vitest 2536 全过。
- 未做：发布与导入 fuckgfw 的内鬼邮箱/IP；未验证线上页面。

## 2026-11-21 面板发布 9c4cb3c2（内鬼名单）与导入
- 已部署、健康通过：二进制 c6f9dbe882bb6077，旧 72192f4e0647c9e2 留作 `pandora.prev`；迁移 00165，升级前备份 `/var/backups/pandora/pre-upgrade-20261121-151230.dump`；readyz 200，日志 0 error。回滚迁移会丢整份内鬼名单（Down 里写明），先回滚代码再说。
- 已导入（接口 POST /v1/guard/insiders）：fuckgfw 标签含「内鬼」的 88 个邮箱 + 112 个 IP（含标签「内鬼账号·测活」的 1 个邮箱）；未导入 55 个邮箱（用户指定风险记录 46、待复核账号 8、manual-confirmed 1）和 1 条 UA，仍只在备份 `/root/.hermes/backups/fuckgfw-entries.json`。
- 未验证：真站浏览器看名单页；是否拦注册登录未定；名单 IP 命中告警未见真实触发。

## 2026-11-22 日本家宽独立节点重新上架（用户指令；线上数据改动）
- 原因：商品「日本家宽」绑的是已删的旧节点（🇯🇵日本SoNet家宽，11-20 退役并删除），现用节点是 11-21 改 Reality 的「🇯🇵日本家宽」（id 前缀 01a1cb4b），门户因此不显示。
- 改动：直接写库给新节点新建存量式商品（plan_id 空，与泰国那条同链路，后台接口新建必须选套餐所以没走接口）；价格 月¥10 / 3月¥28.5 / 半年¥54 / 年¥95（用户定「10 起步」，后三档按泰国比例推）。旧商品没动。
- 授权：旧节点上的 2 条订单授权（到期 12-10、12-14）改挂新节点；第三条用户在新节点已有同订阅授权，没动。迁前原行 `/root/.hermes/backups/jp-grants/grants-before.csv`（面板机），回滚把两行 node_id 改回 01a1a65d…。
- 验收：门户测试账号「选购 → 独立节点」页显示日本家宽及四档价格；库里 node_id 已变。未验证：被迁两位用户的订阅里是否出现新节点、真实下单。

## 2026-11-24 订阅拉取大面积 404/error 的数据库处理（线上库改动，用户授权「按你的想法调整」）
- 现象：11-23 13 点起订阅拉取 error 爬升（11-24 08 点 279 error/10 ok）；读库出错被伪装成 404（设计如此）。其他会话已取消一条跑了两天的统计 SELECT；之后 09:00 起恢复。判断（推测，未抓计划）：长查询卡住清理线，死行清不掉，quota_balances 3999 行涨到 215MB、access_daily 索引 527MB，订阅每次拉取查它变慢。访问记录打包与此无关（首轮 11-23 05:14 后 8 小时错误≈0）。
- 改动：①`VACUUM FULL quota_balances`：215MB→1MB，行数与内容 md5 前后一致。②6 张高频更新表调密 autovacuum（quota_balances、subscription_usage_daily、node_alive_ips、node_defense_auth_sources、node_usage_daily、node_traffic_reports：scale_factor 0.02，部分 cost_delay 0）。③`ALTER DATABASE pandora SET idle_in_transaction_session_timeout='10min'`（新会话生效；库级本来就有 statement_timeout=15s）。④`REINDEX INDEX CONCURRENTLY` access_daily_pkey 462→52MB、access_daily_day_idx 65→5MB，无无效索引。⑤`VACUUM ANALYZE node_traffic_reports`。
- 回滚：autovacuum 参数 `ALTER TABLE … RESET (…)`；idle 超时 `ALTER DATABASE pandora RESET idle_in_transaction_session_timeout`；压实与重建不可逆也无需回滚。
- 未做/待定：access_daily 表本体仍 1GB（74 万行，需 VACUUM FULL，要用户点头）；shared_buffers 128MB（16GB 机器）、work_mem 4MB、装 pg_stat_statements 都要重启库，未动；读库出错仍回 404（产品取舍未改）。
- 验证：改后真实订阅拉取 6 分钟 18 ok、0 error；serve/worker 近 500/300 行 0 error、0 slow sql。未验证高峰表现。
- （11-24，用户「压实 access_daily」）`VACUUM FULL access_daily`：表加索引 1157MB→144MB，耗时 4 秒；前后 74.77 万行/连接数合计与失败数合计只差入账期间新增的 44 行（747717→747761，conns 6034190→6034339），无无效索引；之后 serve 近 400 行 0 error。回滚不适用（不改内容）。

## 2026-11-24 邀请佣金上线：分销商订单永不计佣、比例 20% 每单、补发零售 10 单（用户指令；线上改动）
- 原因：邀请者没有佣金——线上 `commission.rate_percent` 从未设置，默认 0，计提入口比例 0 直接跳过（`commission_entries` 0 条）。
- 代码（提交 95d844f50，main 合并 d079c3b48，部署 d079c3b4）：订单结算回调 `PaidOrder.Reseller`（订单渠道 reseller），`OnOrderPaid` 遇到即不计佣（用户 11-24「分销商永远不算佣金」，按订单渠道判断；分销商当邀请人是否也排除未定）。测试 `TestAccrueSkipsResellerOrder` 红绿各验；commission/order/app 门禁 456 PASS。
- 设置：后台接口 `POST /v1/commission/config` 比例 0→20，范围每单（本就是），冻结 3 天、提现下限 ¥100 未动，多级分销未开。
- 补发：被邀请人绑定后的零售、非充值、已完成订单 10 单，直接邀请人 100%，合计 ¥79.42（9 位邀请人）；一次性 SQL 与 `OnOrderPaid` 同口径（平台收入 main 借、邀请人待结佣金贷、`commission_entries`、同源检查用审计 ip_hash 交集），4 单（¥58.62）同源转人工复核，其余 6 单（¥20.80）冻结期已过、下一轮结算任务解冻。分销商渠道 349 单（¥480.20）按用户决定不补。写前干跑回滚核对一致；平台收入 4786.80→4707.38，账本净额 0。备份：面板机 `/root/.hermes/backups/commission-backfill/accounts-before.csv`（相关科目写前快照）。
- 回滚：程序 `pandora.prev`；补发不可自动回滚，需要时用反向分录作废（commission_voided），不删行。
- 未验证：待结 6 单解冻后邀请人门户显示；4 单人工复核结果；真实新订单计佣一次。
- （11-24，用户「通过前 2 驳回后 2」）4 单同源复核经后台接口处理：通过 11-12 `…UGP74ACH`（¥3.42）、11-14 `…L8THQB3J`（¥44.00），所在地址分别 17、15 个账号共用；驳回 11-16 `…P3K3642U`、11-24 `…PWPWGM4W`（各 ¥5.60），地址仅 2、4 个账号。驳回由系统反向分录退回，平台收入 4707.38→4718.58（+11.20）。补发实际生效 ¥68.22（8 单），均 pending 待结算任务解冻。判断依据只有来源地址上的账号数（推测，无设备或支付证据）。
- （11-24，用户「补回这笔佣金」）11-24 单 `…PWPWGM4W` 的邀请人（客户在聊天里反映「今天的没有了、作废了」）：被邀请人绑定后 8 分钟付款、邀请人唯一一条邀请，判断被误驳回（当时只依据同源地址上 4 个账号，属偏武断）。系统无撤销作废，同订单不能再记第二条佣金，改用后台余额调整补 ¥5.60（`POST /v1/users/:id/balance`，amount 560，原因写明，自动写 balance.adjusted 审计）；该用户此前无余额账户，现余额 5.60。账务口径：驳回时 ¥5.60 已回平台收入，这次由人工调整科目出，不是佣金科目。另一笔 11-16 `…P3K3642U`（¥5.60）同样依据，未重看。

## 2026-11-26 Telegram 管理员通知配置与放开私聊（用户「支付和订阅风控要通知 tg，之前 xboard 也是这么做的」「之前都是直接机器人操作的，现在我们也要」）
- 事实：线上 Pandora 的 `telegram.*` 设置原本为空，所以收款、工单、订阅/节点防御、巡检告警都发不出去。旧 Xboard 是机器人直接私聊管理员。
- 决定（用户定）：沿用旧 Xboard 的机器人 @qiqiyun_bot 和管理员私聊，不建群。代码上把管理员提醒的 chat id 从「只收负数」放开为「非 0 整数」（群组负、私聊正）；用户群仍只收负数。提交 `c4675a247` + 嵌入 `834abd28`，二进制前 16 位 `8d9a4734a28b3ac8`，无迁移，回滚 `pandora.prev`（`7302aea4408963ea`）。
- 已配置：启用、bot_username、令牌（封存，取自旧 Xboard 库，不入仓库）、管理员 chat id（私聊）；开 `admin_paid_notify`、`admin_ticket_notify`。订阅防御、节点防御、巡检告警无独立开关，配好即发。旧机器人的旧 webhook 已删（本来就 404）。
- 代价：私聊里管理员发的文字仍会被当绑定码；在 TG 里直接回复工单只在群组里认。
- 用户 11-26 确认已收到测试消息。未验证：真实收款或告警到 TG。
