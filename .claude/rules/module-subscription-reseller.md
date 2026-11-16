---
paths:
  - "panel/internal/module/subscription/service/reseller*"
  - "panel/internal/module/subscription/repo/reseller*"
---

# 订阅模块：分销订阅细则

- 待激活口径与「零售路径看不见」两条在 `module-subscription.md`「分销订阅」，每次都加载；这里是其余细则。
- **第一次使用激活**（`service/reseller.go` 的 `activateOnFirstUse`，在 `Pull` 里）：认证生效、待激活、且 `countsAsFirstUse(ua, family)`（认得出的订阅客户端都算；认不出的里浏览器 `Mozilla/` 与链接预览机器人 `linkPreviewBots` 不算，curl 之类算）时，锁行复核，订阅与全部配额行周期整体平移 `now − 占位起点`（不按套餐重算：待激活期间续过的仍是完整几期），清标记，写 `first_use` 事件（payload `shift_seconds`），`notifyRoster`；并发的第一次拉取后到的看到已激活就什么都不做。导入页打开不算第一次使用、不激活（见下一条「不露站点」）。
- **不露站点**：配置名 `profileNameOf` → 分销商品牌名（端口 `ResellerBrands`，reseller 模块实现，在 `MissingPorts` 里），没设用套餐名、再没有用「订阅」，绝不带站点名，备注名（分销商自己记的客户单号）也不给客户看；过期不带 `Profile-Web-Page-Url`；导入页（11-14 起有，用户「批量生成的链接打不开」）走 `resellerImportPage`：标题与配置名同拉取（品牌名 → 套餐名），不显示备注、没有续费入口、`SiteURL` 留空，链接只取分销专用组（没配就 `ErrPullDenied`），待激活写「第一次在 App 里更新后开始计时」（`Pending`）；守卫 `reseller_leak_pg_test.go` 的 `checkImport`；托管配置的订阅链接 `subscribeURLFor(ex, reseller=true, …)` 只用分销专用组，没有就空串（渲染层去掉那几行），绝不回落主域名；后台换分销订阅的链接不通知分销商。
- **分销专用的订阅域名组**（`subscription_domain_groups.is_reseller`，00148）：最多一个（部分唯一索引）、不能是缺省组（CHECK）、不能分给用户组（`normalizeDomainGroups` 校验）；`domainSet` 不把它放进 `byUserGroup` / 缺省，零售用户永远选不到它；`groupForSub(reseller, ug)`、`resellerGroup()`。拉取加分信号按 `groupForSub` 判。没配时 `ResellerReady` 回 `ErrResellerDomainMissing`（409），分销中心不许开。
- 分销中心的读与换链接（`service/reseller_reads.go`、`repo/reseller.go`）：列表先在 `subscriptions_reseller_user_idx` 上取一页再 LATERAL 连凭据与配额（sql-performance 规则）；状态 pending / live / expired / ended；链接取分销组基础权重最高的域名（卖出去的链接要稳定）；按链接认订阅只按令牌哈希、只认本人分销订阅当前有效的凭据。销毁 `ResellerDestroy`（审计 `subscription.destroyed_by_reseller`，凭据原因 `reseller_destroyed`），钱由 order 在同一事务里退。
- 守卫：`reseller_pg_test.go`（待激活压 40 天仍生效、不进名单、不被到期扫描、浏览器与预览机器人不激活、导入页 404、激活平移、品牌名、ByUser 看不见、零售续费 not found、待激活续费接占位期末）、`reseller_reads_pg_test.go`、`reseller_test.go`；11-13 变异 9 条全红。

> 从 `module-subscription.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-subscription.md`。
