---
paths:
  - "panel/frontend/src/admin/screens/content/**"
---

# 后台 · 公告与知识库（原「内容与外观」；主题与插槽 11-02 挪到系统设置）

- 公告与知识库的写都是全量覆盖 / 追加新版本：编辑区记住「从哪一版载入」，版本变了而本地没改就换成最新，本地改了就提示「保存会覆盖 / 会在新版本之上再存」并给「载入最新」，不要直接把用户的输入冲掉。
- 公告「已撤回」是终态、只读，只给「复制为新公告」；已发布的公告不能退回草稿、发布时间不能改（后端 409），按钮取舍集中在 `logic.ts`。
- 公告级别叫法与用户端一致（10-21）：普通 / 提示 / 注意 / 重要（`logic.ts` 的 `SEVERITY`，对照门户 `common/announcements.ts` 的 `SEVERITY_LABEL`），存储值 `info / notice / warning / critical` 不变；普通在用户端不显示标签，所以下拉里写「普通（用户端不显示标签）」（`SEVERITY_OPTIONS`），列表只写「普通」。
- 公告与知识库都是「工具栏 + 表格 + 编辑弹窗」（10-16 设计稿）：公告 `#/content/announce/<id|new>?f=<状态>`，状态筛选带计数；知识库 `#/content/kb/<slug|new>?k=<类型>&q=<搜索>`，类型筛选**不带计数**。保存、撤回、归档成功后关弹窗。
- 知识库发布只归档「同一受众」的旧发布版；受众字段默认沿用上一版，改了受众要提示旧版不会被自动归档（`logic.ts` 的 `audienceChanged`，只比限定套餐与可见性）。
- 知识库只做中文：语言、平台、客户端版本 10-21 前后端连库删了（接口带了回 400），不要加回。界面没有摘要、复审日期、类型选择与旧版恢复（10-16 删）；接口仍收摘要与复审日期，`kbBody` 从来源版本原样带上，不让保存新版本把旧值清掉。版本历史在弹窗里只读列出。
- 主题没有 `custom_css`（10-14 前后端一起删）：schema、请求、假后端都不带；保存主题响应只有 `saved`。插槽保存的 `dropped`（净化丢掉的内容）照旧。
- 站点名只有一个来源——系统设置 `site.name`（门户标题、浏览器标签、邮件 `{{site}}` 与发件人名、订阅配置名都取它），在本页「站点设置」段（`ThemeTab.tsx` 的 `SiteCard`，与站点时区一起，`v1/settings/site`）里改。同一张卡下半段是 SEO 三项（搜索关键词 ≤200 字、站点描述 ≤160 字、允许搜索引擎收录门户首页开关，缺省关），与站点名、时区共用一个「保存」，只提交改了的键；文案与后端校验同字。 站点名与时区下面是「主域名」一栏（`url`，等宽输入框，占位与说明里写安装时的地址 `url_fallback`）：说明写「只影响链接；nginx 和证书不会跟着变，要先配好；节点连面板的地址也不变；留空就用安装时的地址；保存前会检查新地址能不能打开本面板」。格式与连通都由服务端核对（开发环境也收 http，前端不预校验），422 的 `fields.url` 显示在这一栏下面；同样走 reauth。假后端按生产口径只收 https，主机名以 `.invalid` 结尾的模拟「这个地址打不开本面板」（`dev/mock/admin/content.ts`）。主题编辑器没有站点名；激活不弹确认（2026-11-29 第 3 批）：直接生效，Toast 写「用户端刷新后生效」并带「撤销」= 再激活原来那套（`theme.ts` 的 `activatedToast` / `previousActive`）；站点名不随主题变化写在帮助里。
- 站点设置的形状与查询只在 `src/admin/site.ts` 定义一次（`siteSettingsSchema`、`useSiteSettings`，缓存键 `['admin','content','site']`），本目录的 `schemas.ts` / `queries.ts` 只再导出；后台外框的标题与侧栏读同一份缓存，这里保存后 `invalidate('site')` 外框跟着变。
- 主题（10-16）：列表逐行，「复制」= 读出来源主题预填新建弹窗再 create（code `<来源>-copy`、名称「<来源> 副本」）；内置主题只能复制、激活。编辑弹窗只有标识（新建时）、名称、标语、浅色组 5 色（`theme.ts` 的 `THEME_COLORS`：背景 `--bg`、分隔线 `--border`、次要文字 `--text-2`、主文字 `--text`、品牌色 `--brand`，必须 #RRGGBB）；没有深色组编辑、实时预览，主题 Logo 10-21 前后端删了（branding 只有标语，带 logo 回 422）。保存仍整组提交两组 48 个令牌：没在界面上的从来源主题原样带上（空白新建用设计规范默认值）。品牌色和来源不同时，浅色组的 `--brand-deep`（压暗 30%）、`--brand-mark`（提亮提纯）、`--brand-line`（混向背景 70%）由 `brandDerived` 按新品牌色推出来（门户主按钮、hot 按钮渐变与主卡描边用它们），品牌色没变就保留来源的值；深色组跟品牌色走的 9 个令牌每次保存都由 `darkBrandTokens` 按浅色品牌色重推（10-21，配色区下方有一行说明）。两个函数都在 `src/styles/brand-palette.ts`，门户读取时用同一个函数，不要在本目录另写颜色运算。
- 主题保存 422 的 `fields` 键（`code`、`name`、`branding.<键>`、`tokens.<组>.<变量名>`）与 `theme.ts` 的前端校验同名，改一边要改另一边。
- 插槽失焦时内容真的变了才保存（每次保存都 reauth + 新幂等键），保存后回填净化后的内容并逐条提示被过滤的片段。
- 公告可见范围只有「套餐 + 用户组」，不提供「即将到期」。
- av4（样稿 admin-v4）：「新建公告」「新建文章」在页头 `PageActions`（主按钮带加号）；两张表 `Table boxed`（次要列照样稿 `hideOnMobile`），已撤回的公告、已归档的文章整行淡显（`rowClassName`）；置顶是灰标签。主题与插槽页四张 `Card`（站点设置 / 首页 / 主题 / 前端插槽），区块标题与说明在卡片头（`subtitle`），主题卡的「新建」是次要按钮带加号；主题行用 `RowList`，插槽两列（名称、key 与开关 | 文本框）。后台不写 `--brand*`。
- 首页卡（`HomeCard.tsx`，10-20）：开关（缺省开，关了用户端根地址直接是登录页）、介绍（纯文本、换行分段、≤500 字）、常见问题（≤20 条，问题 ≤100 字不许换行，回答 ≤500 字，可上移 / 下移 / 删除），`GET/POST v1/settings/home`，缓存键 `['admin','content','home']`；草稿 null = 没动过，只提交改了的键（faq 整组），前端校验与后端同字同键（`homeForm.ts`：`intro`、`faq`、`faq.<i>.q`、`faq.<i>.a`），保存走 reauth。套餐与价格取自套餐页，不在这里改。
- 客户端下载卡（`DownloadsCard.tsx`，挂在首页卡下面）：按系统（iPhone / iPad、安卓、Mac、Windows）列 App 的官方下载页，每行 系统 + App 名称 + 下载地址，可上移 / 下移 / 删除，最多 24 条，`GET/POST v1/settings/downloads`（整份替换，`apps` 必给，空数组 = 清空），缓存键 `['admin','content','downloads']`；草稿 null = 没动过，规整后与已保存的相同不发请求；前端校验与后端同字同键（`downloadsForm.ts`：`apps`、`apps.<i>.platform|name|url`，地址只收 https、不带用户名密码、不含空白，同系统同名（不分大小写）只能一条），保存走 reauth，审计「改客户端下载地址」（`downloads.settings_changed`，只记条数、「系统:名称」清单与摘要，不记地址）。后台读口径不过滤坏行（让运营看见并改掉），用户端用的公开接口过滤。守卫：`downloadsForm.test.ts`、`tests/mock-admin-content.test.ts`。
- 勾选批量与行末「⋯」菜单（2026-11-03）：公告列表（`announceActions.ts`）行菜单 编辑或查看 / 复制为新公告 / 撤回（草稿与已撤回灰着写原因），勾选后 BulkBar「批量撤回」只动已发布与定时的；知识库列表（`kbActions.ts`）行菜单 查看与编辑 / 归档，勾选后「批量归档」只动有已发布版本的文章（对 `Article.published` 调归档）。撤回与归档不可轻易恢复，所以行菜单与批量都先弹确认框（`ConfirmModal`）；批量是前端循环（`runBulk`，并发 3），每条用一次性幂等键（`newIdempotencyKey`），带各自的 `expected_version`，冲突的算失败、计入结果一句话。
- 域名分工卡（2026-11-03 起，11-04 四类全可改，`DomainsCard.tsx`，站点设置页签里在站点设置卡下面；纯函数在 `domainsModel.ts`）：官网、订阅、通信、支付四个域名各一个输入框加保存按钮（通用 `DomainEditor`，本地先校验格式，服务端 `fields` 错误标在输入框下，空串 = 恢复缺省）。官网 `POST v1/settings/site {url}`；订阅 `PUT v1/subscription-domains`（只在「至多一个分组且至多一个域名」时可改，`simpleSubscription` / `subscriptionSaveBody` 把整份带回只换域名；多分组多域名只读列出并链到「节点与服务器 › 订阅下发」）；通信 `POST v1/settings/domains {node_url}`；支付 `PUT v1/payment-settings {notify_base_url}`；都走重认证。四类是同一个域名时说明写「没有区别」，分开后写「已经分开」。审计 `domain.node_changed` 等。假后端：`dev/mock/admin/content.ts`、`billing.ts`、`subscription-domains.ts`。

- 域名分工卡的「节点主用通道」下拉（2026-11-09，`DomainsCard.tsx` 的 `TransportPicker`）：`GET/POST v1/settings/domains` 的 `transport_order`（grpc / websocket / https 的排列，`domainsModel.ts` 的 `NODE_TRANSPORTS` / `transportOrderWithPrimary`：选主用，其余两条按缺省顺序兜底），选中即存、走重认证，说明写「各节点下一次建流时生效」。假后端 `content.ts` 校验与 Go 同文案（`fields.transport_order`）。
- 站点设置页签的折叠（2026-11-07）：站点设置卡与域名分工卡在外面，首页卡与客户端下载卡收进 kit `Fold`「用户端首页与客户端下载」（`SiteTab.tsx`，默认折叠；折叠时仍挂载，草稿不丢）。
- 站点设置卡（2026-11-04）：站点名、时区、搜索关键词、站点描述、允许收录改完即存（`SiteCard.tsx` + `siteForm.ts` 的 `siteBody`，校验口径与后端同字），只提交改了的键；**主域名**（影响邮件、支付回调、订阅链接）11-04 起也改完即存：只 trim、不在前端预校验，服务端核对格式与连通，422 的 `fields.url` 显示在这一栏下面（输入保留）。首页卡的「显示首页」开关与介绍同样改完即存，常见问题整组仍用「保存」按钮。通则见 screens-admin.md「简单设置改完即存」。
