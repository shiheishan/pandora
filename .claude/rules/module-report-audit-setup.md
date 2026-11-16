---
paths:
  - "panel/internal/module/report/service/setup*"
---

# report：上线清单

## 上线清单（2026-11-02）

- `GET /v1/dashboard/setup`（`report/service/setup.go` 的 `SetupChecklist`，handler `setup`）：把「还没配好」的配置列出来。十项分三档：必做（支付渠道、在售套餐、节点）、建议（邮件、订阅域名、数据库备份）、可选（站点名、主域名、Telegram、注册人机验证；主域名没填会回落配置的 public_base_url，不影响使用；站点名留着默认 Pandora 也能运营，用户 11-02 定不改）；`done` 与 `total` 只数必做与建议。数据全部经属主 service 的只读读取：settings 的 `Site` / `MailConfigured` / `Telegram` / `SignupCaptchaProvider`、payment 的 `ListProviders`、catalog 的 `ListPlans`（`Deps.Plans`）、subscription 的 `AdminDomainConfig`、node 的 `ReportNodeCounts`，备份读 `probeBackup`；report 不读别人的表。
- 单项读失败只把这一项标 `unknown`，不让整份清单失败（`TestSetupChecklistOneFailureDoesNotSinkTheList`）。备份目录配了但面板读不到也是 `unknown`，不是 `todo`：沙箱读不到不代表备份没跑（`TestSetupChecklistUnreadableBackupDirIsNotReportedAsMissing`）。
- 站点名「没改」的判据是等于缺省 `Pandora`；这个常量在 settings 里未导出，report 的 `setup.go` 里留了同值的 `defaultSiteName`，settings 改缺省时要同改。
- `module` / `tab` 与前端 `admin/modules.ts` 的登记同口径（11-10 起：支付渠道 `payment/providers`、节点 `servers`、订阅域名 `subscription`、注册人机验证 `users/signup`、上线清单自己在 `system/setup`），前端 `itemPath` 对不认识的模块不画链接。
- 加一项检查：在 `SetupChecklist` 里按现有写法加一段（要新端口就加进对应的 Deps 接口与 `fakePorts`），`module`/`tab` 写后台页面地址（前端 `modulePath`），同步前端 `dev/mock/admin/dash.ts` 的假数据与 `screens/setup` 的说明。前端页面在 `screens/setup/`，仪表盘顶部的提示在 `screens/dash/SetupHint.tsx`。

> 从 `module-report-audit.md` 拆出，按路径单独加载，文字未改。
