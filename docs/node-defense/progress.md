# 节点防御体系进度

仅追加。每个特性完成时写：做了什么、怎么验证（命令与结果）、遗留风险、下一个特性、提交号。

## 2026-10-30 计划建立
- 写了 RESEARCH.md（结论 GO）、DESIGN.md、features.json（37 项，P0-P8）。
- 运行检查的命令：pdnd `go test ./... -race -short`（kernel 约 200 秒，其中 `TestShadowsocksUDPDomainResolve` 有既有的偶发竞争，见 DEV-LEDGER V-15）；面板 node 与 identity 模块测试；真客户端门禁见 subscription-e2e 与 livecheck。
- 已完成并上线的前置：来源守卫 b4c5f463（香港、日本节点），属于 DEF-102 的起点，尚未按 DEF-102 的验收重新验证，所以 `passes` 仍是 false。
- 下一个：DEF-001 / DEF-002（P0），然后 DEF-003、DEF-101。
