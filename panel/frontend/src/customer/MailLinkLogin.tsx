import { useEffect, useState, type FormEvent } from 'react'
import { z } from 'zod'
import { isApiError } from '../core/api-error'
import type { ApiClient } from '../core/api'
import { isChallenge, loginResultSchema, type SecondFactorChallenge } from '../core/second-factor'
import type { TokenStore } from '../core/token'
import { useRuntime } from '../shell/runtime'
import { Input } from '../ui/Input'
import { useCaptcha } from '../ui/Captcha'
import { CaptchaSlot, FORM, FormError, LINE, LinkButton, SubpageHead } from './auth-ui'
import { Btn } from './kit/Btn'
import { Icon } from './kit/Icon'
import { useSiteName } from './appearance'
import { useSignupConfig } from './queries'

const startSchema = z.object({ ok: z.literal(true), message: z.string() })
const loginSchema = loginResultSchema(z.object({ access_token: z.string().min(1) }))

const message = (err: unknown, fallback: string) => (isApiError(err) ? err.message : fallback)

/**
 * POST v1/auth/mail-link/login：邮件里的 token 换访问令牌。账号开了两步验证时不发令牌，返回第二步的凭证：
 * 邮件里的 token 这时已经用掉，凭证只在本页内存里，5 分钟内输对动态码才登录得上。
 */
export async function consumeMailLogin(api: ApiClient, tokens: TokenStore, token: string): Promise<SecondFactorChallenge | null> {
  const out = await api.post('v1/auth/mail-link/login', loginSchema, { auth: false, withCookies: true, body: { token } })
  if (isChallenge(out)) return out
  tokens.set(out.access_token)
  return null
}

/** 开了人机验证时，与找回密码第 1 步同口径：发信前先过人机验证（action 为 mail_login，与后端一致）。 */
export function MailLinkLoginForm({
  initialEmail,
  initialError,
  onBack,
}: {
  initialEmail: string
  initialError: string | null
  onBack: () => void
}) {
  const { api } = useRuntime()
  const signup = useSignupConfig()
  const siteName = useSiteName()
  const cap = useCaptcha(signup.data?.captcha ?? null)
  const [email, setEmail] = useState(initialEmail)
  const [error, setError] = useState<string | null>(initialError)
  const [captchaError, setCaptchaError] = useState<string | null>(null)
  const [sent, setSent] = useState(false)
  const [cool, setCool] = useState(0)
  const [busy, setBusy] = useState(false)

  const cooling = cool > 0
  useEffect(() => {
    if (!cooling) return
    const id = window.setInterval(() => {
      setCool((n) => (n <= 1 ? 0 : n - 1))
    }, 1000)
    return () => window.clearInterval(id)
  }, [cooling])

  const changeEmail = () => {
    setSent(false)
    setError(null)
    setCaptchaError(null)
  }

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(email.trim())) {
      if (!sent) return setError('请输入有效邮箱')
      return
    }
    setBusy(true)
    setError(null)
    setCaptchaError(null)
    // 没开人机验证时拿到空串；拿不到（没完成、加载失败）时显示原因并停在这一步。
    const captchaToken = await cap.getToken('mail_login').catch((e: unknown) => {
      setBusy(false)
      setCaptchaError(e instanceof Error ? e.message : String(e))
      return null
    })
    if (captchaToken === null) return
    try {
      const body: { email: string; captcha_token?: string } = { email: email.trim() }
      if (captchaToken) body.captcha_token = captchaToken
      await api.post('v1/auth/mail-link/start', startSchema, { auth: false, body })
      setSent(true)
      setCool(60)
    } catch (err) {
      if (isApiError(err) && err.fields.captcha) setCaptchaError(err.fields.captcha)
      else setError(message(err, '发送失败，请稍后重试'))
    } finally {
      // 令牌一次性：不论成败都换一个，重新发送时要重新过人机验证
      cap.reset()
      setBusy(false)
    }
  }

  if (!sent) {
    return (
      <>
        <SubpageHead title="用邮件链接登录" onBack={onBack}>
          不用密码，点开邮件里的链接就登录。
        </SubpageHead>
        <form className={FORM} onSubmit={submit} noValidate>
          <Input label="邮箱" type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} error={error ?? undefined} hint={LINE} />
          <CaptchaSlot element={cap.element} error={captchaError} />
          <Btn type="submit" full busy={busy}>
            发送登录链接
          </Btn>
          <FormError>{cap.element ? null : captchaError}</FormError>
        </form>
      </>
    )
  }

  return (
    <div className="animate-enter pt-2 text-center">
      <span className="mx-auto mb-4 grid size-14 place-items-center rounded-full bg-brand-soft text-brand">
        <Icon name="mail" size={26} />
      </span>
      {/* 只让标题与说明进读屏的播报区：重发按钮的倒数每秒都变，放进去会一直念 */}
      <div role="status">
        <SubpageHead title="去邮箱点开链接">
          如果 <b>{email.trim()}</b> 已注册，会收到 {siteName} 的邮件，15 分钟内有效。没看到就翻翻垃圾邮件。
        </SubpageHead>
      </div>
      <form className={FORM} onSubmit={submit} noValidate>
        <CaptchaSlot element={cap.element} error={captchaError} />
        <Btn type="submit" tone="soft" full busy={busy} disabled={cooling}>
          {cooling ? `${cool} 秒后可以重发` : '重新发送'}
        </Btn>
        <FormError>{error ?? (cap.element ? null : captchaError)}</FormError>
      </form>
      <div className="mt-4 flex justify-center gap-6">
        <LinkButton onClick={changeEmail}>换个邮箱</LinkButton>
        <LinkButton onClick={onBack}>返回登录</LinkButton>
      </div>
    </div>
  )
}
