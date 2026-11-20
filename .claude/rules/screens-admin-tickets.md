---
paths:
  - "panel/frontend/src/admin/screens/tickets/**"
---

# 后台 · 工单

- 客服消息行提供「编辑 / 撤回」（`MessageActions.tsx`）：只对未撤回的 agent 消息显示，公开回复与内部备注均支持。编辑弹窗保留打开时的版本，实时刷新不升级旧草稿的期望版本；写入经幂等键与 useFailure，冲突后刷新详情。撤回先确认、之后只显示占位不显示正文或图片。

- 布局（样稿 admin-v4 `#p-tickets`，外框 `fullBleed` 全幅模式：页面拿到 100vh 的纵向容器，没有外框页头）：三栏铺满「列表 340 | 对话 自适应 | 属性 280」。页面网格只有两列（`index.tsx`：`Queue` | `Detail`），`Detail` 内部再分「对话 | 属性栏（`Props.tsx`）」。
  - 左栏（`Queue.tsx`）：栏头「工单」+ 计数 +「⋯」菜单（ui `Menu`：立即检查 SLA 超时、工单设置）+「?」（`PageHelpTip align="start"` + `pageHelp('tickets', null)`，栏头靠左，浮层向右展开）；下面搜索、筛选页签（ui `Tabs`）、列表。列表行三行：优先级圆点 + 标题 + 等待时长 / 邮箱 · 分类（· 指派人）/ 状态 + 已升级 + 编号后 6 位 +「SLA 超时」。
  - 对话栏（`Detail.tsx`）：头部标题 + 编号、邮箱、创建时间；对话按天插日期分隔，消息带首字头像（kit `Avatar`），用户靠左、客服靠右、内部备注浅橙虚线框；底部 `Composer`。
  - 属性栏（`Props.tsx`）：处理（状态、指派、优先级只显示、分类；关闭原因写在「状态」一行下面）、时限（SLA 两行）、用户（邮箱、套餐、查看用户）、关联订单、升级按钮（ui `Button` 的 `icon` 带上箭头，对话头那颗同样）。
  - ≤ 1279：不渲染属性栏，状态 / 指派 / 升级挪进对话头，头部说明多显示套餐、分类、关联订单、关闭原因。状态、指派、升级与两个对话框的逻辑在 `Controls.tsx` 的 `useTicketControls`，同一时间只渲染一处。
  - ≤ 639：单栏，没选工单只显示列表，选中只显示对话；对话头最上面「← 返回工单列表」（保留筛选与搜索）。左栏头的标题、计数、「?」隐藏（外框顶栏已有标题），「⋯」挪到搜索框右侧。高度由外框 `.bleedCol` 给，页面不自己算。
- 快捷回复条只露前 4 个（`Composer.tsx` 的 `MACRO_CHIPS`，手机 2 个），多出的进「全部 N」浮层（带搜索，点外面或 Esc 收起，Esc 不冒泡）；「管理」弹窗是「列表 + 底部新增两个输入」，修改在单独的小弹窗里，没有排序输入（`sort_order` 新建取最大 +10、修改沿用原值）。Composer、MacroManager、工单设置对话框的样式在 `Composer.module.css`。
- 筛选六项（`model.ts` 的 `FILTERS`）：未解决、待处理、我的、超时、已解决（resolved + closed）、全部。已解决与全部带 `sort=recent`（按最后一条消息时间倒序，最近动过的在前）；有搜索词时一律 `{ q, sort: 'recent' }`，不带页签的状态条件，跨所有状态搜，后端 `q` 含标题、编号、提单人与未撤回消息的正文（用户 2026-11-20：关闭的工单找不到）。缺省页签仍按升级优先、优先级、建单时间。假后端 `GET /v1/tickets` 同口径，坏 `sort` 回 422 `fields.sort`。
- 状态全在地址上：`#/tickets/<工单 id>?f=<筛选>&q=<搜索>`，列表只拼链接、不持有选中态。
- 工单里直接看用户与订单（2026-11-11，DEV-LEDGER「工单里直接看用户并操作」A 节）：属性栏的邮箱与「查看用户 →」、对话头的邮箱打开右侧**用户抽屉**，关联订单号打开**订单抽屉**，不再跳走。地址 `?u=<用户详情页签>` / `?o=<订单 id>`（`drawer.ts` 的 `drawerOf` / `ticketQuery`，u 不认识的页签按资料、u 与 o 同时在时 u 优先；筛选、搜索照留）。打开靠链接（留历史，浏览器后退即关上、回到原工单）；换页签与关上回写地址（replace）。抽屉（`TicketDrawers.tsx`，ui `Drawer` 760 宽，手机自然整屏）直接放用户详情 `UserDetail`（不给 `backHref`、`stacked`）与订单详情 `OrderPage`（不给 `back`），页签、页头操作、更多操作菜单与各对话框都是用户页那一套；头部「打开完整页面 ›」去整页。关上时刷新工单查询（抽屉里改了套餐、余额，右栏套餐跟上）。「后台用户订阅随意调整」那份单表单还没定（账本里待用户确认），定了以后它进用户详情，抽屉自然带上。假后端的工单提单人按邮箱名对上用户表里的人（关联订单那张对上下单的人），对不上的照旧随机 id。
- 侧栏工单提醒卡、仪表盘「待处理工单」格、导航徽标数的都是待办接口的 `tickets_open`，点进来一律带 `f=todo`（10-21：测试员从侧栏「7」点进来看到「全部 11」对不上）。栏头计数悬停写「「<筛选名>」N 张」；当前筛选不是待处理且待办数 > 0 时，计数旁多一个红底小按钮「待处理 N」（`.todoJump`），点了切到待处理。
- 队列的「未读」（行加粗）= `last_message_author_kind === 'user'` 且状态不是已解决/已关闭；`last_message_author_kind` 取最后一条**非内部备注、非系统消息**的作者（`repo/queue.go`），升级、改状态、撤回、自动关闭插的系统消息不会盖掉用户的追问（用户 2026-10-14 定）。mock 同口径。
- 队列与详情是同一个 Go 结构：`user_id`、`user_email`、`sla_first_response_due`、`sla_resolution_due` 没有 omitempty，zod 必填；队列的 `related_order` 恒为 null，详情按关联订单联表回 `{ id, order_no }`；详情的 `message_count` / `last_reply_at` 与队列同口径，直接用，不从 messages 推算。
- 列表的等待时长 = now − `last_reply_at`（「等 1 小时 30 分」），等待用户的写「已回复」，已结束的写「已结束」；「SLA 超时」看 `sla_breached` 且工单未结束（`model.ts` 的 `waitLabel`）。
- 图片（2026-11-11）：消息下面的缩略图一排、点开 ui `Modal` 看原图（副标题写尺寸与体积），在 `AttachmentView.tsx`，`Detail.tsx` 只挂一行；只有图片的消息不画空气泡。取图 `GET v1/tickets/:id/attachments/:aid[?thumb=1]` 经 `core/authImage`，查询键 `['admin','ticket-images',…]`（不挂在 TK 下）。
- 客服发图（2026-11-11）：回复框底栏「图片」按钮选图，也可往回复框里粘贴或拖入；待发一排与上传队列用 ui 的 `useImageDrafts` / `ImageDraftStrip` / `imageDropHandlers`（与门户共用），上传 `POST v1/tickets/:id/attachments`（`api.ts` 的 `useUploadImage`，不幂等），发送时 `attachment_ids` 进回复请求体与意图指纹。公开回复与内部备注都能带图，带图时正文可空；上传中点发送提示「图片还在上传，传完再发」；成功后清空。`Detail.tsx` 给 `Composer` 加 `key={t.id}`：换工单整块重挂，传在上一张单上的图不带过去。假后端 `dev/mock/admin/tickets.ts` 同口径（不占用户一轮、整单 50 张、关闭 409）。
- 「回复并解决」是先 reply 再 status 两把幂等键：第二步失败重试时不重发回复（`Composer.tsx` 记住本次意图的回复已送达）。
- 升级到 L2 只改状态与优先级、不发通知（D-B-6 已决），确认框保留，文案不承诺「通知二线值班」。关闭工单先弹对话框填说明（选填）。
- 「工单设置」对话框（`TicketSettingsDialog.tsx`）读写 `/v1/settings/support`，只有两个键（须等客服回复 `wait_for_reply`、每人同时打开的工单上限 `max_open_tickets` 1–50）；自动解决固定 3 天，界面只写一句说明，不再有开关与小时数。
- 状态只有「未解决 / 已解决」（2026-11-20）：筛选页签的「待处理」按 `awaiting_agent`；属性栏多一行「提单 IP」（`created_ip`，没有显示「未记录」）；解决原因写在状态下面（客服 / 用户 / 撤回 / 自动）。图片缩略图按原始宽高比显示（`AttachmentView.module.css`）。
