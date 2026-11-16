---
paths:
  - "pdnd/panel/enroll*"
  - "pdnd/panel/identity*"
---

# 节点端：接入与身份

- `pandora-native enroll --panel <host:port> --ca-sha256 sha256:<hex> --token-file <文件>`（或 `--token-stdin`）；
  不接受命令行明文令牌。CA 指纹是 `sha256:` + 小写 hex(SHA-256(CA 证书 SPKI DER))。
- 接入时 TLS 只信指纹匹配的那张 CA（`verifyPinnedChain`：链里找 IsCA 且指纹相等的证书，再只用它验叶子的主机名与 serverAuth）；
  不过就中止握手，令牌不发出（`TestEnrollRejectsWrongFingerprint`、`TestEnrollRejectsWrongHost`）。
- 私钥本地生成（P-256），不出机器。接入日志 `enroll.json`（request_id + 私钥 + 令牌哈希）在发请求之前落盘，
  崩溃或回包丢失后同令牌重跑沿用同一 request_id（`TestEnrollRetryReusesRequestID`）。
- 身份目录（缺省 `/var/lib/pandora-native/identity/`）：`ca.pem cert.pem key.pem server_id`，文件 0600、目录 0700。
  整套替换走 `next/` + `ready` 标记再逐个 rename（`stageAndPromote`），`LoadIdentity` 先补完或丢弃半截的 `next/`。
  不要另开写这几个文件的路径。目录须属运行用户（systemd 的 StateDirectory 会把 `/var/lib/pandora-native` 整个改给 `pandora`）。
- 证书剩余不到 10 天在会话里续期（RenewRequest → Certificate）：新私钥在内存里等证书到了再一起落盘；
  每条新流新建 ClientConn，下一条流就用新证书。

> 从 `pdnd-node-panel.md` 拆出，按路径单独加载，文字未改。
