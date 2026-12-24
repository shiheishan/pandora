import { resolveApiUrl } from '../../core/api'
import { browserStorage } from '../../core/storage'
import type { AppRuntime } from '../../shell/runtime'
import { hasServerHome } from '../home'
import { channelOf } from '../landing'
import type { WireBatch } from './events'
import { pageOf, sameView, type PageView } from './page'
import { createTracker, type SendResult, type TrackInput } from './tracker'

// 站内行为记录在浏览器里的接线（后端 behavior 模块）：落地记一次，之后每换一个页面记一次，攒成小批发给 v1/behavior。
// 不在首屏包里：main.tsx 落地时按需加载本文件。记的只有页面代号、渠道标记与订阅 / 套餐 / 订单的编号，
// 不记地址原文、输入内容与任何令牌；后台没开记录时第一次上报就得知，之后这次访问不再发。

export const VISITOR_STORAGE_KEY = 'pandora-visitor'

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/

/** 随机生成一个 uuid（v4）；老一点的浏览器没有 randomUUID 时用随机字节拼 */
function randomId(source: Pick<Crypto, 'getRandomValues'> & Partial<Pick<Crypto, 'randomUUID'>>): string {
  if (source.randomUUID) return source.randomUUID()
  const b = source.getRandomValues(new Uint8Array(16))
  b[6] = (b[6]! & 0x0f) | 0x40
  b[8] = (b[8]! & 0x3f) | 0x80
  const hex = Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}

/**
 * 访客号：这个浏览器里随机生成的一个编号，存在 localStorage，用来把同一个浏览器的几次访问连起来。
 * 它不是账号：清存储、开无痕、换设备都会换一个。存储不可用时每次打开页面现生成一个（只连得起这一次访问）。
 */
export function visitorId(
  storage: Pick<Storage, 'getItem' | 'setItem'> | null,
  source: Pick<Crypto, 'getRandomValues'> & Partial<Pick<Crypto, 'randomUUID'>>,
): string {
  try {
    const saved = storage?.getItem(VISITOR_STORAGE_KEY)
    if (saved && UUID_RE.test(saved)) return saved
  } catch {
    // 读不了就当没有
  }
  const id = randomId(source)
  try {
    storage?.setItem(VISITOR_STORAGE_KEY, id)
  } catch {
    // 存不进去：这次访问照用，下次再生成
  }
  return id
}

/**
 * 令牌是哪个账号的：只用来比较「还是不是同一个人」（攒着的事件不能搭上另一个账号的令牌），不拿来干别的。
 * 访问令牌是 JWT，账号在载荷的 sub 里（后端 pkg/jwtx 的 Claims；守卫是 Go 的 TestBehaviorReportRealPath）。
 * 读不出来（以后换了令牌格式）就拿整枚令牌当答案：那样每次换新令牌都算换了人，只会多丢几条，不会记错人。
 */
export function accountOf(token: string | null): string | null {
  if (token === null) return null
  try {
    const payload = token.split('.')[1] ?? ''
    const sub = (JSON.parse(atob(payload.replace(/-/g, '+').replace(/_/g, '/'))) as { sub?: unknown }).sub
    if (typeof sub === 'string' && sub !== '') return sub
  } catch {
    // 不是 JWT：走下面
  }
  return token
}

/** 落地时在首屏抓下的东西（main.tsx），记录的代码加载到以后才用 */
export interface LandingSeen {
  /** 还没抹掉邀请码的查询串 */
  search: string
  at: number
  /** 链接带着邀请码 */
  invite: boolean
  /** 链接带着快捷 / 邮件登录令牌 */
  urlLogin: boolean
}

/** 落地事件：code 是链接上的渠道标记（?from=，没带就没有），value 为 1 表示链接带着邀请码 */
export function landingEvent(seen: Pick<LandingSeen, 'search' | 'at' | 'invite'>): TrackInput {
  const event: TrackInput = { kind: 'landing', at: seen.at }
  const channel = channelOf(seen.search)
  if (channel) event.code = channel
  if (seen.invite) event.value = 1
  return event
}

// 不经 api 客户端（同 shell/crash-send.ts）：记录不该触发 401 刷新与登出、人机验证弹窗和「被拦截」弹窗
async function send(batch: WireBatch, token: string | null): Promise<SendResult> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  if (token) headers.Authorization = `Bearer ${token}`
  const res = await fetch(resolveApiUrl('v1/behavior', document.baseURI), {
    method: 'POST',
    headers,
    body: JSON.stringify(batch),
    // 同 runtime.tsx 的 sameOriginCookies：开发构建经 Amp 预览要带预览的 cookie，正式构建不带
    credentials: import.meta.env.DEV ? 'same-origin' : 'omit',
    // 页面收起或关掉时也尽量发完
    keepalive: true,
  })
  if (!res.ok) return { status: res.status }
  const body = (await res.json()) as { recording?: unknown }
  return { status: res.status, recording: body.recording !== false }
}

/** 开始记录：记下这次落地，之后跟着地址与登录状态记页面访问。整个页面只调一次 */
export function startTracking(runtime: Pick<AppRuntime, 'tokens' | 'session'>, seen: LandingSeen): void {
  const visitor = visitorId(browserStorage(), window.crypto)
  const tracker = createTracker({
    now: Date.now,
    visitor: () => visitor,
    token: () => runtime.tokens.get(),
    who: () => accountOf(runtime.tokens.get()),
    session: () => runtime.session.get(),
    send,
    setTimer: (run, ms) => window.setTimeout(run, ms),
    clearTimer: (handle) => window.clearTimeout(handle as number),
  })
  tracker.track(landingEvent(seen))

  const serverHome = hasServerHome()
  let last: PageView | null = null
  const look = () => {
    const now = pageOf(window.location.hash, { session: runtime.session.get(), invite: seen.invite, urlLogin: seen.urlLogin, serverHome })
    if (!now || sameView(last, now)) return
    last = now
    tracker.track({ kind: 'page_view', ...now })
  }
  window.addEventListener('hashchange', look)
  runtime.session.subscribe(() => {
    // 先让攒批的丢掉换人之前没发的，再记新状态下看到的页面
    tracker.sessionChanged()
    look()
  })
  look()

  // 切到后台、关掉、离开：手机上多半只有 visibilitychange，桌面关标签页两个都有，第二次时已经没有攒着的了
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'hidden') tracker.flush(true)
  })
  window.addEventListener('pagehide', () => tracker.flush(true))
}
