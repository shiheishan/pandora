---
paths:
  - "panel/frontend/src/admin/screens/ipintel/**"
  - "panel/frontend/dev/mock/admin/defense-ipintel.ts"
---

# 后台 · 安全 › IP 情报页

- 页签「IP 情报」（`/security/intel`）只读：`queries.ts` 两个查询 1 分钟轮询；schema 照 `security/handler/ip_intel.go` 的 DTO，假后端 `defense-ipintel.ts` 同形，守卫 `tests/mock-admin-defense-ipintel.test.ts`。
- 图与档案联动：点原因条、来源类型筛选档案；状态页签计数随筛选变。档案点一行开 `SourceDrawer`（右侧抽屉），溯源画像从抽屉底部按钮进（`traceQuery`），不再整行直接跳转。
- 归属单位纯真为主、补漏标出处（`owner_from`）；国内机房策略网段不进档案，只在原因占比单列。页面只展示，不改防御判定。
- 档案固定回看 90 天、上限 5000 个前缀（`truncated` 时提示），不随顶部 7/30 天切换。
- 文案、时长、图形几何在 `logic.ts`（纯函数，配单测）；时间的「N 分钟前」用 `agoText(relativeTime(…))`，`relativeTime` 本身不带「前」。
