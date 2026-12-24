import { describe, expect, it, vi } from 'vitest'
import type { ApiClient } from '../core/api'
import { ApiError } from '../core/api-error'
import type { TokenStore } from '../core/token'
import { signInAfterSet } from './auth-requests'

describe('刚设好密码后直接登录：没登上也不能当成密码没设好', () => {
  const run = (reply: () => unknown, provider?: 'turnstile' | 'recaptcha_v3') => {
    const post = vi.fn<(path: string, schema: unknown, init: { body: unknown }) => Promise<unknown>>(async () => reply())
    const set = vi.fn()
    const captcha = provider ? { provider, site_key: 'k' } : null
    const left = signInAfterSet({ post } as unknown as ApiClient, { set } as unknown as TokenStore, captcha, async (action) => `tok-${action}`, 'a@example.test', 'new-pass-1', new AbortController().signal)
    return { left, post, set }
  }
  const fails = (status: number, message: string, fields = {}) => () => {
    throw new ApiError({ status, code: status === 429 ? 'rate_limited' : 'validation_failed', message, fields })
  }

  it('登上了写令牌；开着两步验证的只回凭证、不写令牌', async () => {
    const ok = run(() => ({ access_token: 't' }))
    expect(await ok.left).toBeNull()
    expect(ok.set).toHaveBeenCalledWith('t')
    const challenge = { two_factor_required: true as const, challenge: 'c', expires_in: 300 }
    const two = run(() => challenge)
    expect(await two.left).toEqual(challenge)
    expect(two.set).not.toHaveBeenCalled()
  })

  it('还在失败暂停期照实说要等，断网只说请登录', async () => {
    expect(await run(fails(429, '登录失败次数过多，请稍后再试')).left).toBe('但暂时不能登录：登录失败次数过多，请稍后再试。')
    expect(await run(() => { throw new Error('offline') }).left).toBe('请登录。')
  })

  it('Turnstile 的令牌用过了，不发注定失败的请求；v3 另取 login 令牌', async () => {
    const t = run(() => ({ access_token: 't' }), 'turnstile')
    expect(await t.left).toBe('请完成人机验证后登录。')
    expect(t.post).not.toHaveBeenCalled()
    const v3 = run(() => ({ access_token: 't' }), 'recaptcha_v3')
    expect(await v3.left).toBeNull()
    expect(v3.post.mock.calls[0]![2].body).toMatchObject({ captcha_token: 'tok-login' })
  })
})
