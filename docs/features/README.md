# 功能目录

> 记「产品现在有什么」，一个功能一行：功能、需求日期、状态、依据（提交或迁移）。过程写账本 `DEV-LEDGER.md`，口径写 `docs/decisions.md`，线上版本看 `STATUS.md`。
> 状态只用这几种：**已上线**、**已合入**（在 main，没发）、**分支**（没合 main）、**计划**、**已下架**、**定了下架**（用户定了，代码还在）。
> 第一版（2026-11-12）只收 11-04 以后的功能和各板块的主干；更早的功能补录时按同样格式加行。依据按提交标题比对线上提交 `bb82ac98d` 得出，标「据账本」的没有复核。
> 新功能合进 main 时把状态改成「已合入」，上线后改成「已上线」并写版本。

| 板块 | 文件 | 后端模块 | 后台入口 |
|---|---|---|---|
| A 账号 | [A-account.md](A-account.md) | identity、auth | 用户 |
| B 商品 | [B-catalog.md](B-catalog.md) | catalog、promo、giftcard；独立节点商品在 `catalog/service/node_product*`，门户列表与下单在 `order/service/node_shop.go` | 套餐、优惠 |
| C 交易与钱 | [C-money.md](C-money.md) | order、payment、ledger、commission | 订单、支付 |
| D 订阅与下发 | [D-subscription.md](D-subscription.md) | subscription（含独立节点授权，2026-11-12 由 node 迁来） | 订阅下发 |
| E 节点与机群 | [E-nodes.md](E-nodes.md) | node | 节点、服务器 |
| F 用量 | [F-usage.md](F-usage.md) | node（traffic、online、heartbeat） | 仪表盘、用户详情 |
| G 安全 | [G-security.md](G-security.md) | guard、node/service/defense*、access、audit | 安全（4 页） |
| H 触达与内容 | [H-reach.md](H-reach.md) | notify、support、content、appearance、plugin（Webhook） | 工单、公告、设置 |
| I 平台 | [I-platform.md](I-platform.md) | settings、report、idempotency、realtime | 设置、系统状态 |
| J 节点端 | [J-pdnd.md](J-pdnd.md) | pdnd（独立 module） | — |
