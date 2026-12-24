import { lazy, Suspense, useEffect, useRef, useState, type FormEvent } from 'react'
import { isApiError } from '../core/api-error'
import type { SecondFactorChallenge } from '../core/second-factor'
import { useRuntime } from '../shell/runtime'
import { CAPTCHA_STALE, type CaptchaConfig, useCaptcha } from '../ui/Captcha'
import { Input } from '../ui/Input'
import { PasswordInput } from '../ui/PasswordInput'
import { Segmented } from '../ui/Segmented'
import { MAIL_FACTOR_EXPIRED, loginWithPassword, message } from './auth-requests'
import { CaptchaSlot, FORM, FormError, LINE, LinkButton } from './auth-ui'
import { readStoredInvite } from './entry-links'
import { landingUrl } from './home'
import { Btn } from './kit/Btn'
import { Icon, type IconProps } from './kit/Icon'
import { MailLinkLoginForm } from './MailLinkLogin'
import { useAppearance, useSignupConfig, useSiteConfig } from './queries'
import { SiteBrand } from './SiteBrand'

export { consumeQuickLogin } from './auth-requests'

type View = 'login' | 'reg' | 'forgot' | 'mail' | 'quick'

// 登录表单之外的都按需加载：首屏只为「输邮箱密码登录」付体积。注册与找回在登录页挂好后就去取，点过去时多半已经在手上
const registerForm = () => import('./RegisterForm')
const passwordReset = () => import('./PasswordReset')
const RegisterForm = lazy(registerForm)
const PasswordResetForm = lazy(passwordReset)
const QuickLoginForm = lazy(() => import('./QuickLoginForm'))
const SecondFactorForm = lazy(() => import('./SecondFactorForm'))

/** 第二步的凭证与它从哪个入口来：邮件链接的 token 在第一步已经用掉，凭证作废后只能重新要链接 */
type Factor = { challenge: SecondFactorChallenge; via: 'password' | 'mail' }

export function AuthPage({
  initialTab = 'login',
  invite,
  notice,
  challenge,
}: {
  initialTab?: 'login' | 'reg' | 'mail' | 'quick'
  invite?: string | null
  notice?: string | null
  /** 邮件链接登录已过第一步、账号开了两步验证：直接进输动态码 */
  challenge?: SecondFactorChallenge | null
}) {
  const site = useSiteConfig()
  const signup = useSignupConfig()
  const appearance = useAppearance()
  const [landing] = useState(() => landingUrl())
  // 站点配置没到（加载中、失败）时不猜「开放」：注册页签照常给，取不到时邀请码按必填，页脚不说注册开没开
  const mode = site.data?.registration_mode
  const [picked, setView] = useState<View>(initialTab)
  // 关闭注册时整个注册页签藏掉（样稿 ?reg=closed），带邀请码打开的也落到登录
  const regOpen = mode !== 'closed'
  // 登录表单里输过的邮箱：去注册、找回、邮件登录时带过去，不用重输
  const [email, setEmail] = useState('')
  // 两步验证第二步的凭证：有它就只画第二步，不另记一个页签；退回时带回的原因（凭证过期等）显示在登录或邮件登录表单上
  const [factor, setFactor] = useState<Factor | null>(challenge ? { challenge, via: 'mail' } : null)
  const [factorError, setFactorError] = useState<string | null>(null)
  const view: View | 'factor' = factor ? 'factor' : picked === 'reg' && !regOpen ? 'login' : picked
  // 登录表单上方的一次性提示：找回密码完成，或注册完成但要再过一次人机验证才能登录
  const [done, setDone] = useState<string | null>(null)
  const canReset = site.data?.password_reset === true
  const mailOn = signup.data?.mail_link_login === true || initialTab === 'mail'
  const loginNotice = appearance.data?.slots['customer.login.notice']

  useEffect(() => {
    // 取不到就等点过去时再取，那时失败有整页刷新兜底（shell/stale.ts）
    registerForm().catch(() => {})
    passwordReset().catch(() => {})
  }, [])

  const goView = (next: View) => {
    if (next !== 'login') setDone(null)
    setFactorError(null)
    setView(next)
  }
  const backToLogin = (address: string, text: string) => {
    setEmail(address)
    setDone(text)
    setView('login')
  }

  return (
    <div data-slot="auth" className="min-h-screen bg-background px-4">
      <div className="mx-auto flex min-h-screen max-w-105 flex-col pt-10 pb-6 sm:pt-[9vh] sm:pb-8">
        <div className="mb-6 text-center">
          <SiteBrand size={30} withTagline href={landing ?? undefined} />
        </div>
        <div className="rounded-3xl bg-card p-4 pb-6 shadow-(--lift) sm:p-6">
          {regOpen && (view === 'login' || view === 'reg') && (
            <Segmented
              label="登录或注册"
              options={[{ value: 'login' as const, label: '登录' }, { value: 'reg' as const, label: '注册' }]}
              value={view}
              onChange={goView}
              // 旧组件的样式不分层、压过工具类，撑满整行要加 !
              className="flex! w-full! *:flex-1!"
            />
          )}
          {/* 注册关着：页签换成一行同样高的标题。站点配置比页面晚到，直接收掉会把表单往上拽 */}
          {!regOpen && view === 'login' && <h2 className="flex h-11 items-center text-heading">登录</h2>}
          {/* 换一个表单就重挂，进场只动位移和透明度，由 CSS 播 */}
          <div key={view} className="animate-enter">
            <Suspense fallback={<FormPlaceholder />}>
              {view === 'login' && (
                <>
                  {done && (
                    <p className="mt-4 rounded-xl bg-success-soft px-4 py-3 text-label text-success" role="status">
                      {done}
                    </p>
                  )}
                  <LoginForm
                    email={email}
                    onEmail={setEmail}
                    initialError={factorError}
                    captcha={signup.data?.captcha ?? null}
                    onChallenge={(c) => {
                      setFactorError(null)
                      setFactor({ challenge: c, via: 'password' })
                    }}
                    onForgot={canReset ? () => goView('forgot') : undefined}
                  />
                  {/* 次级登录方式：两个安静的入口，不和主按钮抢 */}
                  <div className="mt-5 flex justify-center gap-2 border-t border-border pt-4">
                    {/* 开没开邮件登录要等配置：先占着位置，「用其他设备登录」不会从中间挪到右边 */}
                    {signup.isPending && !mailOn && <span aria-hidden="true" className="flex-1" />}
                    {mailOn && (
                      <OtherWay icon="mail" onClick={() => goView('mail')}>
                        用邮件链接登录
                      </OtherWay>
                    )}
                    <OtherWay icon="phone" onClick={() => goView('quick')}>
                      用其他设备登录
                    </OtherWay>
                  </div>
                </>
              )}
              {/* 站点配置没到就先占位：要不要邀请码、验不验邮箱决定了表单长什么样，先画再改会跳；取不到时按最严的画 */}
              {view === 'reg' && site.isPending && <FormPlaceholder />}
              {view === 'reg' && !site.isPending && (
                <RegisterForm
                  mode={mode === 'open' ? 'open' : 'invite_only'}
                  initialEmail={email}
                  invite={invite ?? readStoredInvite()}
                  emailVerification={site.data?.email_verification ?? true}
                  captcha={signup.data?.captcha ?? null}
                  emailSuffixes={signup.data?.email_suffixes ?? []}
                  onRegistered={backToLogin}
                />
              )}
              {view === 'forgot' && canReset && (
                <PasswordResetForm
                  initialEmail={email}
                  onCancel={() => goView('login')}
                  onDone={backToLogin}
                  onChallenge={(address, c) => {
                    // 从第二步退回登录页时，邮箱和「密码已改好」都还在
                    setEmail(address)
                    setDone('密码已重设，请登录。')
                    setFactor({ challenge: c, via: 'password' })
                  }}
                />
              )}
              {view === 'mail' && (
                <MailLinkLoginForm
                  initialEmail={email}
                  initialError={factorError ?? (initialTab === 'mail' ? (notice ?? null) : null)}
                  onBack={() => goView('login')}
                />
              )}
              {view === 'quick' && <QuickLoginForm initialError={initialTab === 'quick' ? (notice ?? null) : null} onBack={() => goView('login')} />}
              {factor && (
                <SecondFactorForm
                  challenge={factor.challenge}
                  onBack={(reason) => {
                    setFactor(null)
                    // 邮件链接来的凭证作废：链接也已用过，落到重新要链接的表单；自己点「返回」照常回登录
                    const relink = reason !== undefined && factor.via === 'mail'
                    setFactorError(relink ? MAIL_FACTOR_EXPIRED : (reason ?? null))
                    setView(relink ? 'mail' : 'login')
                  }}
                />
              )}
            </Suspense>
          </div>
        </div>
        {/* 公告随外观接口回来，放在卡片下面：放上面会把正在填的表单推下去 */}
        {loginNotice && (
          <div className="mt-4 flex animate-enter items-start gap-2 rounded-xl border border-border bg-card px-4 py-3 text-label">
            <span className="flex-none rounded-sm bg-warn-soft px-2 py-0.5 text-warn">公告</span>
            {/* 插槽 HTML 由服务端按白名单净化后下发 */}
            <div className="min-w-0 py-0.5 [&_a]:text-(--link) [&_a]:underline" dangerouslySetInnerHTML={{ __html: loginNotice }} />
          </div>
        )}
        {/* 只说页面上看不出来的事：注册关着时没有注册页签，得有个说法 */}
        {mode === 'closed' && <p className="mt-auto pt-6 text-center text-label text-muted-foreground">注册已关闭</p>}
      </div>
    </div>
  )
}

/** 子表单还没下载完时的占位：两个输入框加一个按钮，晚一点才出现，取得快就不闪 */
function FormPlaceholder() {
  return (
    <div role="status" aria-busy="true" aria-label="加载中" className="mt-10 flex flex-col gap-10">
      <span className="h-12.5 animate-skeleton rounded-lg bg-(--skeleton) opacity-0 motion-reduce:animate-none motion-reduce:opacity-100" />
      <span className="h-12.5 animate-skeleton rounded-lg bg-(--skeleton) opacity-0 motion-reduce:animate-none motion-reduce:opacity-100" />
      <span className="h-12.5 animate-skeleton rounded-lg bg-(--skeleton) opacity-0 motion-reduce:animate-none motion-reduce:opacity-100" />
    </div>
  )
}

function OtherWay({ icon, onClick, children }: { icon: IconProps['name']; onClick: () => void; children: string }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="inline-flex h-11 min-w-0 flex-1 cursor-pointer items-center justify-center gap-2 rounded-lg text-label font-medium whitespace-nowrap text-muted-foreground transition-colors outline-none hover:bg-sunken hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50"
    >
      <Icon name={icon} size={18} />
      {children}
    </button>
  )
}

function LoginForm({
  email,
  onEmail,
  initialError,
  captcha,
  onChallenge,
  onForgot,
}: {
  email: string
  onEmail: (email: string) => void
  initialError: string | null
  captcha: CaptchaConfig | null
  onChallenge: (c: SecondFactorChallenge) => void
  /** 没配发信时没有找回密码 */
  onForgot?: () => void
}) {
  const { api, tokens } = useRuntime()
  const [password, setPassword] = useState('')
  // 登录失败（密码不对等）写在密码框下；人机验证的错误单独写在验证部件下面，不混成一句
  const [errors, setErrors] = useState<{ email?: string; password?: string; captcha?: string }>({ password: initialError ?? undefined })
  const [busy, setBusy] = useState(false)
  const emailRef = useRef<HTMLInputElement>(null)
  const passwordRef = useRef<HTMLInputElement>(null)
  const cap = useCaptcha(captcha)

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    const address = email.trim()
    if (!address || !password) {
      setErrors({ email: address ? undefined : '请输入邮箱', password: password ? undefined : '请输入密码' })
      return (address ? passwordRef : emailRef).current?.focus()
    }
    setBusy(true)
    setErrors({})
    const captchaToken = await cap.getToken('login').catch((e: unknown) => {
      setBusy(false)
      setErrors({ captcha: e instanceof Error ? e.message : String(e) })
      return null
    })
    if (captchaToken === null) return
    try {
      const c = await loginWithPassword(api, tokens, address, password, captchaToken)
      if (c) {
        cap.reset()
        onChallenge(c)
      }
    } catch (err) {
      // 令牌只能用一次：失败后让部件重新出题
      cap.reset()
      // 页面打开后才开了人机验证：这页没有部件、入口页 CSP 也还是旧的，只有刷新能解决
      if (isApiError(err) && err.fields.captcha) setErrors({ captcha: captcha ? err.fields.captcha : CAPTCHA_STALE })
      else setErrors({ password: message(err, '登录失败，请稍后重试') })
      setBusy(false)
    }
  }

  return (
    <form className={FORM} onSubmit={submit} noValidate>
      <Input
        ref={emailRef}
        label="邮箱"
        type="email"
        autoComplete="username"
        value={email}
        onChange={(e) => {
          onEmail(e.target.value)
          setErrors((prev) => ({ ...prev, email: undefined }))
        }}
        error={errors.email}
        hint={LINE}
      />
      <div className="relative">
        <PasswordInput
          ref={passwordRef}
          label="密码"
          autoComplete="current-password"
          value={password}
          onChange={(e) => {
            setPassword(e.target.value)
            setErrors((prev) => ({ ...prev, password: undefined }))
          }}
          error={errors.password}
          hint={LINE}
        />
        {onForgot && (
          <LinkButton onClick={onForgot} className="absolute top-0 right-0">
            忘记密码？
          </LinkButton>
        )}
      </div>
      <CaptchaSlot element={cap.element} error={errors.captcha} />
      <Btn type="submit" full busy={busy}>
        登录
      </Btn>
      <FormError>{cap.element ? undefined : errors.captcha}</FormError>
    </form>
  )
}
