---
paths:
  - "pdnd/kernel/*interop*"
  - "pdnd/kernel/h2_transport*"
  - "pdnd/kernel/vmess_xray_client_test*"
---

# NativeCore 数据面：互操作测试门

- 三个构建标签都不进默认套件：`interop`（外部 Xray 的 xhttp/mkcp、sing-anytls 客户端）、`interop_mihomo`（需 `MIHOMO_BIN` 与 `MIHOMO_SHA256`）、`interop_external`（sing-box / Juicity / Naive，各需钉住哈希的外部二进制，`*_BIN` + `*_SHA256`）。
- CI 只以非 race 方式跑 `interop` 里的 Xray（XHTTP、VMess、REALITY+Vision）与 AnyTLS 两组：外部客户端自带数据竞争，Xray 在 -race 下还会崩在自己的 checkptr 上，不能进 race 套件（原因见 `anytls_client_interop_test.go` 文件头）。新加 Xray interop 测试要同步 `pandora-native.yml` 的 `-run` 正则（AnyTLS 那组现在含 `TestAnyTLSRealityNativeClient`：sing-anytls 客户端经 Xray REALITY 客户端连原生 AnyTLS）。
- h2 传输（`h2_transport.go`）没有 Xray 对照：钉住的 Xray v1.260327.0 已删掉 `http` 传输。第三方真连靠 `interop_mihomo` 里的 `vless-h2-tls` / `vmess-h2-tls` / `vless-reality-h2` 三行和订阅 E2E 的 sing-box；默认套件里 `h2_transport_test.go` 用标准库 h2 客户端覆盖握手、双向回声、陌生人 404、远端地址与读超时。mihomo 的 trojan 出站不认 h2、anytls 出站不认 REALITY（官方 v1.19.32 实测），所以这两个组合没有 mihomo 用例。

> 从 `pdnd-kernel.md` 拆出，按路径单独加载，文字未改。
