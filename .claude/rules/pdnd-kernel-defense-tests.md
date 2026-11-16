---
paths:
  - "pdnd/kernel/defense_adversarial*"
  - "pdnd/kernel/defense_chaos*"
  - "pdnd/kernel/defense_helpers*"
  - "pdnd/kernel/defense_invariant*"
---

# NativeCore 节点侧防御：对抗与混沌套件

## 对抗与混沌套件（DEF-801 / DEF-802，`kernel/defense_adversarial_test.go`、`defense_chaos_test.go`）
- 对抗套件把设计 §7 的六种扫描行为经**真实入站**重放，断言只有两件事：来源被处置到哪一级（`levelOfSource`）、耗时量级（3 秒上界）。新增协议或改接入点时，在 `defense_adversarial_test.go` 里补一条对应的真实入站用例；不要用直接灌信号代替（`TestAdversarialMultiPortSweep` 是唯一例外，它走的是生产同一条失败漏斗）。每条攻击性用例都要有对照面：`TestAdversarialRealClientFromNoisyRangeStaysClean` 守「不抓错」，`TestAdversarialSharedNATProtectsRealUser` 守「`markGood` 不能被拿掉」——后者是取舍的钉子，改 NAT 相关逻辑前先看它。
- 混沌套件的统一手法：先造故障，再让真实客户端走一次完整往返（TLS + Trojan 认证 + 双向字节）。注入故障时只能用**配置、文件、时钟、内存上限**这几类手段，不要去换全局引擎（见下条）。空规则包是合法的「只同步 key」，不是坏包，别往坏包表里加。
- **测试夹具的全局引擎约束**：`withDefense` / `newTestGuard` 会换掉进程级 `defaultSourceGuard`，`newFWHarness().setCfg` 也走这条路；而生产入站 goroutine 直接读这个全局（`inbound_tls.go` 的 `withHandshakeDeadline`）。所以**入站一旦开始接客，就不得再调 `withDefense` / `setCfg`**——`-race` 会报「测试换全局 vs 入站读全局」。需要在同一用例里同时要防火墙桥接和防御层时，用 `newTestGuard(t, mutate)` 一次装好（`chaosEnforce` 里带 `KernelFW`），桥接读的就是这份配置。
- 读来源条目必须持分片锁：`entryOf` 只适合「确认条目存在」，拿到指针后在锁外读任何字段（`levelOf`、`hs`、`score`）都会与 `signal()` 竞争。用 `levelOfSource` / `handshakesOf` / `scoreOf` 这类持锁辅助。
- `mutate-guard.sh` 的 `runp8` 跑 `TestAdversarial|TestChaos` 全量（不加 `-short`）；改这两个套件或改引擎的处置路径后，整个脚本（现在 39 个变异体）必须零 SURVIVED。变异体被杀死不算完——若某个变异体暴露的是**断言缺口**（测试本不该通过却通过），先补断言再算通过。

> 从 `pdnd-kernel-defense.md` 拆出，按路径单独加载，文字未改。
