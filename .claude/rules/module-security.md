---
paths:
  - "panel/internal/module/security/**"
---

# 安全模块（security）

- 2026-11-12（批 4.5a）由 `module/guard` 整体改名，行为不变。只改了 Go 包路径与 app 里的变量名；表名 `guard_*`、接口路径 `/v1/guard/…`、审计代号、任务名、Redis 键、命令 `pandora admin guard-reset`、前端目录 `admin/screens/guard` 都不改（已落库、在队列里、前端与运维在用）。代码里指「边缘守卫」这块功能的名字（`Guard` 接口、`UseGuard`、`guardNode` 等）保留。
- 守卫、风险评分、蜜罐、行为判定、探测统计的规则在 `panel-http.md`；告警在 `module-notify.md`；后台页面在 `screens-admin-security.md`。
> 节点防御（`node_defense_*`）的细则按路径拆出（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 表与边界、开关与权限组覆盖、告警、用户详情防御视图、写操作的原因 → `module-security-defense-core.md`（`service/defense.go`、`defense_ports*`、`defense_settings*`、`defense_overview*`、`defense_alerts*`、`defense_user_view*`、`handler/defense.go`）
> - 规则下发（签名规则包、决策、策略）、外部情报灰名单 → `module-security-defense-rules.md`（`defense_rules*`、`defense_compile*`、`defense_decide*`、`defense_sign*`、`defense_greylist*`、`task/`）
> - 误判回放与豁免、来源画像、源端口 / syn_scan / scanner_fp 信号 → `module-security-defense-replay.md`（`defense_replay*`、`defense_risk*`、`defense_exempt*`、`defense_own*`、`defense_profile*`）

## 节点防御：每次都要守的
- 依赖方向 node → security，本模块不 import node；节点事实经 `DefenseNodes` 端口，node 的 `Defense` 端口由本模块实现。表名 `node_defense_*`、路由 `/v1/node-defense/…`、任务名、审计代号 `node.defense_*`、签名私钥封存 AAD 都不改。
- 面板决定封谁，节点只执行。**每个候选封禁前缀都必须过 `FilterDenyPrefixes`**，读豁免失败整次放弃编译、旧包保留（宁可不封）。自动只到 L4，L5 只能由人确认；没有永久规则。
- 外部情报灰名单**只降级、不封禁**，上限 L3；不要为灰名单加 L4+ 的路径。旧版节点不认识 Grey 操作会整包拒收：先升级节点，再开 monitor，观察后才 enforce。
- 签名密钥丢了或主密钥换了不要静默重新生成，那会让所有节点拒收。
- 来源画像的档位**仅建议，不直接处置**；用户详情防御视图**按 IP 查，不按用户查**，不往里加账号身份。
- 新增任何影响真实流量的写接口：`Idempotency` + 原因字段（选填，≤200 rune，进审计的 `reason` 键而不是 `note`）+ 审计；内容没变时不推进修订号、不写审计。
- 节点的 `applied_revision` 认的是 `push_revision`，加 / 改 / 撤权限组覆盖都必须经 `BumpDefenseGroupRevision`。
- 新增场景或状态码要多处同改（`DefenseScenarioNames`、`defprofile` 常量、前端 `logic.ts` 与 mock、节点常量）；改编译、规则、决策、画像、灰名单前后重跑 `docs/node-defense/mutate-*.sh`，不得有 SURVIVED。

## 内鬼名单（2026-11-21，迁移 00165 `guard_insiders`）
- 后台独立的「内鬼邮箱 + 内鬼 IP」记录（来自风险情报库 fuckgfw），**只存、可查**：不参与 `Check`、不拦注册登录、不进守卫名单，也不受名单一键重置与到期清理影响。永不解除：库里 `deny_mutation` 拒绝 UPDATE / DELETE / TRUNCATE，接口只有 `GET|POST /v1/guard/insiders`，没有删改；`created_by` 不挂外键（语句级触发器表上 SET NULL 外键会让删用户失败，操作人看审计 `guard.insider.add`）。
- 邮箱统一小写，IP 只收单个地址（不收网段），按（类型，值）去重；一次 ≤1000 条。前端在「名单」页最下面的只读卡（`guard/InsidersCard.tsx`），没有添加入口，导入走接口。是否拦注册 / 登录未定，要做先对照现有用户再开新批。

## 内鬼组（2026-11-21，迁移 00166 `guard_insider_accounts`，未发布）
- 后台手动确认的内鬼账号，**只增不删**（`deny_mutation`，接口只有 `GET|POST /v1/guard/insider-accounts`，没有移出；不挂外键）。与内鬼名单（`guard_insiders`，只存可查）无关：入名单不影响下发，入组才影响。
- 入组 `AddInsiderAccount`：一个事务里写组记录 → 经 `NodeIdentityRotator`（subscription 的 `RotateNodeIdentities`，换名下全部订阅的 `proxy_uuid`、令牌不动、旧链接仍有效）→ 写审计 `guard.insider_account.add`；已在组里返回 false 且什么都不做；不能把自己加进组；换身份失败整笔回滚并撤回快照。进程内快照 `IsInsiderAccount` 给 subscription 的拉取热路径用（不查库），`Reload` 重读。
- 组内账号续费、购买、门户页面照旧，只在订阅下发处换假线路，见 `module-subscription-pull.md`「内鬼组」。独立节点授权本批不做假（有机会再做）。
- 发布开关 `release.security.insider_group`（迁移 00167 种为 enabled=false，后台文案「暂停内鬼组假订阅」）：开着（暂停）时 `IsInsiderAccount` 恒为 false、组内账号照旧拿真订阅，且不能入组（422）；上线验收后在「安全 → 开关」关掉暂停才生效。进程内副本随 `Reload`（30 秒）重读，读开关出错按关处理。回滚：重新打开暂停即恢复真订阅（节点身份已换，需刷新订阅）；迁移 Down 会丢整份组名单，先导出。
