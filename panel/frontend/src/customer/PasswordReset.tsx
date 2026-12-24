import { useRef, useState, type FormEvent } from 'react'
import { z } from 'zod'
import { isApiError } from '../core/api-error'
import { passwordProblem } from '../core/password'
import type { SecondFactorChallenge } from '../core/second-factor'
import { useRuntime } from '../shell/runtime'
import { Input } from '../ui/Input'
import { PasswordInput } from '../ui/PasswordInput'
import { useCaptcha } from '../ui/Captcha'
import { useToast } from '../ui/Toast'
import { signInAfterSet } from './auth-requests'
import { CaptchaSlot, FORM, FormError, LINE, LinkButton, SubpageHead, useLeaveSignal } from './auth-ui'
import { CodeField } from './CodeField'
import { Btn } from './kit/Btn'
import { PasswordRules } from './PasswordRules'
import { useSignupConfig } from './queries'
import { failureText } from '../core/error-ref'

// ---------------------------------------------------------------------------
// 找回密码（契约 POST v1/auth/password-reset/start、/complete；用户 2026-10-07 定：邮件验证码，
// 重置后吊销该账号的全部登录，再在这台设备上直接登录（xiaobai 12-24 定）；没配邮件服务时 site-config.password_reset=false，入口不显示）。
// 第 1 步不论邮箱存不存在都回同一句话，不能借它探测邮箱（IAM-006）
// ---------------------------------------------------------------------------
const startSchema = z.object({
  expires_at: z.string(),
  message: z.string(),
  dev_code: z.string().optional(),
})
const completeSchema = z.object({ ok: z.literal(true) })

const message = failureText

export default function PasswordResetForm({
  initialEmail,
  onDone,
  onChallenge,
  onCancel,
}: {
  initialEmail: string
  /** 密码已改好但没能直接登录：回登录页，带上邮箱和一句说明 */
  onDone: (email: string, text: string) => void
  /** 密码已改好，账号开着两步验证：接着输动态码 */
  onChallenge: (email: string, c: SecondFactorChallenge) => void
  onCancel: () => void
}) {
  const { api, tokens } = useRuntime()
  const toast = useToast()
  const signup = useSignupConfig()
  const cap = useCaptcha(signup.data?.captcha ?? null)
  const [email, setEmail] = useState(initialEmail)
  const leaveSignal = useLeaveSignal()
  const passwordRef = useRef<HTMLInputElement>(null)
  const [started, setStarted] = useState<z.output<typeof startSchema> | null>(null)
  const [code, setCode] = useState('')
  const [password, setPassword] = useState('')
  const [errors, setErrors] = useState<{
    email?: string
    code?: string
    password?: string
    captcha?: string
  }>({})
  const [busy, setBusy] = useState(false)

  const start = async (event: FormEvent) => {
    event.preventDefault()
    if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(email.trim())) return setErrors({ email: '请输入有效邮箱' })
    setBusy(true)
    setErrors({})
    // 没开人机验证时拿到空串；拿不到（没完成、加载失败）时显示原因并停在这一步。
    const captchaToken = await cap.getToken('password_reset').catch((e: unknown) => {
      setBusy(false)
      setErrors({ captcha: e instanceof Error ? e.message : String(e) })
      return null
    })
    if (captchaToken === null) return
    try {
      const body: { email: string; captcha_token?: string } = { email: email.trim() }
      if (captchaToken) body.captcha_token = captchaToken
      const out = await api.post('v1/auth/password-reset/start', startSchema, {
        auth: false,
        body,
      })
      setStarted(out)
    } catch (err) {
      cap.reset()
      const nextErr: typeof errors = {}
      if (isApiError(err) && err.fields.captcha) nextErr.captcha = err.fields.captcha
      if (isApiError(err) && err.fields.email) nextErr.email = err.fields.email
      else if (!nextErr.captcha) nextErr.email = message(err, '发送失败，请稍后重试')
      setErrors(nextErr)
    } finally {
      setBusy(false)
    }
  }

  const complete = async (event: FormEvent) => {
    event.preventDefault()
    const next: typeof errors = {}
    if (!/^\d{6}$/.test(code)) next.code = '验证码为 6 位数字'
    const problem = passwordProblem(password)
    if (problem) next.password = problem
    if (next.code || next.password) return setErrors(next)
    setBusy(true)
    setErrors({})
    try {
      await api.post('v1/auth/password-reset/complete', completeSchema, {
        auth: false,
        body: { email: email.trim(), code, new_password: password },
      })
    } catch (err) {
      setBusy(false)
      if (isApiError(err) && err.fields.password) return setErrors({ password: err.fields.password })
      setErrors({
        code: isApiError(err) && err.fields.code ? err.fields.code : message(err, '重设失败，请稍后重试'),
      })
      return
    }
    const signal = leaveSignal()
    const left = await signInAfterSet(api, tokens, signup.data?.captcha ?? null, cap.getToken, email.trim(), password, signal)
    if (left === null) return toast('密码已重设，已登录')
    if (signal.aborted) return
    if (typeof left === 'string') onDone(email.trim(), `密码已重设，${left}`)
    else onChallenge(email.trim(), left)
  }

  if (!started) {
    return (
      <>
        <SubpageHead title="找回密码" onBack={onCancel}>
          验证码会发到你注册用的邮箱。
        </SubpageHead>
        <form className={FORM} onSubmit={start} noValidate>
          <Input label="邮箱" type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} error={errors.email} hint={LINE} />
          <CaptchaSlot element={cap.element} error={errors.captcha} />
          <Btn type="submit" full busy={busy}>
            发送验证码
          </Btn>
          <FormError>{cap.element ? undefined : errors.captcha}</FormError>
        </form>
      </>
    )
  }

  return (
    <div className="animate-enter">
      <SubpageHead title="设置新密码" onBack={onCancel}>
        如果 <b>{email.trim()}</b> 已注册，验证码已发送，10 分钟内有效。{' '}
        <LinkButton
          onClick={() => {
            setStarted(null)
            setCode('')
            setErrors({})
          }}
        >
          改邮箱或重发
        </LinkButton>
      </SubpageHead>
      <form className={FORM} onSubmit={complete} noValidate>
        <CodeField
          label="验证码"
          value={code}
          onChange={setCode}
          onComplete={() => passwordRef.current?.focus()}
          error={errors.code}
          hint={started.dev_code ? `开发模式验证码：${started.dev_code}` : undefined}
        />
        <PasswordInput
          ref={passwordRef}
          label="新密码"
          autoComplete="new-password"
          hint={<PasswordRules password={password} />}
          value={password}
          onChange={(e) => {
            setPassword(e.target.value)
            setErrors((prev) => ({ ...prev, password: undefined }))
          }}
          error={errors.password}
        />
        <Btn type="submit" full busy={busy}>
          重设并登录
        </Btn>
        <p className="mt-3 text-center text-label text-muted-foreground">重设后，其他设备都要重新登录</p>
      </form>
    </div>
  )
}
