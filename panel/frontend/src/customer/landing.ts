/**
 * 访客落地来源（注册来源 user_signup_sources）：不在首屏包里，main.tsx 落地时同步抓下查询串与来路后按需加载本文件，
 * 注册表单提交第 2 步时再加载读取（首屏体积有预算，见 panel/web/app_test.go）。
 */

export const LANDING_STORAGE_KEY = 'pandora-landing'
/** 落地来源存多久：从落地到注册可能隔好几天，超过 30 天的当作没有 */
const LANDING_TTL_MS = 30 * 24 * 3600 * 1000

/** 访客第一次带着来源落地时记下的东西，注册完成时随请求交给后端（user_signup_sources，不记 IP、不记完整网址） */
export interface Landing {
  referrer_host?: string
  channel?: string
  invite_code?: string
  landed_at: string
}

interface LandingEnv {
  location: Pick<Location, 'search' | 'hostname'>
  referrer: string
  storage: Pick<Storage, 'getItem' | 'setItem' | 'removeItem'> | null
}

export function localStore(): LandingEnv['storage'] {
  try {
    return window.localStorage
  } catch {
    return null
  }
}

const browserLandingEnv = (): LandingEnv => ({ location: window.location, referrer: document.referrer, storage: localStore() })

const HOST_RE = /^[a-z0-9][a-z0-9.-]{0,252}$/
const IPV4_RE = /^[0-9.]+$/
const CHANNEL_RE = /^[a-z0-9][a-z0-9_.-]{0,31}$/
const INVITE_RE = /^[A-Z0-9]{1,32}$/

function referrerHost(referrer: string, ownHost: string): string | undefined {
  try {
    const url = new URL(referrer)
    if (url.protocol !== 'http:' && url.protocol !== 'https:') return undefined
    const host = url.hostname.toLowerCase().replace(/\.$/, '').replace(/^www\./, '')
    if (host === ownHost.toLowerCase().replace(/^www\./, '')) return undefined
    // 不记 IP：IPv4 的主机名丢掉；IPv6 带方括号与冒号，过不了 HOST_RE
    return HOST_RE.test(host) && !IPV4_RE.test(host) ? host : undefined
  } catch {
    return undefined
  }
}

/** 链接上的渠道标记：查询串里的 ?from=（没有时认 utm_source），转成小写；不合规的当没有。站内行为记录的落地事件也用它 */
export function channelOf(search: string): string | undefined {
  const params = new URLSearchParams(search)
  const channel = (params.get('from') ?? params.get('utm_source') ?? '').trim().toLowerCase()
  return CHANNEL_RE.test(channel) ? channel : undefined
}

/**
 * 访客落地时记下来源：来路网站的主机名（本站内跳转不算）、链接上的渠道标记 ?from=（没有时认 utm_source）、邀请码 ?invite=。
 * 以第一次带着来源的落地为准，30 天内后来的不覆盖；什么来源都没有的落地不记。要在 takeInviteFromUrl 抹掉邀请码之前调。
 */
export function recordLanding(env: LandingEnv = browserLandingEnv(), now: number = Date.now()): void {
  if (readLanding(env, now)) return
  const channel = channelOf(env.location.search)
  const invite = (new URLSearchParams(env.location.search).get('invite') ?? '').trim().toUpperCase()
  const landing: Landing = { landed_at: new Date(now).toISOString() }
  const host = referrerHost(env.referrer, env.location.hostname)
  if (host) landing.referrer_host = host
  if (channel) landing.channel = channel
  if (INVITE_RE.test(invite)) landing.invite_code = invite
  if (!landing.referrer_host && !landing.channel && !landing.invite_code) return
  try {
    env.storage?.setItem(LANDING_STORAGE_KEY, JSON.stringify(landing))
  } catch {
    // 存不进去就不记来源，不影响页面
  }
}

/** 读还在 30 天内的落地来源；没有、过期或存的东西读不懂都回 null */
export function readLanding(env: Pick<LandingEnv, 'storage'> = browserLandingEnv(), now: number = Date.now()): Landing | null {
  try {
    const raw = env.storage?.getItem(LANDING_STORAGE_KEY)
    if (!raw) return null
    const v = JSON.parse(raw) as Partial<Landing>
    const at = typeof v.landed_at === 'string' ? Date.parse(v.landed_at) : NaN
    if (!(now - at < LANDING_TTL_MS)) return null
    const out: Landing = { landed_at: new Date(at).toISOString() }
    if (typeof v.referrer_host === 'string' && HOST_RE.test(v.referrer_host)) out.referrer_host = v.referrer_host
    if (typeof v.channel === 'string' && CHANNEL_RE.test(v.channel)) out.channel = v.channel
    if (typeof v.invite_code === 'string' && INVITE_RE.test(v.invite_code)) out.invite_code = v.invite_code
    return out
  } catch {
    return null
  }
}

/** 注册成功后清掉：同一台设备上再注册的号不沿用上一个人的来源 */
export function clearLanding(env: Pick<LandingEnv, 'storage'> = browserLandingEnv()): void {
  try {
    env.storage?.removeItem(LANDING_STORAGE_KEY)
  } catch {
    // 删不掉就留着，30 天后自然过期
  }
}
