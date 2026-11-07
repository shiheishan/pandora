// 用户列表的高级筛选：地址里的写法（短键）、发给后端的 filter JSON、已选条件的文字。纯函数，不依赖 React。
// 后端 GET v1/users 只认一个 `filter` 参数（JSON，字段见 identity 的 usersFilterRequest）；
// 搜索词、账号状态、用户组三项在工具栏里，这里管其余的身份类条件。

/** 发给后端的 filter（字段与 Go 的 usersFilterRequest 一一对应，省了就是不筛） */
export interface UserFilterBody {
  q?: string
  status?: string[]
  group_id?: string
  sub_state?: 'active' | 'expired' | 'none'
  email_verified?: boolean
  email_domain?: string
  /** RFC 3339，区间 [from, to) */
  created_from?: string
  created_to?: string
  last_login_from?: string
  last_login_to?: string
  never_logged_in?: boolean
  has_referrer?: boolean
  referrer?: string
  invitees_min?: number
  has_note?: boolean
  note?: string
  /** 当前订阅的套餐 */
  plan_id?: string
  /** 当前订阅的到期时间，RFC 3339，区间 [from, to) */
  expire_from?: string
  expire_to?: string
  /** 是否领过注册试用 */
  trial?: boolean
  /** 可用余额闭区间，整数分 */
  balance_min?: number
  balance_max?: number
}

/**
 * 高级筛选在地址里的短键：
 * ev 邮箱已验证（1/0）、ed 邮箱域名、cf/ct 注册日期起止、lf/lt 最近登录日期起止、nl 从没登录过（1）、
 * hr 有无邀请人（1/0）、rf 邀请人邮箱或 ID、im 邀请人数不少于、hn 有无备注（1/0）、nt 备注包含；
 * pl 当前订阅的套餐 ID、ef/et 当前订阅到期日期起止、tr 是否领过注册试用（1/0）、bn/bx 余额下限与上限（元）
 */
export const ADV_KEYS = ['ev', 'ed', 'cf', 'ct', 'lf', 'lt', 'nl', 'hr', 'rf', 'im', 'hn', 'nt', 'pl', 'ef', 'et', 'tr', 'bn', 'bx'] as const
export type AdvKey = (typeof ADV_KEYS)[number]
export type AdvState = Partial<Record<AdvKey, string>>

const TEXT_MAX = 200
const DOMAIN_MAX = 253
export const INVITEES_MAX = 1_000_000

const YMD = /^(\d{4})-(\d{2})-(\d{2})$/
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
/** 金额（元）：最多 9 位整数、最多 2 位小数，不带前导零 */
const YUAN = /^(0|[1-9]\d{0,8})(\.\d{1,2})?$/

/** 元 → 整数分（按字符串算，不经浮点）；调用前要已过 YUAN */
export function yuanToCents(yuan: string): number {
  const [whole = '0', frac = ''] = yuan.split('.')
  return Number(whole) * 100 + Number(frac.padEnd(2, '0'))
}

/** 合法的 YYYY-MM-DD（含「2 月 30 日」这种不存在的日子要判错） */
export function isYmd(v: string): boolean {
  const m = YMD.exec(v)
  if (!m) return false
  const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])]
  const date = new Date(y, mo - 1, d)
  return date.getFullYear() === y && date.getMonth() === mo - 1 && date.getDate() === d
}

/** 校验并规整某一项的取值（地址、输入框共用）；不合法返回 undefined */
export function cleanAdv(key: AdvKey, raw: string): string | undefined {
  switch (key) {
    case 'ev':
    case 'hr':
    case 'hn':
      return raw === '1' || raw === '0' ? raw : undefined
    case 'nl':
      return raw === '1' ? raw : undefined
    case 'cf':
    case 'ct':
    case 'lf':
    case 'lt':
    case 'ef':
    case 'et':
      return isYmd(raw) ? raw : undefined
    case 'tr':
      return raw === '1' || raw === '0' ? raw : undefined
    case 'pl':
      return UUID.test(raw) ? raw.toLowerCase() : undefined
    case 'bn':
    case 'bx':
      return YUAN.test(raw.trim()) ? raw.trim() : undefined
    case 'im':
      return /^[1-9]\d{0,6}$/.test(raw) && Number(raw) <= INVITEES_MAX ? raw : undefined
    case 'ed': {
      const v = raw.trim().replace(/^@/, '').toLowerCase()
      return v && v.length <= DOMAIN_MAX && /^[a-z0-9.-]+$/.test(v) ? v : undefined
    }
    default: {
      const v = raw.trim()
      return v && v.length <= TEXT_MAX ? v : undefined
    }
  }
}

/**
 * 从地址的查询串读出高级筛选；不认识或不合法的值当没写。
 * 手改地址可能写出互相矛盾的组合（后端对它们回 422），读出时按「具体条件让位于概括条件」去掉多余的一边：
 * 从没登录过 > 登录日期；没有邀请人 > 邀请人内容；没有备注 > 备注内容；起止日期倒置时去掉终点
 */
export function parseAdv(query: URLSearchParams): AdvState {
  const adv: AdvState = {}
  for (const key of ADV_KEYS) {
    const raw = query.get(key)
    const v = raw === null ? undefined : cleanAdv(key, raw)
    if (v !== undefined) adv[key] = v
  }
  if (adv.nl) {
    delete adv.lf
    delete adv.lt
  }
  if (adv.hr === '0') delete adv.rf
  if (adv.hn === '0') delete adv.nt
  if (adv.cf && adv.ct && adv.cf > adv.ct) delete adv.ct
  if (adv.lf && adv.lt && adv.lf > adv.lt) delete adv.lt
  if (adv.ef && adv.et && adv.ef > adv.et) delete adv.et
  if (adv.bn && adv.bx && yuanToCents(adv.bn) > yuanToCents(adv.bx)) delete adv.bx
  return adv
}

/** 写回地址的查询串：没填的键写 undefined（navigate 会省掉） */
export function advQuery(adv: AdvState): Record<AdvKey, string | undefined> {
  const out = {} as Record<AdvKey, string | undefined>
  for (const key of ADV_KEYS) out[key] = adv[key] || undefined
  return out
}

/**
 * 改某几项，并维持互相约束，让页面上点不出矛盾的组合（后端对矛盾组合回 422）：
 * 「从没登录过」与登录日期互斥；「没有邀请人」「没有备注」不能再带内容；起止日期、余额上下限不倒置（动哪边就把另一边拉齐）
 */
export function patchAdv(adv: AdvState, patch: Partial<Record<AdvKey, string | undefined>>): AdvState {
  const next: AdvState = { ...adv }
  for (const key of ADV_KEYS) {
    if (!(key in patch)) continue
    const v = patch[key]
    if (v) next[key] = v
    else delete next[key]
  }
  const set = (key: AdvKey) => key in patch && !!patch[key]
  if (set('nl')) {
    delete next.lf
    delete next.lt
  }
  if (set('lf') || set('lt')) delete next.nl
  if (set('hr') && next.hr === '0') delete next.rf
  if (set('rf') && next.hr === '0') delete next.hr
  if (set('hn') && next.hn === '0') delete next.nt
  if (set('nt') && next.hn === '0') delete next.hn
  for (const [from, to] of [['cf', 'ct'], ['lf', 'lt'], ['ef', 'et']] as const) {
    const a = next[from]
    const b = next[to]
    if (a && b && a > b) {
      if (set(from)) next[to] = a
      else next[from] = b
    }
  }
  if (next.bn && next.bx && yuanToCents(next.bn) > yuanToCents(next.bx)) {
    if (set('bn')) next.bx = next.bn
    else next.bn = next.bx
  }
  return next
}

export interface AdvChip {
  id: string
  label: string
  /** 点掉这个条件要清的键 */
  keys: AdvKey[]
}

function range(prefix: string, from: string | undefined, to: string | undefined): string {
  if (from && to) return from === to ? `${prefix} ${from}` : `${prefix} ${from} ~ ${to}`
  return from ? `${prefix} ${from} 起` : `${prefix} ${to} 前`
}

/** 已选条件，一个条件一枚（日期区间、余额区间各算一个）；planName 把套餐 ID 换成名字，查不到写「指定套餐」 */
export function advChips(adv: AdvState, planName?: (id: string) => string | undefined): AdvChip[] {
  const chips: AdvChip[] = []
  const add = (id: string, label: string, keys: AdvKey[]) => chips.push({ id, label, keys })
  if (adv.ev) add('ev', adv.ev === '1' ? '邮箱已验证' : '邮箱未验证', ['ev'])
  if (adv.ed) add('ed', `邮箱域名 ${adv.ed}`, ['ed'])
  if (adv.cf || adv.ct) add('created', range('注册', adv.cf, adv.ct), ['cf', 'ct'])
  if (adv.nl) add('nl', '从没登录过', ['nl'])
  if (adv.lf || adv.lt) add('login', range('最近登录', adv.lf, adv.lt), ['lf', 'lt'])
  if (adv.hr) add('hr', adv.hr === '1' ? '有邀请人' : '没有邀请人', ['hr'])
  if (adv.rf) add('rf', `邀请人含「${adv.rf}」`, ['rf'])
  if (adv.im) add('im', `邀请人数 ≥ ${adv.im}`, ['im'])
  if (adv.hn) add('hn', adv.hn === '1' ? '有备注' : '没有备注', ['hn'])
  if (adv.nt) add('nt', `备注含「${adv.nt}」`, ['nt'])
  if (adv.pl) add('pl', `套餐 ${planName?.(adv.pl) ?? '指定套餐'}`, ['pl'])
  if (adv.ef || adv.et) add('expire', range('到期', adv.ef, adv.et), ['ef', 'et'])
  if (adv.tr) add('tr', adv.tr === '1' ? '领过试用' : '没领过试用', ['tr'])
  if (adv.bn || adv.bx) {
    const label = adv.bn && adv.bx ? `余额 ${adv.bn} ~ ${adv.bx} 元` : adv.bn ? `余额 ≥ ${adv.bn} 元` : `余额 ≤ ${adv.bx} 元`
    add('balance', label, ['bn', 'bx'])
  }
  return chips
}

/** 本地时区某天零点的时刻（RFC 3339，UTC 表示） */
function dayStart(ymd: string, plusDays = 0): string {
  const m = YMD.exec(ymd)!
  return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]) + plusDays).toISOString()
}

/** 高级筛选 → filter JSON 里对应的字段。结束日期含当天，所以发「次日零点」（后端区间不含右端） */
export function advBody(adv: AdvState): UserFilterBody {
  const body: UserFilterBody = {}
  if (adv.ev) body.email_verified = adv.ev === '1'
  if (adv.ed) body.email_domain = adv.ed
  if (adv.cf) body.created_from = dayStart(adv.cf)
  if (adv.ct) body.created_to = dayStart(adv.ct, 1)
  if (adv.lf) body.last_login_from = dayStart(adv.lf)
  if (adv.lt) body.last_login_to = dayStart(adv.lt, 1)
  if (adv.nl) body.never_logged_in = true
  if (adv.hr) body.has_referrer = adv.hr === '1'
  if (adv.rf) body.referrer = adv.rf
  if (adv.im) body.invitees_min = Number(adv.im)
  if (adv.hn) body.has_note = adv.hn === '1'
  if (adv.nt) body.note = adv.nt
  if (adv.pl) body.plan_id = adv.pl
  if (adv.ef) body.expire_from = dayStart(adv.ef)
  if (adv.et) body.expire_to = dayStart(adv.et, 1)
  if (adv.tr) body.trial = adv.tr === '1'
  if (adv.bn) body.balance_min = yuanToCents(adv.bn)
  if (adv.bx) body.balance_max = yuanToCents(adv.bx)
  return body
}

/** GET v1/users 的 filter 参数；没有任何条件就不带 */
export function filterParam(body: UserFilterBody): string | undefined {
  return Object.keys(body).length > 0 ? JSON.stringify(body) : undefined
}
