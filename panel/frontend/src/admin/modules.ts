export type ModuleKey = 'dash' | 'setup' | 'tickets' | 'users' | 'plans' | 'billing' | 'marketing' | 'nodes' | 'defense' | 'content' | 'system' | 'security'

interface ModuleDef {
  title: string
  group: string
  /** 全幅：铺满窗口、无页边距，外框不画页头和页签栏（页面自己画栏头）。只有工单 */
  fullBleed?: true
  /** 页面自己画页头（问候语 + 帮助），外框不画标题行；页签栏照画（仪表盘没有页签）。只有仪表盘 */
  ownHead?: true
  /** [标签值, 标签名]；第一项为默认标签 */
  tabs?: ReadonlyArray<readonly [string, string]>
}

// ---------------------------------------------------------------------------
// 后台不分权限：登录了就是管理员，侧栏、⌘K、页签栏列出全部模块与页签。
// 结构照 10-16 设计稿；11-02 起按「用户与客服 / 销售与财务 / 网络 / 系统」重排分组（参考 Xboard 的后台骨架），
// 页签挪了位置：佣金与提现 → 订单与收款，注册防护 → 营销，主题与插槽 → 系统设置；旧地址见 LEGACY_TABS。
// ---------------------------------------------------------------------------
export const MODULES: Readonly<Record<ModuleKey, ModuleDef>> = {
  dash: { title: '仪表盘', group: '工作台', ownHead: true },
  setup: { title: '上线清单', group: '工作台' },
  tickets: { title: '工单', group: '用户与客服', fullBleed: true },
  users: {
    title: '用户',
    group: '用户与客服',
    tabs: [
      ['list', '用户列表'],
      ['groups', '用户组'],
      ['bulk', '批量运营'],
    ],
  },
  plans: { title: '套餐', group: '销售与财务' },
  billing: {
    title: '订单与收款',
    group: '销售与财务',
    tabs: [
      ['orders', '订单'],
      ['arrears', '待处理到账'],
      ['adjust', '收入调整'],
      ['commission', '佣金与提现'],
      ['providers', '支付渠道'],
    ],
  },
  marketing: {
    title: '营销',
    group: '销售与财务',
    tabs: [
      ['coupons', '优惠券'],
      ['gifts', '礼品卡'],
      ['signup', '注册试用与邀请'],
      ['protect', '注册防护'],
    ],
  },
  nodes: {
    title: '节点与服务器',
    group: '网络',
    tabs: [
      ['servers', '服务器'],
      ['nodes', '节点'],
      ['pools', '权限组'],
      ['routing', '路由'],
      ['subscription', '订阅下发'],
    ],
  },
  defense: {
    title: '防御',
    group: '网络',
    tabs: [
      ['sub', '订阅防御'],
      ['site', '网站防御'],
      ['behavior', '行为判定'],
      ['cases', '案件'],
      ['trace', '溯源'],
      ['lists', '名单'],
      ['geo', 'IP 归属'],
      ['probes', '探测路径'],
      ['guardset', '防御设置'],
      ['overview', '节点总览'],
      ['settings', '节点开关'],
      ['rules', '节点规则'],
      ['exempt', '节点豁免'],
    ],
  },
  content: {
    title: '公告与知识库',
    group: '用户与客服',
    tabs: [
      ['announce', '公告'],
      ['kb', '知识库'],
    ],
  },
  system: {
    title: '系统设置',
    group: '系统',
    tabs: [
      ['site', '站点设置'],
      ['theme', '主题与插槽'],
      ['notify', '通知渠道'],
      ['templates', '邮件模板'],
      ['hooks', 'Webhook 钩子'],
    ],
  },
  security: {
    title: '安全与运维',
    group: '系统',
    tabs: [
      ['risk', '风控'],
      ['trace', '溯源总览'],
      ['access', '访问日志'],
      ['audit', '审计日志'],
      ['switches', '降级开关'],
    ],
  },
}

/**
 * 侧栏导航分组：第一组无标题；非 null 的组标题与组内模块的 group 相同（测试核对）。
 */
export const NAV_GROUPS: ReadonlyArray<readonly [string | null, readonly ModuleKey[]]> = [
  [null, ['dash', 'setup']],
  ['用户与客服', ['users', 'tickets', 'content']],
  ['销售与财务', ['plans', 'billing', 'marketing']],
  ['网络', ['nodes', 'defense']],
  ['系统', ['system', 'security']],
]

/**
 * 11-02 挪过位置的页签：旧地址（书签、收藏、邮件里的链接）自动改写到新位置，后面的路径段与查询串原样保留。
 * 键 = 旧「模块/页签」，值 = 新「模块/页签」。
 */
const LEGACY_TABS: Readonly<Record<string, string>> = {
  'marketing/commission': 'billing/commission',
  'security/signup': 'marketing/protect',
  'content/theme': 'system/theme',
}

/**
 * 已登记、但页面还没接上的页签（「模块:页签」）：外框直接画空状态，不交给模块页面分发。
 * 各模块块接好页面后从这里删掉自己那一项。
 */
export const PENDING_TABS: ReadonlySet<string> = new Set()

export const isPendingTab = (module: ModuleKey, tab: string | null): boolean => tab != null && PENDING_TABS.has(`${module}:${tab}`)

/**
 * 「打开某一条」的详情页登记：键是「模块:页签」，没有页签的模块用模块名。
 * rest 非空即详情。只登记这几处——别的页签把 rest 当筛选范围用（如路由页的 rest 是路由组），不能写成「任何 rest 非空」。
 */
const DETAIL_ROUTES: ReadonlySet<string> = new Set(['users:list', 'billing:orders', 'nodes:nodes', 'nodes:servers', 'plans'])

export function isDetailRoute(module: ModuleKey, tab: string | null, rest: readonly string[]): boolean {
  return rest.length > 0 && DETAIL_ROUTES.has(tab ? `${module}:${tab}` : module)
}

/** 全幅模块（见 ModuleDef.fullBleed） */
export const isFullBleed = (module: ModuleKey): boolean => MODULES[module].fullBleed === true

/** 页面自己画页头的模块（见 ModuleDef.ownHead） */
export const hasOwnHead = (module: ModuleKey): boolean => MODULES[module].ownHead === true

// ⌘K 里的深链：[模块, 页签, 能在这一页做的事]，名称按后端真实能力（换发订阅链接而不是「更换订阅地址」）
const PALETTE_EXTRAS: ReadonlyArray<readonly [ModuleKey, string | null, string]> = [
  ['users', 'list', '重置密码 / 调整余额 / 换发订阅链接'],
  ['users', 'bulk', '批量生成用户 / 群发邮件 / 导出'],
  ['plans', null, '新建套餐 / 价格 / 线路 / 版本'],
  ['billing', 'orders', '人工开单 / 标记已支付'],
  ['billing', 'adjust', '收入调整登记与冲销'],
  ['billing', 'commission', '提现审核 / 打款'],
  ['marketing', 'signup', '注册试用 / 邀请码上限'],
  ['nodes', 'nodes', 'REALITY 密钥 / 吊销身份'],
  ['nodes', 'servers', '安装命令 / 安装令牌'],
  ['nodes', 'subscription', '订阅模板 / 订阅域名'],
  ['system', 'templates', '实发测试信'],
  ['security', 'risk', '共享 IP 聚类 / 设备策略'],
  ['security', 'trace', 'IP 访问排行 / 订阅更新排行 / 账号综合排行'],
  ['marketing', 'protect', '人机验证 / 邮箱后缀'],
]

const isModule = (value: string): value is ModuleKey => Object.hasOwn(MODULES, value)

interface AdminRoute {
  module: ModuleKey
  tab: string | null
  /** 模块（与标签）之后剩下的路径段，已 URI 解码，交给页面自己解释（如 #/users/list/<用户 id>） */
  rest: string[]
  /** 地址不规范（未知模块、未知标签、缺标签、空段），外框应 replace 成 canonical */
  canonical: string
}

/** 模块的规范地址：给的标签不认得或没给时取第一个标签。 */
export function modulePath(module: ModuleKey, tab?: string | null): string {
  const tabs = MODULES[module].tabs
  if (!tabs) return `/${module}`
  const chosen = tabs.find(([k]) => k === tab)?.[0] ?? tabs[0]![0]
  return `/${module}/${chosen}`
}

function decodeSegments(segments: string[]): string[] | null {
  try {
    return segments.map((s) => decodeURIComponent(s))
  } catch {
    return null
  }
}

/**
 * #/users/list/abc → { module: 'users', tab: 'list', rest: ['abc'] }。
 * 规范化只作用于模块与标签：未知模块落到仪表盘，缺标签补默认标签，
 * 未知标签连同其后的段一起丢掉（那些段是相对于一个不存在的标签的）；
 * 合法地址后面的 rest 原样保留，只去掉空段并重新编码。
 */
export function resolveRoute(path: string): AdminRoute {
  if (path === '/nodes/products') return { module: 'plans', tab: null, rest: [], canonical: '/plans' }
  let [, head = '', ...tail] = path.split('/')
  const moved = LEGACY_TABS[`${head}/${tail[0] ?? ''}`]
  if (moved) {
    const [newHead = '', newTab = ''] = moved.split('/')
    head = newHead
    tail = [newTab, ...tail.slice(1)]
  }
  if (!isModule(head)) return { module: 'dash', tab: null, rest: [], canonical: '/dash' }
  const module = head
  const tabs = MODULES[module].tabs
  let tab: string | null = null
  let restRaw = tail
  if (tabs) {
    const [want = '', ...after] = tail
    if (tabs.some(([k]) => k === want)) {
      tab = want
      restRaw = after
    } else {
      tab = tabs[0]![0]
      restRaw = []
    }
  }
  const rest = decodeSegments(restRaw.filter((s) => s !== '')) ?? []
  const base = tab ? `/${module}/${tab}` : `/${module}`
  const canonical = [base, ...rest.map((s) => encodeURIComponent(s))].join('/')
  return { module, tab, rest, canonical }
}

export interface PaletteItem {
  key: string
  /** 左侧小标签：「模块」或「页面」；后续实体搜索加「用户」「订单」「节点」 */
  kind: string
  title: string
  /** 右侧灰字：模块所属分组，或深链能做的事 */
  sub: string
  /** 标题用等宽字（邮箱、订单号、节点名这类实体） */
  mono?: boolean
  module: ModuleKey
  tab: string | null
}

export interface PaletteGroup {
  label: string
  items: PaletteItem[]
}

const PAGE_LIMIT = 8

/**
 * ⌘K 候选，按组给出（设计稿：空查询只有「快速跳转」一组，列全部模块；
 * 有查询时「页面」一组列匹配的模块、「模块 › 页签」与深链）。
 * 实体搜索（用户 / 订单 / 节点）由调用方追加分组，不在这里。
 */
export function paletteGroups(query: string): PaletteGroup[] {
  const modules: PaletteItem[] = (Object.entries(MODULES) as [ModuleKey, ModuleDef][]).map(([key, def]) => ({
    key,
    kind: '模块',
    title: def.title,
    sub: def.group,
    module: key,
    tab: null,
  }))
  const q = query.trim().toLowerCase()
  if (!q) return [{ label: '快速跳转', items: modules }]

  const pages: PaletteItem[] = [...modules]
  for (const [key, def] of Object.entries(MODULES) as [ModuleKey, ModuleDef][]) {
    def.tabs?.forEach(([tab, title]) => pages.push({ key: `${key}/${tab}`, kind: '页面', title: `${def.title} › ${title}`, sub: def.group, module: key, tab }))
  }
  PALETTE_EXTRAS.forEach(([module, tab, sub]) => {
    const def = MODULES[module]
    const tabTitle = tab ? def.tabs?.find(([k]) => k === tab)?.[1] : null
    pages.push({ key: `x:${sub}`, kind: '页面', title: tabTitle ? `${def.title} › ${tabTitle}` : def.title, sub, module, tab })
  })
  const hits = pages.filter((item) => `${item.title} ${item.sub}`.toLowerCase().includes(q)).slice(0, PAGE_LIMIT)
  return hits.length ? [{ label: '页面', items: hits }] : []
}
