---
paths:
  - "panel/internal/module/identity/service/device_probe*"
  - "panel/internal/module/identity/service/rings*"
  - "panel/internal/module/identity/service/ops_risk*"
  - "panel/internal/module/identity/service/ops_overseas*"
  - "panel/internal/module/identity/handler/rings*"
  - "panel/internal/module/identity/handler/overseas*"
  - "panel/internal/module/identity/repo/device_probes*"
---

# 后台风控：共用出口聚类、境外注册观察、设备特征与关联团伙

## 风控聚类：共用出口排除（V-80，2026-11-05，借鉴订阅网关的查内鬼功能）
- 每个同源 IP 聚类多带 `registered`（在这个来源 IP 上注册 `user.registered` 的账号数，审计保留期内；`audit/repo/ops.go` 的 `Clusters` 在聚合里用相关子查询取，走 `(ip_hash, occurred_at)` 索引）。注册数达到 `auditsvc.SharedEgressRegistrations`（20）的是**共用出口**（CDN、公司、移动网络出口）：`clusterRisk` 一律 low、响应 `shared_egress` 为真、排在列表最后（SQL 的 ORDER BY 第一键），免得它们占满 50 个名额把真正的批量注册（3–19 个）挤出去；前端标「共用出口 · 注册 N 个」，3 个以上标「同 IP 注册 N 个」。
- 风险档新口径：账号数 ≥5 → high；账号数 ≥3 **或机房出口** → mid（以前机房出口直接判 high，机房本身不等于批量注册）；2 个 → low。用户画像里每个 IP 的 Risk 同一口径（`ActivityIP.Registered`）。
- 阈值 20 是订阅网关按它的线上观察定的，上线后用 Pandora 自己的数据再校准（常量，没进设置）。
- 用户画像带注册地（`registered_geo`）与「境外注册」线索（`registered_overseas`：注册 IP 国家不是中国、香港、澳门；查不到归属地不算）。只是观察线索，开 VPN 注册很常见，所以不改风险等级、不自动处置（2026-11-05 定的规则）。
- 境外注册观察 `GET /v1/risk/overseas?window=7d|30d|90d`（缺省 30d，2026-11-10 第 3 批，`service/ops_overseas.go`、`handler/overseas.go`）：读 audit 的 `Registrations`（窗口内 `user.registered`，最多 `RegistrationScanMax` 20000 条，带同 IP 注册账号数），按 `registeredPlace` 同一口径判境外；同一注册 IP 注册数达到 `SharedEgressRegistrations`（20）的是共用出口，不计入、只给 `shared_skipped`；查不到归属地的计 `unknown`；境外账号批量补邮箱、状态与当前订阅主流量行已用（`OpsSubscriptions.TrafficUsed`），已用 ≥ 1 GiB 为「已转正」；按国家汇总，名单最多 500 个（新的在前）。只读，不写审计（同访问日志）。纯函数 `overseasPick` / `overseasCountries` 有单测。

## 设备特征与关联团伙（2026-11-10 第 3 批 d，迁移 00128，用户选「加采设备特征」）
- 表 `user_device_probes`（属主 identity）：主键（user_id, device, ip_hash），device 是「平台|屏幕|核数|时区」（`service/device_probe.go` 的 `deviceKey` 校验并拼，≤128 字），来源 IP 只存 HMAC（`InfoHMACIP`，与 `audit_events.ip_hash` 同口径）与封存密文（AAD `user_device_probes.ip`），first_at / last_at / hits。每个用户最多 50 组（`deviceProbesPerUser`），满了只更新已有的。保留 90 天（`DeviceProbeRetentionDays`，`retention:identity` 按 last_at 分批删）；彻底删除用户时 `PurgeUser` 在同一事务里删（不经库函数 `purge_user_data`，审计计数键 `purged_device_probes`）。
- 上报 `POST /v1/me/device`（门户，登录即可，按账号每小时 10 次，`handler/rings.go` 的 `deviceLimit`）：body `{platform, screen, cores, timezone}`（多余字段 400），不合规的字段 422 标到对应键，四项全空 422；成功 204；ctx 里没有来源 IP 时不记。用户端各外框挂上时报一次（`portal/device-probe.ts`）。
- 关联团伙 `GET /v1/risk/rings`（后台，登录即可，只读不写审计，`service/rings.go`）：近 90 天，连线两种——同注册 IP（audit `Registrations`）、同设备同 IP（设备特征，按 ip_hash 连）；同一 IP 上注册或出现过 `SharedEgressRegistrations`（20）个以上账号是共用出口，不连线、计 `shared_skipped`；并查集合并（可传递），人多的在前，最多 100 伙、每伙列 40 人（`size` 照实）；成员补邮箱、状态、注册时间（注册审计的时间，没有就用账号建立时间）。纯函数 `ringGroups` / `ringsOf` 有单测（`rings_test.go`），真库 `rings_pg_test.go`。设备特征很粗、可伪造，所以只在「同设备 + 同 IP」时连；只作线索，不改风险等级、不自动处置。

> 从 `module-identity-ops.md` 拆出，按路径单独加载，文字未改。
