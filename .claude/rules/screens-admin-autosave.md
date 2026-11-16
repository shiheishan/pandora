---
paths:
  - "panel/frontend/src/admin/kit/*utosave*"
  - "panel/frontend/src/admin/screens/system/**"
---

# 后台页面通用约定：系统设置页签与改完即存

- 系统设置的页签（2026-11-03 起）：站点设置（`content/SiteTab.tsx`：站点名 / 时区 / 主域名 / 搜索收录、用户端首页、客户端下载）→ 主题与插槽（`content/ThemeTab.tsx`：主题、前端插槽）→ 通知渠道 → 邮件模板 → Webhook 钩子；默认落在站点设置。原来「主题与插槽」一页把站点设置、首页、下载、主题、插槽五类塞在一个长页里，页签名只对得上最后两块。上线清单里站点名、主域名两项链到 `/system/site`（Go 的 `setup.go` 与假后端 `dev/mock/admin/setup.ts`）；旧地址 `/system/theme` 照常打开主题页，`/content/theme` 仍由 `LEGACY_TABS` 改写到它。

- 简单设置「改完即存」（2026-11-04，用户定）：后台设置页的普通项不再要「保存」按钮——文本框失焦或按 Enter 存、Esc 还原，开关与下拉选中即存。用 kit 的 `useAutoSave({ saved, build, send, fail })`（核心是框架无关的 `kit/autosave.ts` 的 `AutoSaver`，配单测）：`build(候选表单, 已保存表单)` 复用页面原有的请求体构造函数，只提交真正改了的键，本地校验不过只在字段下标错、不发请求，没改动返回 null；`text(key, errorKey?)` / `toggle(key)`（ui 的 Switch）/ `row(key)`（kit 的 SettingRow）/ `pick(key)`（Select）/ `commit(keys, patch)`（RadioCards、TagInput 这类自己调）给出控件属性。请求串行排队，保存中的那个控件禁用并在标签行右侧显示「保存中…」「已保存」（`ui/Field` 的 `status`，Input / TextArea / Select 都能传），成功不弹 Toast；失败：422 带 fields 的文本保留输入并标错，其余（含开关）回滚显示值并 Toast。`send` 要等缓存刷新完再返回（`await invalidate()`）。
  - 2026-11-04 对照 Xboard 后台（其设置页除主题外全部失焦即存，含 SMTP、令牌、域名）后，用户定「一样」：站点主域名、人机验证密钥、SMTP、Telegram 令牌也改完即存。仍保留保存按钮（或确认流程）的：涉钱（返佣比例与金额、购买限制、支付回调前缀与渠道）、全网节点防御开关（要写原因、有确认框）、整组列表（首页常见问题、客户端下载、订阅域名与模板）、弹窗里的工单设置。新做的设置项：普通项与密钥、域名用 `useAutoSave`，涉钱与整组列表留按钮。
  - 有先后依赖的项（开人机验证要先有密钥、开 Telegram 要先有 Bot 用户名）：把相关键放进同一次提交（`commit(键组, patch)`，键组里没改的键自动跳过），`build` 在前置没齐时返回 `errors`（草稿保留，不发请求），填齐后离开输入框时一并保存。`dirty` 表示还有没存下去的内容，「发送测试」这类要用已保存配置的按钮据此禁用。

> 从 `screens-admin.md` 拆出，按路径单独加载，文字未改。
