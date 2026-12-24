import { matchPath, parseHash } from '../core/router'

export const INVITE_STORAGE_KEY = 'pandora-invite'

interface Env {
  location: Pick<Location, 'search' | 'pathname' | 'hash'>
  history: Pick<History, 'replaceState'>
  storage: Pick<Storage, 'getItem' | 'setItem'> | null
}

function sessionStore(): Env['storage'] {
  try {
    return window.sessionStorage
  } catch {
    return null
  }
}

const browserEnv = (): Env => ({ location: window.location, history: window.history, storage: sessionStore() })

/**
 * 邀请链接用 /?invite= 而不是 /r/CODE（两段路径会撞订阅通配，契约 1.1）。
 * 读到就存起来并从地址栏抹掉，返回邀请码；没有返回 null。
 */
export function takeInviteFromUrl(env: Env = browserEnv()): string | null {
  const params = new URLSearchParams(env.location.search)
  const raw = params.get('invite')?.trim()
  if (!raw) return null
  const code = raw.toUpperCase()
  try {
    env.storage?.setItem(INVITE_STORAGE_KEY, code)
  } catch {
    // 存不进去也照样预填本次
  }
  params.delete('invite')
  const rest = params.toString()
  env.history.replaceState(null, '', `${env.location.pathname}${rest ? `?${rest}` : ''}${env.location.hash}`)
  return code
}

export function readStoredInvite(env: Env = browserEnv()): string | null {
  try {
    return env.storage?.getItem(INVITE_STORAGE_KEY) ?? null
  } catch {
    return null
  }
}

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

function localStore(): LandingEnv['storage'] {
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

/**
 * 访客落地时记下来源：来路网站的主机名（本站内跳转不算）、链接上的渠道标记 ?from=（没有时认 utm_source）、邀请码 ?invite=。
 * 以第一次带着来源的落地为准，30 天内后来的不覆盖；什么来源都没有的落地不记。要在 takeInviteFromUrl 抹掉邀请码之前调。
 */
export function recordLanding(env: LandingEnv = browserLandingEnv(), now: number = Date.now()): void {
  if (readLanding(env, now)) return
  const params = new URLSearchParams(env.location.search)
  const channel = (params.get('from') ?? params.get('utm_source') ?? '').trim().toLowerCase()
  const invite = (params.get('invite') ?? '').trim().toUpperCase()
  const landing: Landing = { landed_at: new Date(now).toISOString() }
  const host = referrerHost(env.referrer, env.location.hostname)
  if (host) landing.referrer_host = host
  if (CHANNEL_RE.test(channel)) landing.channel = channel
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

/**
 * 账号安全页生成的快捷登录链接（契约用户端-10）：相对入口页解析，用户端在子路径下也成立；
 * 不用 /q/<token>，两段式路径会撞订阅通配，令牌放 fragment 也不进访问日志与 Referer。
 */
export function quickLoginLink(token: string, base: string = window.location.href): string {
  return new URL(`./#/quick-login/${encodeURIComponent(token)}`, base).href
}

/** #/quick-login/<token> → token；其它地址返回 null。 */
export function quickLoginTokenFromHash(hash: string): string | null {
  return matchPath('/quick-login/:token', parseHash(hash).path)?.token ?? null
}

/** 邮件登录链接 <用户端根>/#/mail-login/<token>：令牌放 fragment，不进访问日志与 Referer。#/mail-login/<token> → token；其它返回 null。 */
export function mailLoginTokenFromHash(hash: string): string | null {
  return matchPath('/mail-login/:token', parseHash(hash).path)?.token ?? null
}

/** 用户粘贴的可能是整条链接，也可能只是令牌。 */
export function quickLoginTokenFromInput(input: string): string | null {
  const text = input.trim()
  if (!text) return null
  const hashAt = text.indexOf('#')
  if (hashAt >= 0) return quickLoginTokenFromHash(text.slice(hashAt))
  return /^[A-Za-z0-9_-]+$/.test(text) ? text : null
}

/** 登录、注册页的地址（首页片段里的链接也指向它们：panel/internal/pkg/webapp/home.go） */
export const LOGIN_PATH = '/login'
export const REGISTER_PATH = '/register'

/** hash 路径 → 登录页的哪个页签：/login → 'login'，/register → 'reg'，其它 null */
export function authTabFromPath(path: string): 'login' | 'reg' | null {
  if (path === LOGIN_PATH) return 'login'
  if (path === REGISTER_PATH) return 'reg'
  return null
}

/** 地址没有页面（'' / '#' / '#/' 解析出的路径都是 /）：未登录时这里显示首页 */
export const isHomePath = (path: string): boolean => path === '/'
