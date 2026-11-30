---
paths:
  - "pdnd/node/config_*"
---

# 节点端：只换分流不重建入站

- `pdnd/node/config_apply.go` 的 `applyConfigOnce`：节点已在服务、节点类型没变、新旧配置去掉分流键（`outbounds`、`routes`、`final`、`chain`、`rule_sets`，即 `routingKeys`）后规范序列化相同（`routingOnlyChange`）→ 只调内核 `SetRouting` 热换分流，不重建入站（在线连接不断、用户表不动、不重装名单）。`Core` 接口的 `SetRouting`：`ScopedCore` 加前缀转给内核，整份 `Build` 校验通过才换，被拒时旧分流原样保留。其余任何键变了（端口、协议参数、证书、限速等）仍整代重建。
- 分流被拒走原有的坏版本台账（旧配置继续服务、按退避重试，重试不会重建入站）。守卫：`node/config_routing_hot_test.go`。

> 从 `module-node.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-node.md`。
