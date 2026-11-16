---
paths:
  - "panel/deploy/nginx-pandora.conf"
  - "panel/deploy/render-nginx*"
  - "panel/deploy/update-cloudflare-realip*"
---

# 部署脚本：边缘 nginx 与真实 IP

- Cloudflare 真实 IP 信任表路径 `/etc/pandora/cloudflare-realip.conf` 在 `nginx-pandora.conf`、`render-nginx.sh`、`update-cloudflare-realip.sh` 保持一致；渲染器仅在文件缺失时创建默认不信任配置，绝不覆盖已有文件。守卫：`cloudflare-realip_mock_test.sh`。

- 边缘 nginx 规约：
  - 仅反向代理 HTTP 流量（门户 9000、管理后台 9001）。节点端通过 gRPC 端口 9443 与 WebSocket / HTTPS 备用通道 9444 直连面板（mTLS 认证），不穿过 nginx，nginx 中不得包含节点路由（`install-lib.sh` 的防火墙放行 80、443、9443、9444；经 CDN 的 WebSocket 路径以后另加 location 时再议）。
  - 请求体上限：server 级 `client_max_body_size 2m`；只有工单图片上传放宽到 12m（面板收原文 10 MB 加 multipart 余量，超了回 413 信封）：门户两个路径（`POST /v1/support/attachments`、`POST /v1/support/tickets/<uuid>/attachments`）一条 server 级正则 location；后台客服上传 `POST /<后台前缀>/v1/tickets/<uuid>/attachments` 一条正则 location **嵌在后台的 `^~` 块里**（外层 `^~` 命中后 nginx 不再看 server 级正则；`rewrite`、`proxy_pass` 不继承进嵌套 location，要写全）。两条都只放 POST，正则带 `{36}` 必须整体加双引号，否则 nginx -t 报错。改了模板的上线要重新渲染并 reload nginx（发布流程做）。守卫：`render-nginx_test.sh`（12m 恰好两次、后台那条在 `^~` 块内且带 rewrite 与后台上游、server 级 2m 还在）。
  - 站点 80 端口非面板域名请求直接返回 444；面板域名 80 端口除 `/.well-known/acme-challenge/` 外全量返回 308 重定向至 HTTPS。
  - 本机回环入口 `127.0.0.1:9080` 供安装及运维脚本进行本地健康校验。
  - 限速区分设：`pandora_auth`、`pandora_api`、`pandora_adm_auth`、`pandora_adm`、`pandora_refresh`、`pandora_conn`；主 443 server 与订阅域名的 443 里 `limit_req_status` / `limit_conn_status` 是 429（与面板的 `rate_limited` 同码）。守卫：`render-nginx_test.sh`。
  - JSON 错误页：http 级 `map $uri $pandora_api`（`/v1/…` 与 `/<后台前缀>/v1/…` 为 1），主 443 server 的 `error_page 413 429 502 504` 各指向命名 location `@pandora_<码>`（nginx 自己不产生 503，面板的 503 原样透传，不登记）：API 路径回与面板同形的信封（413 `payload_too_large`、429 `rate_limited`、502 `service_unavailable`、504 `timeout`；中文写成 `\uXXXX`；`types { }` 后 `default_type application/json`，不受 URI 扩展名影响；带 `Cache-Control: no-store`、`nosniff`；不带后台 location 的 X-Frame-Options / Referrer-Policy，JSON 正文不需要），别的路径 `return <码>;` 回 nginx 默认页。信封里的 `request_id` 是 nginx 的 `$request_id`（访问日志同值），不是面板的 X-Request-ID。不开 `proxy_intercept_errors`：面板自己回的错误原样透传。码表改了要同步这里与前端 `core/api.ts`。订阅域名的 server 块不带 JSON 错误页。守卫：`render-nginx_test.sh`（逐个校验 JSON 正文）；真 nginx 上的行为由 `nginx-error-pages_real_test.sh` 实测（`panel-deploy.yml` 的 `deploy-nginx-error-pages`：apt 装 nginx、渲染正式模板、面板不起，门户与后台 API 经 9080 与 443 回 502 信封，核正文、Content-Type、no-store、nosniff，非 API 路径回默认 502 页；另验带扩展名的 API 路径仍是 JSON、413 / 429 信封、边缘 `/readyz` `/healthz` 403、80 上面板域名 308 与未知 Host 444、缺省信任表不采信客户端自填的 X-Real-IP / CF-Connecting-IP；要 root，本机不跑；装 nginx 那步也先判 `GITHUB_ACTIONS`，检查机回放不装包）。
  - 订阅域名：`deploy.env` 可选键 `PANDORA_SUB_DOMAINS`（逗号分隔，最多 50 个，须是 DNS 域名、不能等于面板域名、不能重复），由 `render-nginx.sh` 内的 heredoc 给每个域名追加一个 80（ACME + 308）与一个 443（只放行 `= /v1/sub-probe`（门户探测，GET/HEAD）、订阅拉取正则 `^/[0-9a-f]{12}/[A-Za-z0-9_-]{16,}(\.[a-z]{2,4})?$` 私有 DoH 正则（同一形状加 `/dns-query`，只放 GET、POST）与导入页点击上报正则（同一形状加 `/e`，只放 POST、正文 128 字节），其余 404；不含后台前缀；探测页、票据、上报只走门户主域名）。证书自备在 `/etc/pandora/tls/sub/<域名>/{fullchain,privkey}.pem`，缺证书只渲染 80 并在 stderr 告警；`PANDORA_SUB_TLS_DIR` 只给测试换目录。不写或留空时输出与原来逐字节相同。订阅拉取路径形状改了要同步这里的正则与 subscription 的前缀规则。守卫：`render-nginx_test.sh`。

> 从 `deploy-scripts.md` 拆出，按路径单独加载，文字未改。
