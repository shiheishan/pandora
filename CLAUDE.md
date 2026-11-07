# Pandora Panel

Xboard 类代理订阅面板（`panel/`）加自研 NativeCore 节点端（`pdnd/`）。

- 项目全貌、部署与进度看 README.md；当前任务看 `.claude/TASKS.md`。
- 面板前端在 `panel/frontend`（React + TypeScript + Vite），构建产物嵌入 `panel/web`，由面板在根 `/` 下发。
- 这些规则都写给主会话；不开子 Agent（见「协作方式」）。

## 当前阶段：10-19 问题整理（首个 Release 之后）

后端已换成主流、有社区和第三方维护的技术栈（P0–P7，2026-10-13 完成），下表与下面的架构规矩继续有效。P8 测出的四个瓶颈已优化合入（10-14），性能改动一律过同机性能闸门。门户 v5、后台 v4 已落地，首个 Release v2026.10.17 已发（10-17）。现在按用户 10-19 的问题整理逐条核对现状、补缺口，进度看 `.claude/TASKS.md`。

| 方面 | 用什么 |
|---|---|
| Web 框架 | gin |
| 数据库访问 | GORM + PostgreSQL 18 |
| 缓存、限流、会话 | Redis（go-redis），替换 Valkey |
| 队列与定时任务 | asynq |
| 配置 | viper |
| 日志 | zap + lumberjack 滚动 |
| 鉴权 | JWT（短期访问令牌）+ Redis 里的会话（可吊销） |
| 节点端 ↔ 面板 | gRPC 双向流 + protobuf，mTLS 做加密与认证 |
| 钱 | decimal（Go 用 shopspring/decimal，库里 NUMERIC），不用浮点 |
| 迁移 | goose 版本化 SQL，每个都有 Down |

- 每个请求带 req_id（`X-Request-ID`，没有就生成），写进日志、错误响应、gRPC 元数据和队列任务。
- 每个接口单独定义请求与响应 DTO，不把数据库模型直接序列化出去。
- 前端不换；接口的 JSON 形状尽量保持不变，前端照常能用。
- 旧栈（chi、pgx 手写 SQL、自研令牌、签名通道与 UniProxy、Valkey）已在 P7 删除（2026-10-13），不再恢复。

## 取舍原则

- 先看需求，再找现成方案：成熟的第三方库或标准做法能解决的，不自己写。不为理论上的性能优势引入自研协议、自研格式或额外的复杂度。
- 方案看四件事：可维护性、安全、用户体验、性能。可维护性和安全不为性能让步。新代码照样防明显退化（N+1、全表扫描、无界并发、每请求多余的往返）；性能优化要有测出来的瓶颈，过性能闸门（`panel/tests/perf/gate/`，perf-gate skill）：同机 A/B、先量噪声，带改前改后的数字，有退化不合。
- 安全不让步：认证、权限、钱、密钥相关的做法不能比现在弱。
- 改动量不是取舍理由；也不为「以后可能用到」提前做抽象或通用化。
- 换掉一种做法就删掉旧的，不留长期双轨。

## 架构规矩（新代码必须满足）

1. **分层**：handler 只做参数绑定与校验、调 service、写响应；service 放业务规则和事务边界；repository 是唯一使用 GORM 的地方。handler、中间件不碰数据库。
2. **模块边界**：每张表只有一个属主模块；别的模块要数据，调属主模块的 service，不直接读写别人的表；模块之间不循环依赖。面板是一个进程（serve / worker / migrate 等子命令），不为了「看起来模块化」拆进程、拆包。
3. **迁移与 DDL**：迁移是 goose 版本化 SQL，每个都有 Down，确实不可逆的写明原因；不用 GORM AutoMigrate。CI 跑 up → down → up。会锁大表、失败代价高的 DDL 写清预检、超时和失败后怎么回滚。
4. **数据约束进数据库**：NOT NULL、CHECK、UNIQUE、外键能加就加；钱和余额的变动走只追加的账本。
5. **回归普通**：错误、响应、日志、配置、鉴权各只有一套统一做法；用社区里最常见的写法，不发明新机制。
6. **不留死代码**：没有调用方的代码、只剩测试在用的函数、被替换的旧做法，当场删掉，不注释掉、不留着备用。守卫：golangci 的 unused、`.github/scripts/deadcode.sh`（panel、pdnd，忽略表 `<module>/.deadcode-ignore`）、前端 knip（`npm run lint`）。

分层和模块边界用 golangci-lint 的规则（如 depguard）钉住，不再写自研的源码扫描测试。

## 交互

- 每次回答以「哥」开头。
- 交互用中文，代码注释用中文。
- 某一步不需要我参与时，就继续往下做，把进度说明和下一步操作放在同一条消息里。只有在两种情况下才停下来问我：没有我就无法继续时；或者要做破坏性操作之前，包括删除数据、强制推送（force-push），以及修改本仓库以外的任何东西。我发来测试机 IP，即同意按 test-machine skill 登记（`~/.ssh/config`、`~/ai/servers/`）。
- 工程取舍按上面的原则自己定并说明理由；产品规则交我定。

## 协作方式

用户 2026-11-02 定：不开子 Agent，不派 composer，一切工作由主会话自己做。下面是主会话的做法。

### 做法

- 先调查，再动手：读代码，定好接口、数据结构、迁移号、要改的文件，再改。
- 按任务大小：小任务直接做；大任务（多文件、新功能、涉及钱、权限、迁移、节点通道）先在 `.claude/TASKS.md` 写清目标、范围、不做什么、验收方式，一项一项做，每项做完打勾并写一句结论。
- 共享文件（公共类型、路由表、proto、迁移）先写好，再写依赖它的代码。
- 不用 Agent 工具，不用 composer-dispatch、dispatch-task 这两个 skill（它们是派子 Agent 的做法，已停用）。

### 检查与集成

- 改完自己跑检查：gofmt、go build、go vet、改动包的 go test（本机 PG 起着时含 PG 用例，见 verify skill「本机 PG」）、前端 `npm run typecheck`、`npx eslint <改过的文件>`、相关的 vitest。全量测试、`-race`、全仓 lint、e2e 与浏览器验证按 verify skill 的要求做，别和 `npm ci` 并发。
- 认证、权限、钱、迁移、节点通道的改动，合入前主会话按 pre-merge-review skill 的清单自查，把检查项和证据列在回复里，不派别的 Agent 审查。
- 要用浏览器的验证（flow-walk、ux-review）与上服务器的操作，也由主会话做。
- 收尾附一张表：事项 | 结论 | 证据。


## 在哪里找约定

- 按目录生效的约定在 `.claude/rules/`，文件头的 `paths:` 写着管哪些目录。它只在用 Read / Edit / Write 碰到匹配文件时自动加载；用 Bash（cat、sed、grep）读文件或只看 `git diff` 时不会加载。所以要改或审某个目录的代码，先用 Read 打开那里的一个文件，或直接读对应的规则文件；改了对应代码，同步改写这些规则。
- 验证、推送后等 CI：verify skill。
- 性能改动：perf-gate skill；合入前独立审查：pre-merge-review skill；发版：release skill。
- 后台加设置项：add-setting skill；数据巡检报警后修数据：data-repair skill；网站与前端页面测试一律用 ego-browser（flow-walk、ux-review 里写了用法），不用内置浏览器（用户 10-21 定）；ego 连不上就停下告诉我。
- skill 用 `~/ai/skills/bin/skills` 管理：项目自己的 skill 在 `.agents/skills/`（`.claude/skills` 是指向它的链接）；共享的 skill-creator 是本机链接，不入库。新做或改 skill 用 skill-creator。

## 仓库约定

- panel 与 pdnd 是两个独立的 Go module：面板是 `github.com/aegispanel/aegis`，pdnd 沿用旧名 `github.com/aegispanel/nodeagent`。
- 本地数据基座是 `panel/dev/docker-compose.yml`（PostgreSQL 18 与 Redis 8 只绑 `127.0.0.1:5433` / `6380`），变量在 `panel/dev/.env`（从 `dev/.env.example` 复制，被 git 忽略）。
- 全仓库用 LF，只有 `*.ps1` 用 CRLF（`.gitattributes`）。
- 发版：在 `main` 上打 `v*` 标签并推送，`.github/workflows/release.yml` 构建、出来源证明、建 Release。推 `main`、打标签、发 Release 都先问我。
- 只删注释、不改行为的全仓批量提交，登记在 `.git-blame-ignore-revs`；clone 后执行 `git config blame.ignoreRevsFile .git-blame-ignore-revs` 启用。
- 单个 .go 文件不超过 800 行（含测试）。豁免只有 fork 来的 `pdnd/internal/reality/**`、`pdnd/internal/realityquic/**`（保持上游的文件划分以便合上游）。守卫是 panel 的 `tools/refactorcheck/linelimit_test.go` 与 pdnd 的 `linelimit_test.go`；超限按主题拆分，不加豁免，改豁免表要我授权。

## 红线：仓库公开

- 仓库只放产品，不写入任何具体部署的值：服务器 IP、域名、后台路径前缀、密钥、从生产导出的数据。
- 测试夹具只用虚构数据，模板只含占位符。
- 真实服务器 IP、域名和私有 gitleaks 规则 `gitleaks-private.toml`，只放在被 git 忽略、只在维护者本机存在的 `ops-local/`。
- 提交前闸门 `.githooks/pre-commit`：
  - 用 gitleaks 扫暂存区，公开规则是 `.gitleaks.toml`，`ops-local/gitleaks-private.toml` 存在时一并加载；没装 gitleaks 也拒绝提交。
  - clone 后执行 `git config core.hooksPath .githooks` 启用。
  - 私有规则由 `ops-local/gitleaks/gen-private.sh` 从 `~/.ssh/config` 与 `~/ai/servers` 生成（真实 IP 的点分与短横线写法），加测试机后重跑；worktree 里的提交回主仓库的 `ops-local/` 加载。
- gitleaks 命中必须停下处理。扫描不得与提交、推送串在同一条命令里。
- 现场值（IP、域名、后台前缀）只放 `~/.ssh/config`、`~/ai/servers/`、`ops-local/<目录>/`；口令只经 stdin 或 0600 文件传，不出现在命令行参数、输出和记录里。
- 不读 `ops-local/**/secrets/`。
- 测试机不重装、不改套餐。删机只删我在对话里点名的那几台（或我明说授权删的范围），先列清单与账单，再用 test-machine skill 的 `vultr-delete.sh --yes` 删并撤登记；我自己在控制台删的，说删了之后 agent 去掉登记（见 test-machine skill「回收」）。

## 长任务的任务清单

- 任务会话开工时，先在 worktree 里建 `.claude/TASKS.md`（被 git 忽略），把要做的事列成勾选清单。
- 每完成一项，立刻打勾并写一句结论。
- 新发现和对话里的新决定，当场追加进清单。

## 环境与工具坑

- go 与 npm：`go build/test/vet` 不与 `npm ci` 并发（node_modules 里的 flatted 带 Go 包，并发时 go 假失败）。
- 本机 Go：缺省 1.27.x（Homebrew，10-20 为 1.27.2），比 go.mod 的 1.26.10 新。本机所有 go 命令加 `GOTOOLCHAIN=go1.26.10`（模块缓存里已有，`GOPROXY=off` 也能切），结论才与 CI 同口径，报告里注明本机 Go 版本。pdnd 去掉 sing-box 后已能在 1.27 下链接（10-14）；还依赖 sing-box 的只剩 subscription-e2e 的 tools 模块，升 Go 1.27 前先处理它，见 deps-upgrade skill。
- 本机（这台 Mac）没有 docker：冒烟栈、Playwright 购买路径、要 Docker 起 Redis 或 PG 的部署测试、要 root 的真 nginx 测试本机跑不了，以 CI 为准（生产装法只有 install.sh，10-21 删了 Docker 装法）。PG18 与 Redis 用 Homebrew 装了（用户 10-21 同意），不常驻：`.agents/skills/verify/scripts/local-db.sh start|stop`，PG 用例与迁移往返推送前在本机跑（verify skill「本机 PG」，要 `TZ=UTC`）。本机是 16G 内存的笔记本：注意磁盘、CPU、内存占用，用完停库，不同时开多路全量、`-race` 留给 CI。
- 1Password SSH agent：推送或 ssh 报签名失败，多半是沙箱连不上 agent 或 agent 锁着。Bash 调用设 `dangerouslyDisableSandbox: true` 重试，仍失败就请我解锁；不改走 HTTPS。
- 测试机上起后台进程一律 `ssh -n host 'cd /root/x; setsid -f ./x > log 2>&1 < /dev/null'`，两台机器分两条命令发；远端 `pkill -f` 的模式要锚定（`pkill -f '^vmstat'`），否则会误杀自己的 ssh 会话；限时的故障注入在远端自带撤销（`setsid -f sh -c 'sleep N; iptables -D …'`）。本机是 macOS，没有 setsid。
- 性能闸门的测试机用 ssh 别名指定（主目录 `ops-local/netcup-perf/gate.env`），机器规矩先读 `~/ai/servers/` 下它的 `AGENTS.md`：只放虚构数据、测试端口只听回环、不改系统设置；机上日志可能带后台路径前缀，引用前先打码（`gate.sh` 的输出已打码）。一次运行约 30 分钟，放后台跑，同一时间只跑一个。
- 等 CI：前台跑主目录 `ops-local/memoh-ci/` 的 `wait-status.sh` / `wait-github.sh`，Bash timeout 设 600000，wait-status 加 `MEMOH_PICKUP=540`；被截断就原样再跑，累计 wait-status 30 分钟、wait-github 60 分钟仍无结论按退出 2 处理。

# Compact instructions

压缩时优先保留：

- 最终目标和完成标准（原样保留，不要改写）
- 当前阶段的决定与我中途追加的要求和限制
- 试过但失败的方案及原因
- 基准测试命令，以及各步骤前后的数字
- 当前做到哪一步、下一步做什么

可以丢弃：完整日志、大段测试输出、已经读过的文件全文。

压缩后先重新读 `.claude/TASKS.md`（顶部「压缩后先读」一节）再继续。
