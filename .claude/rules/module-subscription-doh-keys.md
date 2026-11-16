---
paths:
  - "panel/internal/module/subscription/service/doh_keys*"
---

# 订阅 DoH：站点级 DoH 密钥

- **站点级 DoH 密钥**（2026-11-11，用户定「绑定机场而不是和用户扯关系」「借出去」）：订阅令牌的 DoH 只答该订阅可下发线路的伪装域名，新增线路（如单独做成节点的入口机）不在套餐的权限组里就解析不到，且凭据被吊销或过期整条就断；密钥通道不看订阅、套餐、权限组。
  - 令牌 `pdk-` + `base64.RawURLEncoding(32 随机字节)`，只存 sha256（表 `subscription_doh_keys`，迁移 00137：标签 1–40 字且唯一、`key_hash` 唯一、`key_hint` 末 4 位、`limit_per_hour` 1–1000000 缺省 20000、状态 active/revoked 与 `revoked_at` 互相约束、`last_used_at`），明文只在创建响应里出现一次。链接形状与订阅 DoH 相同（`<DoH 对外地址>/<订阅前缀>/<密钥>/dns-query`，备用前缀也拼一份），所以前缀仍要对（`matchPrefix`），路由、限流（`sub_doh_ip`、`sub_doh_net`）、防御中心、伪装 404 都沿用。
  - `ResolveDoH` 按 `strings.HasPrefix(token, "pdk-")` 分流到 `resolveKeyDoH`（`service/doh_keys.go`）：前缀不对、密钥不存在、已吊销一律 `ErrPullDenied`（伪装 404）；答案取伪装域名表**全表**（A 与 AAAA，`answerCover`），每把密钥各自 `sub_doh_key` 限额（按密钥 id，超限 429）；`last_used_at` 至多每 5 分钟写一次，写失败不影响回答。订阅令牌通道不动。
  - 管理（后台订阅下发页「DoH 密钥」卡）：`GET /v1/doh-keys`、`POST /v1/doh-keys`（201，带一次性 `token`、`url`、`backups`；没配 `doh_base_url` 时 `url` 为空串）、`PATCH /v1/doh-keys/:id`（只改备注与上限，标签不改，已吊销 409）、`POST /v1/doh-keys/:id/revoke`（204，立即生效，重复吊销不报错）。路由只挂 `k.RequireAuth`，不挂幂等（重名由库唯一约束回 409，改限额与吊销同值重发结果一样），没有权限码。审计 `subscription.doh_key_created|updated|revoked`，资源类型 `subscription_doh_key`。
  - 取舍：密钥只能问伪装域名（入口地址本来就写在每份订阅里），拿不到订阅内容与节点名单；借给别人的密钥用标签区分、各自限额，泄露就吊销那一把。
  - 测试：`service/doh_keys_pg_test.go`（`TestDoHKeyLifecycleAndAnswers`：全表 A 与 AAAA、错前缀与错密钥、订阅通道不受影响、改限额与备注、吊销后即 404；`TestDoHKeyDuplicateLabel`；`TestDoHKeyAdminOnly`）。

> 从 `module-subscription-doh.md` 拆出，按路径单独加载，文字未改。
