---
globs:
  - "panel/frontend/src/ui/**/*.tsx"
  - "panel/frontend/src/ui/**/*.css"
  - "panel/frontend/src/components/**"
  - "panel/frontend/src/shell/**/*.tsx"
  - "panel/frontend/src/shell/**/*.css"
  - "panel/frontend/src/customer/**/*.tsx"
  - "panel/frontend/src/customer/**/*.css"
  - "panel/frontend/src/admin/**/*.tsx"
  - "panel/frontend/src/admin/**/*.css"
  - "panel/frontend/src/styles/**"
---

# 设计系统（用户端与后台共用一份）

xiaobai 12-24 定：原来的规范把字号、字重、颜色、间距、框的用法卡死，又不许装组件库，现成的好设计进不来，页面也没因此变好看。那些规定连同守卫已删。现在的目标只有两个：**好看**，**同类的东西长得一样**。下面没写的都不是约束，按设计判断来。

用户端独有的在 `design-spec-customer.md`（第 9 节），后台独有的在 `design-spec-admin.md`（第 10 节）。

## 1. 原则

1. 先找参考再动手：重做页面、区块、组件之前，照 finding-design-resources skill 去 Mobbin、ReUI、Shadcnblocks、Shadcn UI Kit、21st 找成熟产品的做法，挑一个装进来改，不凭空画。
2. 同类的东西长得一样：见第 5 节。这是现在最大的毛病，比任何一条样式规定都重要。
3. 少写字：见第 8 节。
4. 改完看渲染结果：浅色、深色、375 与 1280 都截图自己看过，丑就接着改，不以「守卫过了」为完成。

## 2. 怎么做界面

- 技术栈：Tailwind v4 工具类加 shadcn（`components.json` 的 `base-nova`，原语是 Base UI）。用户端、后台、Storybook 可用；订阅导入页、兑换页是每次整页下发的内联单页，还没接（要用时照 `src/styles/tailwind.css` 文件头接）。
- 装现成的：`cd panel/frontend && npx shadcn@latest add <组件或区块> --dry-run` 看它写哪些文件，再去掉 `--dry-run`。组件落在 `src/components/ui/`，工具函数 `src/lib/utils.ts` 的 `cn()`，别名 `@/` 指 `src/`。Shadcnblocks 这类带密钥的 registry 照各自 skill 往 `components.json` 的 `registries` 加一条。
- 装完要收拾：
  - CLI 会写 `import { cn } from "cn"` 并往 `package.json` 加 `cn` 包：`npm uninstall cn`，import 改成 `@/lib/utils`。`package.json` 里不该多出 `shadcn`、`lucide-react`、`@hugeicons/core-free-icons`，`src/styles/tailwind.css` 不该被 CLI 改（要的变体手写进去）。
  - 颜色换成第 3 节的语义色；图标的 import 换成 Hugeicons Pro（`@hugeicons-pro/core-stroke-rounded`，`HugeiconsIcon` 从 `@hugeicons/react` 引）；文案换成我们的叫法（`docs/glossary.md`）。
- 手写的 Tailwind 区块在最外层加 `data-slot`（如 `data-slot="plans"`）：shadcn 组件要的那部分重置（margin 归零、`border` 缺省用边框色、链接不带品牌色）只对带 `data-slot` 的元素和它里面生效，旧页面不受影响。shadcn 组件自带 `data-slot`。
- 工具类的来源：每端一份全局样式，后台的入口是 `src/admin/tailwind.css`、用户端是 `src/customer/home.css`，各扫共用目录加自己的页面。类名只写在 `.ts`、`.tsx` 里才扫得到；`src/components/ui/` 整个目录都扫，装进来的组件不管有没有页面在用都进两端首屏的 CSS（首屏上限在 `panel/web/app_test.go`）。
- 尺寸：用户端 1rem = 16px，shadcn 组件是原尺寸；后台 1rem = 14px（`html` 的字号取 `--body-size`），同一个组件在后台是 87.5% 大，`text-sm` 只有 12.25px。后台用新组件时字号写 `text-[13px]` 这类定值，或先把后台根字号改回 16px（`RequestLookup.module.css`、`downloads.module.css` 各有一处 rem 要先换成 px）。
- 加依赖不用问：UI 原语、动效（`motion` 整套可用）、图表、表单库都可以装，版本精确锁定。只有两种不能装：要 `eval` / `new Function` 的，运行时往页面注入 `<style>` 又关不掉的（见 `panel/frontend/AGENTS.md`「CSP」）。Base UI 的 `ScrollArea`、`Select`、`PasswordField` 缺省会注入 `<style>`，已由 `shell/runtime.tsx` 的 `CSPProvider disableStyleElements` 关掉，它们要的规则在 `tailwind.css` 末尾；升级 `@base-ui/react` 时对一遍。
- 动效（用户端页面）：动效组件写 `import * as m from 'motion/react-m'` 的 `m.div`、`m.span`，不写 `motion.div`。动画引擎（约 105KB）由 `customer/Shell.tsx` 交给 `LazyMotion`（`strict`），跟着登录后才下载的外框分包走；`motion.*` 会把引擎带进用到它的那个包（登录页会用到的组件就是首屏），`strict` 下一渲染就报错。引擎不要改成异步取：进场的初始状态是透明，引擎晚到或取不到时内容看不见。时长、曲线、位移、错峰间隔取 `src/lib/motion.ts`（与动效令牌同值）。数字或文字换内容时用 `key` 重挂触发进场，不用 `AnimatePresence mode="popLayout"`（它往页面注入 `<style>`）。后台还没有 `LazyMotion`，要用动效时照用户端在外框包一层。
- 不必先做 HTML 原型：直接用真实组件做，把假后端的预览地址和改前改后截图发给用户。方向拿不准时做两个版本让用户挑。

## 3. 颜色

颜色是唯一还管着的样式维度，因为后台主题编辑器和深色模式都靠它：写死一个 `#fff`，换主题和深色就在那一处失效。

- Tailwind 里用语义色：`bg-background`、`bg-card`、`bg-muted`、`bg-primary`、`text-foreground`、`text-muted-foreground`、`text-primary-foreground`、`border-border`、`ring-ring`、`bg-destructive`，另有 `brand`、`warn`、`success`、`chart-1…5`。它们在 `src/styles/tailwind.css` 里桥到我们的令牌（`--bg`、`--surface`、`--text`、`--brand`…），主题一改全跟着变；`dark:` 跟 `<html data-theme="dark">`。
  - `secondary`、`muted`、`accent` 都是 `--surface-2`，浅色下和页面底色 `--bg` 几乎同色：它们放在卡片（`bg-card`）上才看得出，直接放在页面底色上要加边框或换 `bg-card`。
  - 第三方区块里直接写的 `var(--accent)` 拿到的是我们的品牌色（`roles.css` 的 `--accent`），改成工具类 `bg-accent`。
- CSS Modules 里用令牌 `var(--*)`。
- 要一种现有令牌给不了的颜色，就加令牌（四处同源，做法在 `frontend-ui-styles.md`），不写色值。第三方品牌色行尾注「固定色」。
- 成功、进行中、图表、数据条、图标块可以上色，渐变可以用：只要走令牌，深色下也看过。
- 文字对背后底色 ≥ 4.5:1，状态不只靠颜色（要有文字或图标）。

## 4. 新旧两套写法并存

`src/ui/` 与 `src/customer/kit/`、`src/admin/kit/`（CSS Modules，角色令牌）是旧的一套，`src/components/ui/`（Tailwind + shadcn）是新的一套。

- 重做到哪一页，哪一页换成新的；没重做的页面照旧，不为了统一写法去改没人看得出差别的代码。
- 一个页面里同一种东西只用一套：按钮不混用旧 `Btn` 和新 `Button`。
- 旧组件里有新组件没有的行为（长按确认 `HoldButton`、`DangerConfirm`、原生 `<dialog>` 的弹层、`QueryView` 的加载与出错、`Region`）继续用，外观不搭就改它的样式。
- 旧组件被新组件完全替掉、没有调用方时当场删（根 `AGENTS.md`「不留死代码」）。
- CSS Modules 不分层，工具类在 `utilities` 层：同一个元素上两者冲突时 Modules 赢。新组件只用工具类，不在同一个元素上混写。
- 各页面规则文件（`screens-*.md`、`customer-kit.md`、`frontend-shells-*.md`）里描述外观的句子（照样稿 v4 / v5、几栏、装不装盒、用哪个令牌、行高多少）只是现状记录，不是约束，重做页面时把它们改成新的样子。功能、数据口径、地址、叫法的句子照旧是约束。

## 5. 同类的东西长得一样

- 同一种对象在各页用同一个展示组件：套餐、独立节点、订单、订阅各有一种卡片或行，选购页、我的套餐、确认页看到的是同一个东西。
- 同一页里并列的页签用同一种容器：不能一个页签是卡片网格、另一个是无框列表。页签、筛选、时长这类「一组里选一个」用 `components/ui/segmented.tsx` 的 `Segmented`（radiogroup，选中块滑动）。
- 同一种动作用同一种入口：「续费」不在这页是按钮、那页是整行可点、另一页是文字链接。
- 发现不一致就在这次改动里收掉，或在结尾说明里列出来，不新增第三种样子。

## 6. 公共约定

- 页面状态（页签、筛选、选中项、分页）写进地址，切页签时别的筛选保留。
- 加载、出错、空状态经 `ui/QueryView`（或同样三态的新组件）：首次加载画骨架，出错给重试，空数据写「一句现状 + 一句能做什么」。新做的页面骨架用 `components/ui/skeleton-of.tsx` 的 `SkeletonOf`：把加载完会出现的组件用样例数据放进去（里面的进场动效关掉），它量出每行字、每个控件的位置画灰条，数据回来页面不跳；例子是选购页的 `PlansSkeleton`。
- 列表行在手机上不截断长标题（没有悬停，截掉就看不到），放不下就折行。
- 每个能点的东西有无障碍名称，键盘走得完主流程，`prefers-reduced-motion: reduce` 下关掉位移与回弹。浏览器用例按角色和可见文字找元素，名称同时是测试入口。

## 7. 确认方式

每个写操作先归一档（两端同一个口径）：

| 档 | 怎么做 |
| --- | --- |
| 普通（保存、新建、改名） | 直接执行，按钮转圈，成功给提示条 |
| 可撤销（隐藏、停售、排序） | 直接执行，提示条给「撤销」 |
| 高风险：不可撤销、影响他人或大范围、删数据、踢人下线、动钱，命中任一条 | 确认框一句话写清后果，确认键写「按住<动作>」，按满 `HOLD_CONFIRM_MS` 才执行（`ui/HoldButton`；要列影响、填原因用 `ui/DangerConfirm`）。不要求输入名称，不再输口令 |

- 只影响自己、随时能改回、只读导出的不算高风险，不长按。
- 键盘按住空格或回车计时；读屏点两次；减少动态效果时进度分段显示。
- 单击没按满：按钮文字换成「按住 1.2 秒确认」2 秒，读屏同时读出。理由：只给读屏提示时，不知道要按住的人会以为按钮坏了。
- 删除、停用、吊销、销毁的按钮用危险样式。
- 两端各自的清单见第 9、10 节（`design-spec-customer.md`、`design-spec-admin.md`）。

## 8. 文字

用户的原话：页面上有很多多余的小字赘述。

- 能用布局、图标、数字、控件本身说清的，不再写一行小字解释。写之前问：删掉这行，用户会做错吗？不会就删。
- 规则类的长说明（怎么计费、什么时候清零、有什么后果）不常驻在页面上：放进点开后的弹层、确认页里那一步、或帮助文章，页面上至多留四五个字的要点。
- 一处只说一次：标题说过的说明不重复，列名说过的单元格不重复，卡片上写了的行下面不再写。
- 留下的说明放在会产生疑问的地方：置灰项旁一句原因、确认框里一句后果、出错提示里写下一步。
- 叫法见 `docs/glossary.md`；用户端禁用词见 `screens-customer.md`「叫法」。数字、金额、时间、空值的写法见 `docs/style/display.md`。

## 11. 守卫

留下的守卫只管会出事的，不管好不好看：

| 守卫 | 管什么 |
| --- | --- |
| `tests/tokens.test.ts` | 颜色令牌四处同源、浅深两组同键；间距、圆角、字号、动效令牌与 `design-tokens.ts` 逐值一致，两个密度块同键；组件样式不写死色值（行尾注「固定色」的与 `mask-image` 放行）；样式表不引外部来源、字体只用随包文件；`ui/*.module.css` 只引用声明过的变量；图表分类色在色弱下分得开；减少动态效果的降级 |
| `tests/admin-style.test.ts` | 后台删除类按钮用危险样式、空值写「—」 |
| `tests/admin-copy.test.ts` | 后台设置说明的字数上限（第 10 节） |
| `tests/high-risk-confirm.test.ts`、`tests/customer-high-risk-confirm.test.ts` | 高风险写操作登记并长按（第 7、9、10 节） |
| `tests/ui/`（CI 的 `ui-guard`） | 运行时（每页与打开状态，含订阅导入页、兑换页，一处违例都不许有）：文字对比 ≥ 4.5:1、筛选选中项与未选中项分得开（对比 ≥ 1.35）；专项：长按单击提示、列表行与工单标题不截断、⌘K 弹窗收放；改前改后两端逐页截图对比 |

截图对比：哪一端的页面变了，提交说明里要写 `UI-Changed: customer` / `UI-Changed: admin`，没写就红。它拦的是没打算改却改到了的页面（改共用组件、令牌、全局样式时波及另一端），不是不许改。用户端的截图含订阅导入页（`customer-import-*`）。
