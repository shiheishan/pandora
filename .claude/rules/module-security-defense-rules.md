---
paths:
  - "panel/internal/module/security/service/defense_rules*"
  - "panel/internal/module/security/service/defense_compile*"
  - "panel/internal/module/security/service/defense_decide*"
  - "panel/internal/module/security/service/defense_sign*"
  - "panel/internal/module/security/service/defense_greylist*"
  - "panel/internal/module/security/repo/defense_rules*"
  - "panel/internal/module/security/handler/defense_rules*"
  - "panel/internal/module/security/task/**"
---

# 安全模块 · 节点防御：规则下发与灰名单

## 规则下发（签名规则包、决策引擎、国内机房策略，迁移 00075；防御体系 DEF-401~406）
- 面板决定封谁，节点只执行：显式规则表 `node_defense_rules`（L4 ≤24h、L5 ≤30d，没有永久规则；手工建的立刻生效；**自动只到 L4，L5 只能由人确认**，待确认的提议 7 天不确认作废；同前缀同级别的在途规则唯一）、策略表 `node_defense_policies`（现在只有 `cn_datacenter`：off / monitor / enforce，种子是 monitor；**切 enforce 按误判回放的四级风险确认**（见上一节），任何修改进审计，原因选填（3 级起开启必填））。类型与常量在 `service/defense_rules_types.go`，增删确认撤销在 `defense_rules.go`，决策在 `defense_decide.go`，编译签发在 `defense_compile.go`，签名密钥在 `defense_sign.go`（主密钥封存，封存器由 app 经 `UseDefenseSealer` 注入，AAD `node_defense_signing_key`，密钥丢了或主密钥换了不要静默重新生成，那会让所有节点拒收）。
- **编译 = 显式规则 + 策略前缀**：策略把国内机房（高把握）ASN 经 `ipintel.Table.Prefixes` 展开，豁免整段切掉；**每个候选封禁前缀都必须过 `FilterDenyPrefixes`，读豁免失败整次放弃、旧包保留**（宁可不封）。策略展开超过 `policyMaxPrefixes`（6 万）整个策略不下发（不下发半份；真实数据上展开 1259 条）；比 /12 宽的拆成 /12。规则指纹（对编译结果取哈希：每条规则的操作、级别、前缀、ID、原因与到期时间、签名密钥；每分钟先编译再比，豁免前缀不直接进指纹，只有盖住规则才改变结果，所以新增认证来源不会出新版；`TestPublishIgnoresUnrelatedLearnedExemptionPG`）相同且 6 小时内发过就不重发，超过 6 小时重发一次让节点上的剩余 TTL 重新对齐；内容变了才推进配置纪元，经会话 `SessionResponse.defense_rules`（`OutDefenseRules`，只发给协商了 defense_v1 的节点）下发。定时任务 `node:defense_publish`（1 分钟）与 `node:defense_decide`（5 分钟），注册在本模块 `task/`。
- 决策（`defprofile.Decide` 纯函数 + `DecideDefense`）：只有评分进 severe 才自动处置；共享出口类（固网 / 移动 / 教育网）与内网不自动处置；L4 有效期按这个来源 30 天内被封次数 10 分钟 → 1 小时 → 24 小时，封过 3 次以上再提议 L5。限额：总开关或 L4 关了整轮不跑、24 小时窗口内事件不足 20 条不画像、取前 200 个来源、一轮最多新建 50 条、在途规则总数 2000、与豁免重叠的跳过；先封分数高的。自动规则不带操作者，审计动作 `node.defense_rule.auto`。
- 接口：`GET /v1/node-defense/rules`；`POST /v1/node-defense/rules`、`POST /v1/node-defense/rules/:id/confirm`、`DELETE /v1/node-defense/rules/:id`、`PUT /v1/node-defense/policy` 都要重新认证与幂等键（scope `node_defense_rule_create / confirm / revoke`、`node_defense_policy_update`）。新增审计动作要同步进前端 `security/logic.ts` 的 `ACTION_NAMES` 与资源类型。页面「节点防御 › 拦截规则」（`defense/RulesTab.tsx`、`RulesModals.tsx`、`rules.ts`），mock 在 `dev/mock/admin/defense-rules.ts`，与 Go 的校验同口径。
- 保留：`node_defense_rules` 永久保留（用户 2026-11-09 定「主要数据永久保存」；原来撤销或到期满 30 天清理，已删）。变异检查 `docs/node-defense/mutate-rules-panel.sh`（117 个，3 个等价变异在脚本注释里说明；`i-v4-exclude-end` 靠 `TestPrefixSetPrefixesMatchesEncode` 开头的单地址边界断言杀死——没有它时展开会一路生成几十亿条前缀、测试进程被系统杀掉），改编译、规则、决策、前缀展开前后都要重跑，不得有 SURVIVED；真实数据展开数量用 `IPINTEL_REAL_FILE=… go test -run TestPolicyExpansionRealDataset -v`。

## 外部情报灰名单（防御体系 DEF-602，迁移 00077，`service/defense_greylist.go`、`pkg/crowdsec`）
- 语义：公开扫描器 / 滥用名单与 CrowdSec 拦截器的决定编成规则包里的 `Grey` 规则（操作 3），节点把命中的来源放在 L2 / L3，**只降级、不封禁**。上限 L3 在三处各守一次：`crowdsec.Map`、`defrules` 编码校验、节点执行；`TestMapNeverExceedsL3`、`TestGreylistNeverProducesDenyPG` 守着。不要为灰名单加 L4+ 的路径。
- 策略键 `greylist`（`node_defense_policies`，off / monitor / enforce，缺省 off）经已有的 `PUT /v1/node-defense/policy` 开关（请求体 `key` 缺省或 `cn_datacenter` 是国内机房，`greylist` 是灰名单，其他值 400）；切 enforce 不需要误判回放闸门。**旧版节点不认识 Grey 操作，会整包拒收**：先升级节点，再开 monitor（节点只数「本来会降级」，规则带 `ReasonObserve`），观察后才 enforce。off 时规则包里没有任何 Grey 规则。
- 来源与配置：`defense.greylist.lists`（名称小写字母数字下划线 1～24 位、https 地址、级别 2 或 3，最多 8 个，写在配置文件）；`defense.greylist.crowdsec.url`（配置文件）与拦截器密钥（只能走环境变量 `PANDORA_DEFENSE_GREYLIST_CROWDSEC_API_KEY` / `_FILE`，写进配置文件启动即拒）要么都配要么都不配；app 的 `wire.go` 先装本模块的 `UseGreylist`，配置不合法直接启动失败，再把名单交给 node 的 `UseGreyLists`。名单沿用 node 前缀名单的拉取、严格解析与缩水守卫（node 的 `defense_port.go`：`greyListMinRows=20`、`greyListMaxShrink=0.6`），名单名带 `grey_` 前缀，不参与 Tor / 云分类（`ListHits` 跳过 `Grey != 0`）。
- CrowdSec：`GET /v1/decisions/stream?startup=…&scopes=ip,range`，头 `X-Api-Key`；第一次、出错之后、每 6 小时（`crowdsecFullResync`）用 `startup=true` 拿全量，失败只记状态不清空已有集合；任务 `node:crowdsec_sync` 每分钟一次。映射：ban 且场景含 scan / prob / crawl / enumerat → L3，其余一律 L2；国家 / AS 范围、模拟决定、剩余 <60s、过宽范围（IPv4 <16、IPv6 <32）忽略；到期按 24h 封顶；内存集合上限 10 万。
- 编译：候选 = 公开名单（按配置顺序）+ CrowdSec，同前缀留高级别（平手留先到的），内网 / 非全局地址静默忽略，前缀下限 IPv4 /16、IPv6 /32；单包最多 `greyMaxRules=30000`，超出按（级别高、名单先列、地址）截断并在摘要里提示；每条候选都要过 `FilterDenyPrefixes`（自家服务器、人工豁免、最近认证成功的来源），读豁免失败整次放弃；规则 id 从 `2<<40` 起、TTL 12h（`greyRuleTTL`，每次编译重新断言）、原因 5 公开名单 / 6 CrowdSec。去重哈希含模式、前缀、级别与原因——改了名单级别或模式必须出新包（`TestGreylistPublishNotStalePG`）。
- `GreylistStatus` 给后台页用（策略、灰名单名单状态、CrowdSec 条数 / 丢弃数 / 最近同步 / 最近错误，不含密钥）；后台页面还没做（DEF-701）。
- 变异检查 `docs/node-defense/mutate-greylist.sh`（170 个，两个等价变异的理由写在脚本头）不得有 SURVIVED；改了灰名单的收集、编译、映射、客户端或线格式前后都要重跑。

## 灰名单计数与后台页（防御体系 DEF-701，迁移 00078）
- 节点上报 `grey_applied`（灰名单命中后真的抬了分数的次数）与 `would_grey`（灰名单策略在 monitor 时「本来会降级」的次数）：proto `DefenseStats` 字段 20 / 21 → `core.DefenseStats` → `node_defense_status` 两列（节点自本次启动起的累计值，每次整行覆盖）→ 规则页 `nodes[].grey_applied / would_grey`。monitor 阶段靠 `would_grey` 判断灰名单会不会误降级真实用户，不要删。
- 节点上报内核层（root 助手 + nft）状态 `kernel_fw` 与端口扫描标记累计数 `kernel_fw_scan_flags`：proto `DefenseStats` 字段 22 / 23 → `core.DefenseStats` → `node_defense_status` 两列（迁移 00082）→ 总览 `servers[].kernel_fw / kernel_fw_scan_flags`。状态码是节点与面板之间的契约，定义在 `pdnd/kernel/defense_fw_run.go` 的 `FWState*`（off / idle / ok / truncated / helper_error / no_helper / no_snapshot，由 `fwBridge.state` 按严重程度归类：写不了文件 > 助手应用失败 > 放行名单被截断 > 还没有快照），面板入库时 `kernelFWCode` 只认这些码、其余存成 `unknown`（节点自报，不把任意文字写进库），空串 = 旧节点没报，页面显示「—」。前端文案在 `screens/defense/logic.ts` 的 `kernelFWView`，新增状态码要三处同改（节点常量、面板白名单、前端文案）；`defense_fw_state_test.go` 对每个码有用例，变异过 6 个。
- `GET /v1/node-defense/rules` 多了 `greylist`（`mode / revision / note / updated_at / rules / lists[] / crowdsec{}`，来自 `GreylistStatus`，不含密钥）；`rules` = 规则包总数 − 手工 − 自动 − 策略，不会为负。`PUT /v1/node-defense/policy` 请求体的 `key` 缺省是国内机房策略，`greylist` 是灰名单策略（前端 `buildPolicyBody(form, current, 'greylist')`）。
- 页面「节点防御 › 拦截规则」多了「外部情报灰名单」卡片（模式标签、一句话摘要、CrowdSec 同步状态、名单状态表）与节点表的「灰名单 降级 / 本来会降级」列；弹窗 `RulesModals.tsx` 的 `PolicyDialog` 国内机房与灰名单共用，灰名单没有误判回放门禁，但提示「先升级节点再开」。mock 在 `dev/mock/admin/defense-rules.ts`（`greyPolicy`），`tests/mock-admin-defense-rules.test.ts` 守着与 Go 同口径。

> 从 `module-security.md` 拆出，按路径单独加载，文字未改。
