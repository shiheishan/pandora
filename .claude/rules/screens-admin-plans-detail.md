---
paths:
  - "panel/frontend/src/admin/screens/plans/PlanDetail*"
  - "panel/frontend/src/admin/screens/plans/EditModals*"
  - "panel/frontend/src/admin/screens/plans/CreateModal*"
  - "panel/frontend/src/admin/screens/plans/BoostModal*"
  - "panel/frontend/src/admin/screens/plans/PlanPreview*"
  - "panel/frontend/src/admin/screens/plans/previewModel*"
---

# 后台 · 套餐：详情、新建与发布

- 样稿 admin-v4 还原：列表是一张装盒的表（搜索、类型页签 全部 / 订阅 / 一次性、状态下拉靠右；「新建」经 kit `PageActions` 进外框页头；手机只留名称、价格、状态三列，其余 `hideOnMobile`）+ 新建弹窗（先选类型）。详情是整页（kit `DetailPage`，外框 `DETAIL_ROUTES` 已登记 `plans`）：返回「套餐」（带回列表查询串）、标题 + 状态 / 推荐标签 + 副行 `planSubtitle`（类型 · N 个有效订阅，不含代码）、页头下面是**状态横幅**（2026-11-03，kit `StatusBanner` + `model.ts` 的 `planBanner`：取 `overviewNotes` 里最要紧的一条，没有就写「在售中 · N 个有效订阅 · 新购开放 · 续费开放」；有改动待发布时黄色、右边「发布 vN」按钮走原来的确认框，取代了原来页头右侧的「发布 vN」；没线路 / 没节点带「去线路」）；页签 概览 / 价格 / 线路 / 发布记录（原叫「版本」，计数用页签的 `badge`）；右栏「基本资料」（`basicFacts`：名称、代码、说明、类型，「编辑」开 `BasicModal`）。概览顶部只列 `overviewNotes` 里除第一条（已在横幅里）以外的 Callout，下面用量、流量重置、销售（新购 / 续费〔仅订阅〕/ 从其他套餐变更分行）各一组 KvList，各组「编辑」开对应小弹窗。套餐没有归档（2026-11-05），不显示 / 不卖 / 不续费都在「销售」里改。价格行补「折合每月 ¥x，省 y%」（`perMonthNote`，相对当前在售月付价）。地址：`/plans`、`/plans/<id>`、`/plans/<id>/<prices|pools|versions>`，查询串 `kind`、`status`、`q`。列表一次取全量（不分页），搜索与筛选在前端做，类型页签的计数只按状态筛（与设计稿一致）。

- 发布流程降门槛（2026-11-03，第二步）：「草稿版本」对用户是个看不见的坑——改了用量只是存成待发布，不发布新购和订阅都还是旧的（用户 11-03 实际踩过：「月付100G」的 100 GiB 在草稿里没发布，订阅一直显示 0/0）。所以：①用语统一说「待发布」「发布记录」，不对用户说「草稿版本」（套餐状态「草稿」= 还没上架照旧）；②`overviewNotes` 把待发布排最前（改了不发布等于没改），每条带 `title`、`tone`，动作可以是跳页签或 `publish`；③编辑用量弹窗底部有「保存后立即发布」开关（`EditModals.tsx` 的 `UsageModalBody`）：已上架的套餐默认开（先 `PUT usage` 再 `POST …/versions/:vid/publish`，用第一步回来的 row_version），还没上架的默认关；保存成功但发布失败时 toast 写明「用量已保存为 vN，但还没发布：到页面顶部点发布重试」。价格、销售、重置、线路、基本资料本来就是立即生效，不经待发布。
- 用户端卡片预览（2026-11-03，第三步，`previewModel.ts` 纯函数 + `PlanPreview.tsx`）：新建弹窗在「流量重置」与「上架」之间多一节「预览」，随填写实时变化（`previewFromForm`：没填或填错的价格档不显示，额度没填写「不限流量」）；详情右栏「基本资料」上面是「用户端预览」（`previewFromPlan`，取当前生效的额度，不含待发布的改动）。预览是文字版的大致样子（名称、说明、一句话价格〔订阅取最短周期，一次性写价格与有效期〕、各周期价格、额度、设备、限速、重置包、线路），不照搬用户端像素。新建弹窗各小节补了一句说明（额度、线路、预览）。文件名注意：逻辑文件叫 `previewModel.ts`、组件叫 `PlanPreview.tsx`，不能是 `planPreview.ts`（与组件只差大小写，Windows、macOS 上会撞）。

- 订阅套餐的流量清零方式（`traffic_reset`：`cycle` 随计费周期 / `month` 每月重置）：只在新建弹窗「额度」小节里选（`Segmented`，仅订阅套餐显示，下面一句 `TRAFFIC_RESET_OPTIONS` 的说明并写明「建好后不能再改」），一次性套餐请求体恒发 `cycle`；建好后详情用量组只读展示一行「流量清零」，没有编辑入口（库里触发器不让改）。「每周期流量 / 每月流量」「每周期最多次数 / 每月最多次数」「/ 周期 / 月」这些文案一律经 `model.ts` 的 `trafficFieldLabel`、`resetLimitLabel`、`trafficEvery`，不在组件里写死「每周期」。假后端按 Go `validateTrafficReset` 校验（`dev/mock/admin/plans.ts`），种子里专业版是按月重置。守卫：`model.test.ts`。
- 流量加油包（2026-11-08，`BoostModal.tsx`，`model.ts` 的 `boostForm / boostProblems / boostBody`，概览多一组「流量加油包」，只订阅套餐有）：弹窗里每档填流量（GB 整数 1–10240）和价格（元），至多 6 档，保存发 `PUT v1/plans/:id/boosts`（整体替换，空 = 关掉；字节与分在 `boostBody` 换算）。422 键 `boosts.<i>.traffic_bytes` / `boosts.<i>.price` / `boosts`。假后端 `plans.ts` 照 Go 校验，种子里专业版带两档。订单页种类筛选与「标记已支付」文案多 `boost`。
- 订阅改价按档发：停售 = 该档 `unit_amount: null`，添加 = 该档新金额（已有在售价时替换）；在售套餐至少留一档由后端 422 拒绝，前端不另拦。
- 价格页签（10-21 体验核对：测试员分不清「停售」是状态还是按钮）：状态与动作分开写。每行先是状态标签「在售」（ok）/「已停售」（neutral），再是金额与灰字；动作是描边小按钮——在售行「停售」，这一档现在没有在售价时、该档最新一条已停售价格给「恢复售卖」（用那条的金额重新添加这一档，同一个 `PUT prices`）。被新价替换掉的旧价也标「已停售」，灰字「已换成新价」，不给恢复。行的形状与规则在 `model.ts` 的 `priceListRows`（`PriceListRow`）。
- 「新建版本」没有单独接口：改用量（`PUT usage`）就是写进草稿（没有就新建），所以「新建版本」打开用量弹窗，已有草稿时禁用。
- 服务器分组（2026-11-05，用户：「为什么不能是 Xboard 那种」）：套餐只绑一个服务器分组，界面是一个下拉（ui `Select`，标签「服务器分组」），不再是一排开关。详情「线路」页签选中即写 `PUT pools`（`pickPool(id)` 发 `[id]`，立即生效）；新建弹窗必选一个（`createProblems` 的 `pool_ids`，不再默认全选）。旧数据里绑了多个组的套餐，下拉显示「请选择」并有提示，选一个就改成只绑它。绑池选择器的 `deliverable_nodes / active_nodes` 与「0 节点」警告（`poolBindingWarning`，只按 `deliverable_nodes` 求和）照旧。接口与库仍是 `pool_ids` 数组，不改后端。

- 套餐说明的排版（2026-11-03，用户：「套餐介绍完全复刻 Xboard」）：说明字段仍是纯文本（上限 2000 字，库和接口不变），写法对照 Xboard 的套餐内容——每行 `- ` 一条特性（用户端显示带对勾的列表）、`## ` 小标题、`**加粗**`、其余成段。解析在 `ui/richTextParse.ts`（纯函数，只产出数据，不产出 HTML 字符串，不引 Markdown 库），渲染在 `ui/RichText.tsx`（按文本渲染，尖括号照字面显示，不增 `dangerouslySetInnerHTML`）；用户端 `PlanCard` 与后台预览 `PlanPreview` 共用。编辑框提示文案是 `model.ts` 的 `DESCRIPTION_HINT`。文件名注意：逻辑文件叫 `richTextParse.ts`，不能是 `richText.ts`（与组件只差大小写）。

> 从 `screens-admin-plans.md` 拆出，按路径单独加载，文字未改。
