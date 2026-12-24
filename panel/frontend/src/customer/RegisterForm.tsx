// 用户端注册（登录页切到「注册」才加载）。后台开着邮箱验证时两步：邮箱与邀请码 → 验证码与密码；关着时一步。
import { useRef, useState, type FormEvent } from 'react'
import { z } from 'zod'
import { isApiError } from '../core/api-error'
import { passwordProblem } from '../core/password'
import { useRuntime } from '../shell/runtime'
import { type CaptchaConfig, useCaptcha } from '../ui/Captcha'
import { Input } from '../ui/Input'
import { PasswordInput } from '../ui/PasswordInput'
import { useToast } from '../ui/Toast'
import { loginWithPassword, message, registerCompleteSchema, registerStartSchema } from './auth-requests'
import { FORM, FormError, LinkButton, SubpageHead } from './auth-ui'
import { CodeField } from './CodeField'
import { emailSupport } from './email-suffix'
import { EmailField } from './EmailField'
import { Btn } from './kit/Btn'
import { PasswordRules } from './PasswordRules'

/** 注册第 2 步带上落地时记下的来源（landing.ts 的 recordLanding，按需加载）；没有或加载不了就不带 */
const landing = () => import('./landing')
async function landingBody() {
  const source = await landing().then((m) => m.readLanding()).catch(() => null)
  return source ? { source } : {}
}

interface Errors {
  email?: string
  invite?: string
  code?: string
  password?: string
  captcha?: string
  form?: string
}

export default function RegisterForm({
  mode,
  initialEmail,
  invite,
  emailVerification,
  captcha,
  emailSuffixes,
  onRegistered,
}: {
  mode: 'open' | 'invite_only'
  /** 登录表单里已经输过的邮箱 */
  initialEmail: string
  invite: string | null
  emailVerification: boolean
  captcha: CaptchaConfig | null
  emailSuffixes: string[]
  /** 账号已建好但没能自动登录（登录要再过一次人机验证等）：回登录页，带上邮箱和一句说明 */
  onRegistered: (email: string, text: string) => void
}) {
  const { api, tokens } = useRuntime()
  const toast = useToast()
  const cap = useCaptcha(captcha)
  const inviteRequired = mode === 'invite_only'
  const [email, setEmail] = useState(initialEmail)
  const [inviteCode, setInviteCode] = useState(invite ?? '')
  // 选填时收成一行字，点了才出输入框；带着邀请码来的、必填的直接显示
  const [inviteShown, setInviteShown] = useState(Boolean(invite))
  const [started, setStarted] = useState<z.output<typeof registerStartSchema> | null>(null)
  const [code, setCode] = useState('')
  const [password, setPassword] = useState('')
  const [errors, setErrors] = useState<Errors>({})
  const [busy, setBusy] = useState(false)
  const emailRef = useRef<HTMLInputElement>(null)
  const inviteRef = useRef<HTMLInputElement>(null)
  const codeRef = useRef<HTMLInputElement>(null)
  const passwordRef = useRef<HTMLInputElement>(null)

  /** 改哪一项就清哪一项的错误，别的照旧 */
  const clear = (key: keyof Errors) => setErrors((e) => (e[key] ? { ...e, [key]: undefined } : e))

  const startError = (err: unknown, hadInvite: boolean): Errors => {
    if (!isApiError(err)) return { form: '发送失败，请稍后重试' }
    // 不要邮箱验证时一步做完，complete 的密码规则错误也走这里
    const { captcha: cap, password: pw, email: mail } = err.fields
    if (cap || pw || mail) return { captcha: cap, password: pw, email: mail }
    if (err.status === 403 && hadInvite) return { invite: mode === 'open' ? '邀请码无效，清空后也可以直接注册' : err.message }
    return { form: err.message }
  }

  /** 注册完成后的自动登录：v3 无感再取一次 login 令牌；v2 / Turnstile 的令牌在第 1 步已用掉，要用户再解一次，交给登录页 */
  const signInAfterRegister = async (registeredEmail: string) => {
    void landing().then((m) => m.clearLanding()).catch(() => {})
    const needCaptcha = '注册成功，请完成人机验证后登录。'
    if (captcha && captcha.provider !== 'recaptcha_v3') return onRegistered(registeredEmail, needCaptcha)
    const captchaToken = captcha ? await cap.getToken('login').catch(() => '') : ''
    try {
      // 刚注册的账号不会开着两步验证；真回了凭证也不在注册表单里接第二步，交给登录页
      if (await loginWithPassword(api, tokens, registeredEmail, password, captchaToken)) onRegistered(registeredEmail, '注册成功，请登录。')
      else toast('注册成功，欢迎使用')
    } catch (err) {
      // 账号已经建好：自动登录不成功也不能报「注册失败」，回登录页让他自己登
      onRegistered(registeredEmail, isApiError(err) && err.fields.captcha ? needCaptcha : '注册成功，请登录。')
    }
  }

  const finish = async (registrationToken: string, verifyCode: string) => {
    const out = await api.post('v1/auth/register/complete', registerCompleteSchema, {
      auth: false,
      body: { registration_token: registrationToken, code: verifyCode, password, ...(await landingBody()) },
    })
    await signInAfterRegister(out.email)
  }

  const start = async (event: FormEvent) => {
    event.preventDefault()
    const address = email.trim()
    const inviteText = inviteCode.trim()
    const next: Errors = {}
    if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(address)) next.email = '请输入有效邮箱'
    if (inviteRequired && !inviteText) next.invite = '请输入邀请码'
    if (!emailVerification) next.password = passwordProblem(password) ?? undefined
    // 不支持的后缀框下已经写着，这里只拦住、把光标带回去
    if (next.email || emailSupport(address, emailSuffixes, true).state === 'unsupported') emailRef.current?.focus()
    else if (next.invite) inviteRef.current?.focus()
    else if (next.password) passwordRef.current?.focus()
    else {
      setBusy(true)
      setErrors({})
      try {
        const captchaToken = await cap.getToken('register').catch((e: unknown) => {
          setErrors({ captcha: e instanceof Error ? e.message : String(e) })
          return null
        })
        if (captchaToken === null) return
        const body: { email: string; invite_code?: string; captcha_token?: string } = { email: address }
        if (inviteText) body.invite_code = inviteText.toUpperCase()
        if (captchaToken) body.captcha_token = captchaToken
        const out = await api.post('v1/auth/register/start', registerStartSchema, { auth: false, body })
        if (emailVerification || out.verification_required) setStarted(out)
        else await finish(out.registration_token, '')
      } catch (err) {
        cap.reset()
        setErrors(startError(err, Boolean(inviteText)))
      } finally {
        setBusy(false)
      }
      return
    }
    setErrors(next)
  }

  const complete = async (event: FormEvent) => {
    event.preventDefault()
    if (!started) return
    const next: Errors = {}
    if (started.verification_required && !/^\d{6}$/.test(code)) next.code = '验证码为 6 位数字'
    next.password = passwordProblem(password) ?? undefined
    if (next.code || next.password) {
      ;(next.code ? codeRef : passwordRef).current?.focus()
      return setErrors(next)
    }
    setBusy(true)
    setErrors({})
    try {
      await finish(started.registration_token, started.verification_required ? code : '')
    } catch (err) {
      setBusy(false)
      if (isApiError(err) && err.fields.password) return setErrors({ password: err.fields.password })
      // 验证码不对是 422 fields.code；403 是这次注册已过期、要回第 1 步重新获取
      const text = (isApiError(err) && err.fields.code) || message(err, '注册失败，请稍后重试')
      setErrors(started.verification_required ? { code: text } : { form: text })
    }
  }

  const passwordField = (
    <PasswordInput
      ref={passwordRef}
      label="设置密码"
      autoComplete="new-password"
      hint={<PasswordRules password={password} />}
      value={password}
      onChange={(e) => {
        setPassword(e.target.value)
        clear('password')
      }}
      error={errors.password}
    />
  )

  if (started) {
    return (
      <div className="mt-5 animate-enter">
        {started.verification_required && (
          <SubpageHead title="输入验证码">
            已发到 <b>{email.trim()}</b>{' '}
            <LinkButton
              onClick={() => {
                setStarted(null)
                setCode('')
                setErrors({})
              }}
            >
              改邮箱
            </LinkButton>
          </SubpageHead>
        )}
        <form className={FORM} onSubmit={complete} noValidate>
          {started.verification_required && (
            <CodeField
              ref={codeRef}
              label="验证码"
              value={code}
              onChange={(v) => {
                setCode(v)
                clear('code')
              }}
              onComplete={() => passwordRef.current?.focus()}
              error={errors.code}
              hint={started.dev_code ? `开发模式验证码：${started.dev_code}` : undefined}
            />
          )}
          {passwordField}
          <FormError>{errors.form}</FormError>
          <Btn type="submit" full busy={busy}>
            完成注册
          </Btn>
        </form>
      </div>
    )
  }

  return (
    <form className={FORM} onSubmit={start} noValidate>
      <EmailField
        ref={emailRef}
        value={email}
        onChange={(v) => {
          setEmail(v)
          clear('email')
        }}
        suffixes={emailSuffixes}
        error={errors.email}
      />
      {inviteRequired || inviteShown ? (
        <Input
          ref={inviteRef}
          label="邀请码"
          mono
          autoFocus={inviteShown && !invite}
          autoCapitalize="characters"
          autoComplete="off"
          spellCheck={false}
          value={inviteCode}
          onChange={(e) => {
            setInviteCode(e.target.value.toUpperCase())
            clear('invite')
          }}
          error={errors.invite}
          hint={inviteRequired ? '没有的话，向已经在用的朋友要一个' : undefined}
        />
      ) : (
        <LinkButton onClick={() => setInviteShown(true)} className="self-start">
          有邀请码？
        </LinkButton>
      )}
      {!emailVerification && passwordField}
      {cap.element}
      <FormError>{errors.captcha ?? errors.form}</FormError>
      <Btn type="submit" full busy={busy}>
        {emailVerification ? '发送验证码' : '注册'}
      </Btn>
    </form>
  )
}
