---
paths:
  - "panel/internal/module/security/service/defense.go"
  - "panel/internal/module/security/service/defense_test*"
  - "panel/internal/module/security/service/defense_env*"
  - "panel/internal/module/security/service/defense_ports*"
  - "panel/internal/module/security/service/defense_settings*"
  - "panel/internal/module/security/service/defense_overview*"
  - "panel/internal/module/security/service/defense_names*"
  - "panel/internal/module/security/service/defense_alerts*"
  - "panel/internal/module/security/service/defense_attention*"
  - "panel/internal/module/security/service/defense_user_view*"
  - "panel/internal/module/security/service/defense_retention*"
  - "panel/internal/module/security/repo/defense.go"
  - "panel/internal/module/security/repo/defense_settings*"
  - "panel/internal/module/security/handler/defense.go"
  - "panel/internal/module/security/handler/defense_service*"
  - "panel/internal/module/security/handler/defense_test*"
---

# 安全模块 · 节点防御：边界、开关、告警、用户视图

## 节点防御：表与边界（2026-11-12 批 4.5b 从 node 迁入，行为不变）
- 属主表 13 张 `node_defense_*`（清单见 `docs/architecture.md` 4.1；`node_defense_events`、`node_defense_batches` 已在 00122 删掉），表名不改。代码平铺在 `service/defense_*.go`、`repo/defense_*.go`、`handler/defense*.go`（15 条 `/v1/node-defense/…` 路由与幂等作用域不变）、`task/`（`node:defense_publish`、`node:defense_decide`、`node:crowdsec_sync`、`node:defense_alerts`、`node:defense_daily`，任务名、排期与选项不变）。审计代号 `node.defense_*`、签名私钥封存 AAD、实时 topic 都不改。
- 依赖方向 node → security，本模块不 import node。本模块定义 `DefenseNodes`（`defense_ports.go`，`UseDefenseNodes`，在 `MissingPorts` 里），node 的 `*Service` 实现（`node/service/defense_port.go`）：服务器名（只给在役的：草稿、已退役、已删除的不给，所以没在服务但还在上报的机器不进总览「要看」、规则同步列表与防御告警，2026-11-29）、节点名（含已删除，节点给 `name` 不给展示名）、权限组名与是否停用、服务器与它未删除节点所在的权限组（有效开关用）、ASN 表与摘要、ASN 与名单状态、灰名单名单的配置与数据、自家服务器地址（DDNS 由 node 解析）、`MarkConfigChanged`。每个事实一次批量读一条 SQL；名字找不到的行在本模块丢掉（与原来的内连接同效），排序在本模块按名字再按 id 字节做（与库的 C 排序一致）。
- node 定义 `Defense`（`UseDefense`，在 node 的 `MissingPorts` 里）由本模块实现：`IngestDefense`、`DefenseSettings` / `DefenseSettingsFor`、`CurrentDefenseBundle`（会话层建流与下发用）、`RecordAuthSources`（在线入账后 node 把留下的条目的地址按顺序摊平交来）、`PurgeDefenseRetention`（node 的 `retention:node` 任务把三张防御表委托过来）。会话层的协商与下发（`FeatureDefenseV1`、`session_defense.go`、`DefenseBackend` 等可选扩展）留在 node。
- 签名私钥的封存器（`UseDefenseSealer`，在 `MissingPorts` 里）与 node 的 ECH 封存器是 app 里同一个 sealer。来源分类用已有的 `IPClassifier`（node 的 `ClassifySource`）。告警发送端（`UseDefenseAlerts`）与登录佐证（`UseLoginCorroboration`）可选。灰名单：本模块 `UseGreylist` 校验配置并建 CrowdSec 客户端，公开名单由 node 的 `UseGreyLists` 并进前缀名单刷新（拉取守卫在 node）。
- 比搬家前多的往返（`node/service/defense_stmt_pg_test.go` 钉住，同样的数据与调用对比 182c5fd24）：按服务器取有效开关 1→2（建流对齐与开关下发时每台服务器一次，不在心跳上）、防御总览 29→31（服务器名、服务器与权限组；来源的入站是节点 id 时再 +1 取节点名）、规则页总览 17→18（服务器名）、分组设置有覆盖时 +1（权限组名）；改分组设置时查权限组在不在与取名合成一次，少一次。其余（入账 3、规则包签发 16 / 再编译 13、取当前包 1 等）不变；在线入账仍是 8。
- 测试：本模块的内部测试不能引用 node 的 service（node 引用了本包，会成环），节点侧端口用 `defense_env_pg_test.go` 的 `testNodes`：事实走 node repo 的真 SQL，ASN 表、灰名单数据由测试放入，配置纪元只数提交后的次数。node 一侧的端口实现与真实互接（含 SQL 条数）在 node 的 `defense_port_pg_test.go`、`defense_stmt_pg_test.go`。名字与排序原来由 SQL 的连表与 ORDER BY 保证，现在在本模块做，`TestWithServerNamesOrderAndDropPG`（服务器按名字、同名按 id、找不到名字的行丢掉）与 `TestDefenseGroupSettingsOrderPG`（权限组按小写名、同名按 id）守着，2026-11-12 变异过。

## 节点防御告警（防御体系 DEF-702，`service/defense_alerts.go`、迁移 00079）
- 评估任务 `node:defense_alerts` 每分钟跑：读 `node_defense_status`（每台服务器最近一份上报）与 `node_defense_hourly` 的每小时合计，产出四类告警——断路器触发、规则包被拒收（扣掉断路器拦下的）、防御层熄火、来源事件激增（上一整点小时 ≥1000 条且 ≥ 前 24 小时每小时平均的 10 倍，平均为 0 时只看绝对下限；前 24 小时至少 6 个有数据的小时才评估）。上报超过 15 分钟的节点视为失联，前三条不再触发。断路器与拒收另要求节点此刻仍卡在旧规则包上（`stuckOnOldBundle`：节点 `rules_seq` 小于当前包 seq，且上报晚于签发 2 分钟以上；读不到当前包按不卡住）：两个计数是节点进程启动以来的累计数，不会回落，只看「> 0」会在节点早已用上新包后天天起条（11-29 修）。防御总览「要看」的断路器 / 拒收结论同口径，已跟上的节点只在正常结论里带一句累计次数。
- 判定是纯函数 `defenseAlerts(rows, hours, now)`，`EvaluateDefenseAlerts` 只负责读库与发送；一条发送失败不挡其他条，返回第一个错误。没装配 `UseDefenseAlerts` 时什么都不做（不读库）。
- 去重键 `breaker:<UTC 日>`、`rejected:<UTC 日>`、`tripped:<UTC 日>`、`surge:<小时>`（2026-11-26 起；此前按服务器 + 节点启动 id 起条，一次策略变动让 50 台节点落 54 条）：断路器、拒收、熄火各一条，跨节点合并（一台写名字，多台写「N 台节点」，正文列前 6 个名字 + 总次数 + 单台最多），同一天里条件持续成立只刷新同一条，Telegram 只发第一次；已确认的当天不重开（确认后当天新增节点也不再提醒），次日重新计。
- 投递走 notify 的 `NotifyAdminsDefense`（模板 `admin.defense_alert`，迁移 00079 种子与 `registry.go` 逐字一致）：配了管理员群组且降级开关 `notify.defense_telegram`（后台「安全 → 开关」，文案「防御告警发 Telegram」，迁移 00171，缺行按开）开着才发；关着时只写告警中心，已排进群的不撤回；变量只有 title / server / detail / advice，都按字数截断（60 / 80 / 300 / 300），不关某个用户（`writeAdminNotice` 的白名单里已加这个模板）。
- 处置写在 `panel/deploy/RUNBOOK.md` 第 18 章（含回滚到仅观察或关闭的四步）。变异检查 `docs/node-defense/mutate-alerts.sh`（47 个）不得有 SURVIVED。内核层助手故障目前没有上报字段，评估不到，手册里写明靠 systemd 自查。

## 防御开关与修改原因（防御体系 DEF-701-a，迁移 00080）
- `node_defense_settings` 是单行表（`id boolean CHECK (id)`），存总开关与 L2–L5 的期望档位 + 修订号 + `updated_by` + `note`。`note` 是**最近一次修改的原因**，选填（11-10 后台重做第五批起；此前必填）、trim 后最多 200 个 rune（`defenseRuleNoteMax`，与规则备注、策略原因同口径），没填存空串，后台显示「还没有记录原因」。
- `PUT /v1/node-defense/settings`（幂等 + `node_defense_settings`）整份替换五项并带 `note`；任一取值非法或原因超长都整份 422 并按字段指出，**在碰库之前**（handler 测试断言这一点）。内容没变时既不推进修订号也不写审计——原因只在真改动时有意义。
- 审计数据用 `reason` 键而不是 `note`：`audit/repo.selectRecords` 把 `data->>'reason'` 当「原因」列直接显示，`note` 只进展开详情。策略更新（`defense_rules.go`）与开关更新（`defense_settings.go`）都写 `reason`，改这两处时别写回 `note`。历史策略审计行是旧的 `note` 键，列表里看不到原因，只能展开。
- 前端 `defense/SettingsTab.tsx` 的「修改原因」卡片与 `logic.ts` 的 `buildSettingsBody(f, note)` 一一对应（`{ok, body} | {ok, errors}`，形状同 `buildPolicyBody`）；本地校验不过就不开确认框，直接在字段上报错。`NOTE_MAX` 在 `logic.ts` 定义，`rules.ts` 重新导出供既有引用。mock 在 `dev/mock/admin/defense.ts`，会把原因写进 `recordAdminAudit(..., reason)`。

## 防御开关按权限组覆盖（防御体系 DEF-701-b，迁移 00081）
- 「节点组」在本项目里落地为权限组（`node_pool_members`）：服务器表没有分组字段，而一台服务器上常挂多个池的节点。一台服务器挂多个池时逐级取最保守的一档（与 pdnd 的 `defense_panel.go`「多面板取最保守」同一规则），实现在 `repo.EffectiveDefense` 那一条 SQL 的 `min` 聚合里，不要在 Go 里再写一遍；服务器挂了哪些池由 node 的 `DefenseServerPools` 给（未删除的服务器与节点），以 JSON 参数传进这条 SQL。
- 所有开关行（全局 `node_defense_settings` 与每个 `node_defense_group_settings`）共用序列 `node_defense_settings_push_seq`，`push_revision` 只增不减。**节点的 `applied_revision` 认的是 `push_revision`，不是 `revision`**：`revision` 只是后台显示的「第 N 版」。加 / 改 / 撤覆盖都必须经 `BumpDefenseGroupRevision`（它同时推进全局那一行的 `push_revision`），否则撤覆盖会让有效修订号倒退、会话层的「只发更大的」把真实变化挡掉。
- 下发改成按服务器（node 的会话层）：`SessionBackend` 若实现 `DefenseSettingsForBackend` 就用 `DefenseSettingsFor(ctx, serverID)`；只实现旧的 `DefenseSettingsBackend` 时退回全局（对没覆盖的服务器是正确答案）。新增下发路径时别绕开这个接口。
- 接口 `GET/PUT /v1/node-defense/groups`、`DELETE /v1/node-defense/groups/:pool_id`：读要登录，写与撤都要 `Idempotency` + 原因（选填，≤200 字；撤销没有请求体时按空处理）。前端调 `DELETE` 也必须带幂等键，漏了会被 400 挡下（曾经就是这样显示的「撤销没反应」）。
- 总览的 `servers[]` 带 `pools` / `desired_mode` / `desired_levels`（这台服务器覆盖后的有效档位），前端 `serverSync` 用 `desiredFor` 判断「待应用」，不要退回全局开关比较。

## 用户详情防御视图与写操作的原因（防御体系 DEF-701-c；原因 11-10 起选填）
- `Service.UserDefense(ctx, ips)`（`service/defense_user_view.go`）回答「这个账号用过的 IP 在节点上被怎么判过」：来源键 IPv4 /32、IPv6 /64（`defenseSourceKey`），去重、上限 `UserDefenseMaxIPs`=50，每条带画像（复用 `ProfileSources`）、归类（`IPClassifier`，即 node 的 `ClassifySource`）、生效中规则（级别 + 到期）、30 天事件合计与最近出现。被封与高分排前。任何一段读失败都降级成「没有数据」并记日志，不让画像请求失败。
- **按 IP 查，不按用户查**：返回的只有 IP 上的事实，不含任何账号身份。别往里加「这个 IP 上还有哪些账号」——共享出口背后是别人；只保留「N 个账号登录过」这种计数（画像里已有的 `panel_shared` 就是这条线）。
- identity 侧只经 `OpsDefense` 窄接口（`app/adapters.go` 的 `opsDefenseAdapter`）调用，`UserProfile.Defense` 原样透传；没装配时 `sources` 是空数组而不是 null（前端 schema 要求数组）。
- 事件合计的坑：库里的 `host(source)` 对 IPv6 **不带掩码**，而来源键是 `/64`。`repo.DefenseSourceTotals` 回的键要用 `sourceTotalsKey` 转回前缀地址再查，否则 IPv6 的 `events` 永远是 0。这一条曾经真的错过一次（SQL 里还多打过一个逗号，整条查询静默失败）。
- 前端在 `admin/screens/users/RiskTab.tsx`（「最近使用的 IP」之后）与 `users/defense.ts`（展示口径：`defenseKindText` / `defenseRiskText` / `defenseRuleText` / `defenseUntilText`）。到期时间是**往前**算的，`core/format.ts` 的 `relativeTime` 只往后看，不要混用。归类与档位的名字要与 `screens/defense` 一致（两处各留一份映射，别跨页 import）。
- **写操作都收原因，但选填**（11-10 后台重做第五批，用户定「原因只在涉钱处必填」；此前按设计文档 §6「配置误操作」必填）：开关、池覆盖、策略、新建规则、确认 L5、驳回 / 撤销规则、增 / 删豁免，全部 `requireDefenseReason`（`defense_rules_types.go`：trim 后 ≤200 rune，空串放行）或同口径的内联校验，原因进审计的 `reason` 键（审计列表「原因」列读的就是它，没填就是空串，审计照写）。新增任何影响真实流量的写接口时照这个办：`Idempotency` + 原因字段 + 审计。
- 「没改动就不写审计」不算违反上一条：开关、池覆盖、策略在内容与现状相同时直接回现值、不推进修订号。判据是「有没有改动」，不是「有没有带原因」。
- 删豁免的审计同时带 `added_note`（当初登记的备注）与 `reason`（这次删的原因），两个键别合并。

> 从 `module-security.md` 拆出，按路径单独加载，文字未改。
