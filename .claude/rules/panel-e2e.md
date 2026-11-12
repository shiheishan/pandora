---
paths:
  - "panel/tests/**"
---

# 端到端脚本（panel/tests）

- `panel/tests/*.sh` 打真实的 `pandora serve` + `pandora worker`（门户 `127.0.0.1:9000`、后台 `127.0.0.1:9001`，脚本里的 `PUB` / `ADM`）和真库；以 CI 为准。Windows 机上可在 WSL 起一次性栈照 CI 的 e2e job 跑（本机 PG18 里新建带 `e2e` 段的库、`redis-server --port 6391` 一次性起；`go build ./cmd/pandora`；env 照 job；本机 9443 常被别的容器占，设 `PANDORA_GRPC_NODE_ADDR=:19443`）；11-10 这样跑通了 e2e job 的全部脚本（含 `risk_e2e.sh`）与 `invariants.sql`；node-e2e 四个脚本也在本机跑通（要先编 `pdnd/release/nodesim` 与 pdnd 根的 `pandora-native`，每个脚本的 `*_E2E_DISPOSABLE` 变量都要给）。
- 这些工作流只在 `pull_request` 与手动触发时跑，push 到 main 不触发（11-07 因 GitHub 账单去掉；11-11 试加回，推上去 6 个工作流 3 秒内全部「账单未付、作业没启动」失败，当天又去掉。账单恢复后再加回，paths 与各自 PR 触发一致）：脚本跟不上产品改动时不会有人看见，直到下一个 PR 才红（11-10 发现 e2e 已烂了一批：二次认证删了、节点改 `pool_ids`、套餐没有归档、门户如实提示「该邮箱未注册」、渠道列表回显密钥、原因选填、`nodes.pool_id` 列没了）。改了这类产品行为，同一提交里跟着改脚本。
- 后台不再有二次认证（11-09）：脚本登录拿令牌就够，不再调 `/v1/auth/reauth`（`auth_e2e.sh` 留一条断言它回 404）；访问令牌会过期，隔得久的收尾（恢复邮件设置、关渠道）先重新登录。
- CI 在 `.github/workflows/panel-newstack.yml` 里分两个 job，各起一次性 PG18 + Redis 服务容器，等两个 `/readyz` 都通再逐个跑脚本，跑完收 serve / worker 日志：
  - e2e job 依次跑 `auth_e2e.sh`、`password_reset_e2e.sh`、`portal_staff_e2e.sh`、`e2e.sh`、`epay_e2e.sh`、`admin_e2e.sh`、`support_e2e.sh`、`risk_e2e.sh`，最后跑 `invariants.sql`（单事务、末尾 ROLLBACK，库里已有前面脚本留下的数据）；一个失败不停，汇总后非零退出；
  - node-e2e 先跑 `perfseed_e2e.sh`（造数工具 `tools/perfseed` 小规模走一遍 infra → nodesim → activate → users 并核对；它要求库里还没有订单，必须排第一），再跑 `node_smoke_e2e.sh`（`pdnd/release/nodesim` 模拟节点）、`expiry_e2e.sh`、`node_kick_e2e.sh`（真 pandora-native 二进制）、`node_multi_e2e.sh`（一个服务器两台真 pandora-native：加机器不踢第一台、硬杀重连回同一实例、失联只离线一台、单台吊销；失联等待约 90 秒）。
  - 新增脚本要加进对应 job 的 `for s in …` 列表，并在 job 的 env 里给它的一次性库确认变量。
- 会建用户、留审计或账本的脚本，开头必须要求一次性库确认（如 `AUTH_E2E_DISPOSABLE=YES_DELETE_FIXTURES`），并核对 `current_database()` 带独立的 test / e2e 段，否则直接退出（照 `auth_e2e.sh`）。
- 查库一律经 `$PSQL`：CI 里是包一层 `psql "$PANDORA_DATABASE_URL"` 的脚本，缺省值 `/opt/pandora/deploy/psql.sh` 对应直装布局。不要在脚本里写死连接串。
- 管理员由 job 用 `pandora admin create --password-stdin` 建，口令经 `ADMIN_EMAIL` / `ADMIN_PASS` 环境变量交给脚本；脚本不打印口令，不放进命令行参数。
- 来源 IP 用 `X-Real-IP` 扮演：引擎只信这个头（CI 里没有 nginx）。
- 注册第 1 步的 IP 限额是后台设置 `signup.ip_limit_*`（缺省每 IP 每分钟 10 次），不受 job env 的 `PANDORA_RATELIMIT_*` 影响：凡是注册账号的脚本，在一次性库守卫（含库名核对）之后调 `tests/lib/signup.sh` 的 `relax_signup_ip_limit`，经后台接口关掉（`risk_e2e.sh` 是 Python，直接调同一个接口）。新脚本照做。
- 结果用 `[ OK ]` / `[FAIL]` 计数，最后有 FAIL 就非零退出。错误信封里比对码与文案时去掉每次不同的 `request_id`（`auth_e2e.sh` 的 `errsig`）。
- 测试数据只用虚构值（仓库公开）。
- `panel/tests/money_paths/refund_click.sh` + `refund_click.mjs`（11-10）：「渠道已退款」的浏览器真实路径，分 prepare（真接口造一笔 excess_capture 挂账，浏览器参数写进同目录被忽略的 `.state.json`）→ ego-browser 在后台页面真点 → verify（库里核对案、冲销、审计、余额、账本）。要浏览器，**不进 CI**；确认变量 `MONEY_PATHS_DISPOSABLE`。跑法见 `docs/money-paths-manual-check.md` 开头。同一批的 Go 全栈用例在 `internal/app/money_paths_*_pg_test.go`（夹具 `stack_pg_test.go` 的 `newStack`：真 PG + miniredis + `buildServices` + 两个真引擎；迟到款按关单是否超过 1 分钟分两路：`TestLatePaymentRealPath` 把 `cancelled_at` 推早 2 分钟只转余额，`TestLateRepurchaseRealPath` 1 分钟内自动重买、余额付清不计佣，`TestLateNoRepurchaseRealPath` 1 分钟内但后台改价 / 停售不重买）。
