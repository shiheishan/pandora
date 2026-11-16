---
paths:
  - "pdnd/internal/tlsfp/**"
  - "pdnd/kernel/defense_fp*"
---

# NativeCore 节点侧防御：ClientHello 指纹

## ClientHello 指纹（DEF-601，`internal/tlsfp`、`kernel/defense_fp.go`）
- `internal/tlsfp` 是纯解析与哈希（无 I/O、无全局状态，输入不可信）：`ParseHandshake` 把 ClientHello 解成 `Hello`（记录层的 `ParseRecord` 自 1f64510f 起只在 `record_test.go` 里给测试向量用，生产里 REALITY 与标准库都直接给握手消息），`JA4()` 给 FoxIO 的 JA4（TCP/TLS：`a` 版本 + SNI + 套件数 + 扩展数 + ALPN 首尾，`b` 排序套件的 SHA-256 前 12 位，`c` 排序扩展（不含 SNI/ALPN）+ 原序签名算法的前 12 位；GREASE 一律忽略）。算法用 Chrome 公布的套件哈希 `8daaf6152771` 与完整指纹 `t13d1516h2_8daaf6152771_02713d6af862` 核对过。标准库的 TLS 入站拿不到原始字节，用 `FromClientHelloInfo` 还原，测试对每个客户端预设逐个核对它与原始字节解析结果一致。
- `Classify` 只认两类：`knownScanners`（nmap 7.94 真实探测向量里形状规则漏掉的 JA4，向量在 `testdata/*.hex`，由 `docs/node-defense/lab/capture-scanner-hello.sh` 在实验室抓取）和 `structural` 的两条形状规则（无 SNI 无 ALPN 且套件 ≥40 扩展 ≤3 的枚举；协商上限 ≤TLS 1.1 的无 SNI 无 ALPN hello）。**宁可漏掉，也不能把真实用户当成扫描器**：改规则或加指纹前，`TestClassifyNeverFlagsRealClients`（utls 的 Chrome/Firefox/Safari/iOS/Edge/360/QQ/Android/随机化预设各握手 25 次，带与不带 SNI）与 curl/openssl 向量必须仍然通过；表里每一项必须是形状规则漏掉的（测试守着）。masscan 不发 ClientHello（连上后等服务端说话），所以没有 TLS 指纹，靠内核层端口扫描判定。
- 接线：REALITY 在 `reality.Config.OnClientHello`（`handshake_server.go` 的 `readClientHello` 解出 hello 之后、版本协商之前，所以只会说 TLS ≤1.1 的探测也看得到；调用时持有镜像锁，回调不得 panic 或阻塞）；TLS 入站在 `withInboundWebALPN` 返回的配置里把 `withHelloObserver` 挂在 `GetConfigForClient` 前面（原有回调照常链式执行；trojan、vless、vmess、anytls 都经过它）。标准库在调用回调前就拒掉 SSLv3 的 hello，所以 TLS 入站看不到 SSLv3 探测（只留下 `tls_garbage`），REALITY 入站看得到。
- 命中发 `scanner_fp` 信号（场景编号 12，权重 15：单次不限制来源，第二次到 L2）。信号只进来源评分，不直接丢连接。防御总开关关闭时不解析也不计数；`fpInspected` 数被解析过的 hello（测试用，断言开关关着时为 0、开着时每个 hello 恰好一次）。观测里的 `recover` 是兜底，没法注入 panic，不在变异范围内。
- 变异检查 `docs/node-defense/mutate-fp.sh`（75 个：解析、JA4、分类、标准库适配、接线、面板评分与名称；面板侧的名字与常量对照用例在 `node/wire`）不得有 SURVIVED；等价变异体要换掉而不是留着。

> 从 `pdnd-kernel-defense.md` 拆出，按路径单独加载，文字未改。
