// 用户端登录与注册共用的请求、响应 schema 与错误文案（从 AuthPage.tsx 拆出）

import { z } from 'zod'
import { isApiError } from '../core/api-error'
import type { ApiClient } from '../core/api'
import { isChallenge, loginResultSchema, type SecondFactorChallenge } from '../core/second-factor'
import type { TokenStore } from '../core/token'
import type { CaptchaConfig } from '../ui/Captcha'

export const MAIL_FACTOR_EXPIRED = '验证已超时。邮件里的登录链接只能用一次，请重新获取'

export const tokenSchema = z.object({ access_token: z.string().min(1) })

const loginSchema = loginResultSchema(tokenSchema)

export const registerStartSchema = z.object({
  registration_token: z.string(),
  verification_required: z.boolean(),
  dev_code: z.string().optional(),
})

export const registerCompleteSchema = z.object({ user_id: z.string(), email: z.string() })

export const message = (err: unknown, fallback: string) => (isApiError(err) ? err.message : fallback)

/**
 * 邮箱密码登录并写令牌；注册完成后也走它（complete 不签发令牌）。开了人机验证时带上 action 为 login 的令牌。
 * 账号开了两步验证时不发令牌，返回第二步的凭证。
 */
export async function loginWithPassword(api: ApiClient, tokens: TokenStore, email: string, password: string, captchaToken = '', signal?: AbortSignal): Promise<SecondFactorChallenge | null> {
  const body: { email: string; password: string; captcha_token?: string } = { email, password }
  if (captchaToken) body.captcha_token = captchaToken
  const out = await api.post('v1/auth/login', loginSchema, { auth: false, withCookies: true, body, signal })
  if (isChallenge(out)) return out
  tokens.set(out.access_token)
  return null
}

/**
 * 刚注册或刚重设密码后，用手上的新密码顺手登录（重设后直接登录是 xiaobai 12-24 定）。走的就是口令登录，失败次数、两步验证都照常算。
 * null 是已登录；凭证是还差两步验证；字符串是没登上、要他自己登的后半句——密码已经设好了，所以不抛错。
 * signal 在用户离开这张表单时中止（auth-ui.tsx 的 useLeaveSignal）：他可能转头去登录另一个账号，晚到的响应会把那个账号的令牌和 cookie 盖掉。
 * 中止后也返回字符串：调用方先判 null（登录成功后表单跟着卸载，信号也会中止），再看 signal 决定要不要动页面。
 * v3 无感再取一次 login 令牌；v2 / Turnstile 的令牌在第 1 步已用掉，要他再解一次，不发请求。
 */
export async function signInAfterSet(
  api: ApiClient,
  tokens: TokenStore,
  captcha: CaptchaConfig | null,
  getToken: (action: string) => Promise<string>,
  email: string,
  password: string,
  signal: AbortSignal,
): Promise<SecondFactorChallenge | string | null> {
  const needCaptcha = '请完成人机验证后登录。'
  if (captcha && captcha.provider !== 'recaptcha_v3') return needCaptcha
  const captchaToken = captcha ? await getToken('login').catch(() => '') : ''
  try {
    return await loginWithPassword(api, tokens, email, password, captchaToken, signal)
  } catch (err) {
    if (isApiError(err) && err.fields.captcha) return needCaptcha
    // 之前输错太多次还在暂停期：照实说要等，不然他会以为新密码没生效
    return isApiError(err) && err.status === 429 ? `但暂时不能登录：${err.message}。` : '请登录。'
  }
}

/** POST v1/auth/quick-login：令牌一次性、60 秒有效；响应不含 token_type。 */
export async function consumeQuickLogin(api: ApiClient, tokens: TokenStore, token: string): Promise<void> {
  const out = await api.post('v1/auth/quick-login', tokenSchema, { auth: false, withCookies: true, body: { token } })
  tokens.set(out.access_token)
}
