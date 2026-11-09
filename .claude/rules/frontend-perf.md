---
paths:
  - "panel/frontend/tests/perf/**"
---

# 前端冷启动测速（tests/perf）

前端首屏 / 冷启动的改动（预取、分包、首帧前脚本、`React.lazy`、字体、nginx 对静态文件的处理）要带「改前改后」的数，用这里的两个脚本量；后端热路径仍走 `panel/tests/perf/gate/`（perf-gate skill）。两个脚本都由 node 直接跑（Node 22.18+ 直接执行 `.ts`），在 `panel/frontend` 目录下，已登记进 `knip.jsonc` 的 `entry`。

## 用什么量

- `cold-start.ts`：无头 Chromium（Playwright），登录态下反复冷启动（关缓存）或热启动每个页面，量「数据到齐」（最后一个业务接口的 `responseEnd`，不含事件流）、FCP、LCP、传输量，中位数加逐轮。**不要用 ego 浏览器量 LCP**：窗口被遮挡时它每秒只画约 3 帧，LCP 偏大，曾误判成「渲染慢」；脚本会量帧率，低于 30 的轮次整行标注。
- `mock-serve.ts`：本机假后端 A/B。入口页与 `/assets/*` 用构建产物，延迟固定（`ASSET_DELAY` 缺省 150 ms、`API_DELAY` 缺省 330 ms），HTTP/2，`/v1` 交给 `dev/mock-api.ts`；改前改后只差前端产物，没有线上网络的噪声。HTTP/1.1 的 6 连接上限会扭曲并发加载，所以必须 h2。证书现生成，本机要有 `openssl`。

## 本机 A/B（先做这个）

```bash
# 改前、改后各构建一份（基线用 git worktree 或 stash 出来的提交）
npx vite build --mode portal --outDir /tmp/ab-a/portal --emptyOutDir   # admin 同理
APP=portal DIST=/tmp/ab-a/portal PORT=8611 node tests/perf/mock-serve.ts &
APP=admin  DIST=/tmp/ab-a/admin  PORT=8612 node tests/perf/mock-serve.ts &
PERF_MOCK=1 PERF_INSECURE=1 PERF_PORTAL_URL=https://localhost:8611/ PERF_ADMIN_URL=https://localhost:8612/ \
  PERF_TPUT=3000000 PERF_RUNS=5 node tests/perf/cold-start.ts
```

换成改后的产物（另一个目录）再各起一次，两次输出对比。`PERF_TPUT`（字节/秒）与 `PERF_LAT`（毫秒）模拟带宽与延迟；`CHROME=<可执行文件>` 指定浏览器，缺省用 Playwright 自带的（`npx playwright install --only-shell chromium`）。完整的环境变量清单在 `cold-start.ts` 文件头。

## 量线上（只在要核实线上效果时）

入口地址与凭据文件走环境变量（`PERF_PORTAL_URL`、`PERF_ADMIN_URL`、`PERF_PORTAL_CRED`、`PERF_ADMIN_CRED`，凭据文件两行：邮箱、口令，0600）。后台地址带高熵前缀，脚本输出与报错里都不出现它（报错会打码）；仓库里不写任何真实域名、前缀、凭据。

- **轮与轮之间隔 25 秒以上**（`PERF_GAP_MS=25000`）：后台前缀下接口与静态文件曾共用每分钟 300 次、突发 60 的限速，一次冷启动连空闲预取约 90 个请求，连着测会吃 429，分包重下，看起来像回退（2026-11-09 踩过；静态文件已单独放开，接口限速仍在）。吃到 429 的轮次会被剔出中位数并标注。
- 线上往返会随时段波动（经本机代理 0.30–0.46 s，同一份代码能测出 1.1–2.2 s）：改前改后同时段、多轮取中位数，单轮不下结论，没量噪声的写「未验证」。
- 设目标就用 `PERF_TARGET_PORTAL_MS` / `PERF_TARGET_ADMIN_MS`（超了退出码 1），达标就停，不无限再压一轮。

## 看不出瓶颈时

`PERF_WATERFALL=1` 每页打印最后一轮的资源瀑布（`文件名[传输 KB]@开始-结束 ms`）：看分包到齐到接口发出之间有没有空等（`React.lazy` 挂起会有约 300 ms 骨架节流）、哪个文件拖慢。首屏 JS 超 `firstScreenBudget` 时，用 `vite build --sourcemap` 按模块算字节找登录前被拉进主包的无关代码，不要直接调高预算（见 frontend-shells.md）。
