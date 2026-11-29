---
paths:
  - "panel/frontend/src/admin/screens/users/BulkTab*"
  - "panel/frontend/src/admin/screens/users/BulkBanForm*"
  - "panel/frontend/src/admin/screens/users/jobs*"
  - "panel/frontend/src/admin/screens/users/ops*"
  - "panel/frontend/src/admin/screens/users/Ops.module.css"
  - "panel/frontend/src/admin/screens/users/Signup*"
  - "panel/frontend/src/admin/screens/users/signupSettings*"
  - "panel/frontend/src/admin/screens/users/DevicePolicy*"
  - "panel/frontend/src/admin/screens/users/Groups*"
---

# 后台 · 用户：批量运营、注册设置、设备策略、用户组

- 设备策略（`DevicePolicy.tsx`，挂在安全 › 风控下方）：宽容值、设备识别窗口的 `hint` 就地解释（宽容值只对「超限停止下发」生效，超过「上限 + 宽容值」才停）；超限列表的「已超限 / 宽容内 / 已满」标签带 `title`。
- 用户组删除拦截先看权限组名单（`exclusive_pools`），再看成员、套餐可见、优惠券，与后端 409 同序（`model.ts` 的 `groupBlocker`）；删除确认用固定文案 `GROUP_DELETE_NOTICE`（10-16 起没有组专属价）。删组、启停后连套餐页（`['admin','plans']`）与订阅域名页的用户组查询一起失效。新建与编辑都是弹窗。
- 用户组停用 / 启用（`POST v1/user-groups/{id}/status`，`{disabled}`，无 reauth、无幂等）：停用不弹确认（2026-11-29 第 3 批）：直接做，Toast 「已停用…已有成员不受影响」带「撤销」= 启用；`GROUP_DISABLE_NOTICE` 放在按钮悬停提示里（已有成员不受影响，只是不能再加人、下拉里不再出现），启用直接做。所有「分配 / 选择用户组」的下拉与勾选（用户详情分组、批量生成、套餐可见组、权限组仅限用户组）用 `assignableGroups(groups, 当前值)` 隐藏停用组但保留当前已选的，名字用 `groupOptionLabel`（停用的加「（已停用）」）；筛选类下拉（用户列表分组筛选、批量运营按条件筛选）不隐藏，只标「（已停用）」。公告定向的组列表来自 content 后端，不带 status，暂未区分。
- 设备策略请求体：strict 才带 grace，识别窗口改了才带 `window_minutes`。
- 批量导出没有 cookie，只能 fetch 带 Bearer 取回再存文件，要 reauth。
- 批量运营里「批量生成用户」整张卡收进 kit `Fold`（2026-11-07，默认折叠）；有生成任务在跑或校验有错误时强制展开（`model.ts` 的 `generateForcedOpen`），免得进度和错误被藏起来。
- 批量运营是上下两张卡、各三步（批量操作用户：筛选〔搜索、账号状态〔只有 正常 / 已停用 / 已封禁 / 订阅已过期〕、用户组、到期时间预设「7 / 30 天内到期」〔落成 `ef` / `et`，含当天，`expiryPreset` / `expiryOf`〕、更多筛选 = 列表同一个 `AdvancedFilterPanel`；条件整体是列表的 `UserFilterBody`，`bulkFilter(form)`；预览 / 导出 / 群发 / 封禁都发 `{filter}`，导出是 `?filter=`；搜索框是与列表共用的 `SearchBox.tsx`；账号状态多一项「停用或封禁」= 列表的「已禁用」，批量页第一次打开时若地址带着列表的 f、g、q 与高级筛选键就用它们做初始值〔`bulkFormFromQuery`，之后只在本页改、不写回地址，地址变了整页重挂〕。同一个筛选在列表与批量页的人数相同，只差批量永远不含已注销与后端没有的状态〕→ 命中名单〔预览表〕→ 三张操作卡选一个〔导出 CSV / 群发邮件 / 批量封禁〕再在下面填；批量生成用户：账号格式 → 归属与原因 → 提交）；生成记录是表格（最近 5 次，结果列 `jobs.ts` 的 `jobResultView`），进度条用 `--info`。批量生成是后台任务：提交回 202 与任务，`useGenerationJob` 轮询到结束为止，进度条按 completed/total；结果 CSV 只能从服务端下（`requestRaw`，只有提交人、要 reauth、24 小时内）。任务与加流量的 schema 在 `opsSchemas.ts`，用户列表行、详情与重置回执的 schema 在 `schemas.ts`（都不依赖 React，node 侧的假后端测试只从这两个文件取 schema，不 import `api.ts`）。
- 注册设置（`SignupForm.tsx` 的 `SignupSettingsPanel`，`section` 为 growth / security；`signupSettings.ts`）：GET / POST `v1/settings/signup`，只发改了的字段（`signupBody`），所以两个组件互不覆盖；secret 只写不读（`captcha_secret` 发空串表示清除）；邮件链接登录在没配发信时禁用。
- 批量封禁（`BulkBanForm.tsx`）沿用批量运营的筛选（与用户列表同一套，`hasAnyFilter` = 条件对象非空）：至少一个条件、带预览人数 `expected_total`、二次确认、幂等键；人数变了后端 409，要重新预览。
- 改完即存（2026-11-04）：注册设置的「注册试用」「邀请与登录」整段与「注册限制」（邮箱后缀白名单、禁 Gmail 别名、注册 IP 限额）、设备策略（超限方式、宽容值、识别窗口，`model.ts` 的 `devicePolicyAutoBuild`）都不再有保存按钮；「人机验证」也改完即存（11-04）：验证相关的键（`CAPTCHA_KEYS`）一起提交；`signupAutoBuild` 要求第一次开启时站点密钥与服务端密钥已填齐、换验证服务要重填两项、开着验证时不能清除密钥，否则在开关下标错、不发请求，填齐后离开输入框时一并保存。邮件链接登录开关被后端 422 拒（没配发信）时回滚并在开关下显示原因。

> 从 `screens-admin-users.md` 拆出，按路径单独加载，文字未改。
