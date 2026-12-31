import { useQueryClient } from '@tanstack/react-query'
import { useId, useMemo, useState } from 'react'
import { useSaveForm } from '../../../components/ui/save-scope'
import { SettingLine, SettingLines } from '../../../components/ui/setting-line'
import { useApi } from '../../../shell/runtime'
import { Card, Checkbox, Input, QueryView, Reveal, Select, Switch } from '../../../ui'
import { RadioCards } from '../../kit'
import { useFailure } from '../../actions'
import { UK, usePlanOptions, useSignupSettings } from './queries'
import styles from './Signup.module.css'
import {
  captchaEnabled,
  isEmailSuffix,
  normalizeEmailSuffix,
  signupFormFrom,
  signupSaveBody,
  signupSettingsSchema,
  type SignupForm,
  type SignupSettings,
} from './signup-settings'

export type SignupSection = 'growth' | 'security'

const CAPTCHA_MODE_OPTIONS = [
  { value: 'always' as const, title: '每次都验证', description: '注册、找回密码、邮件登录、口令登录每次都要过验证' },
  { value: 'suspicious' as const, title: '只在异常来源上验证', description: '平时不弹；防御中心判为异常的来源（请求太频繁、机房出口、扫描器）才弹。要在「防御 › 防御设置 › 网站防御」里打开「先要求人机验证」' },
]

type CaptchaChoice = 'turnstile' | 'recaptcha_v3' | 'recaptcha_v2'

const CAPTCHA_RADIO_OPTIONS = [
  {
    value: 'turnstile' as const,
    title: 'Cloudflare Turnstile',
    description: '多数访客不用操作，可疑时要点一下',
  },
  {
    value: 'recaptcha_v3' as const,
    title: 'Google reCAPTCHA v3',
    description: '不打断访客，按分数拦截',
  },
  {
    value: 'recaptcha_v2' as const,
    title: 'Google reCAPTCHA v2',
    description: '勾选「我不是机器人」，可疑时要选图',
  },
]

/**
 * 注册设置面板：按 section 显示「安全（人机验证 + 注册限制）」或「营销（注册试用 + 邀请与登录）」
 */
export function SignupSettingsPanel({ section }: { section: SignupSection }) {
  const settings = useSignupSettings()
  return (
    <QueryView query={settings} rows={4} empty={null}>
      {(saved) => <SignupSettingsForm saved={saved} section={section} />}
    </QueryView>
  )
}

function SignupSettingsForm({ saved, section }: { saved: SignupSettings; section: SignupSection }) {
  const api = useApi()
  const fail = useFailure()
  const client = useQueryClient()
  const plans = usePlanOptions()
  const [lastProvider, setLastProvider] = useState<CaptchaChoice>(() =>
    saved.captcha_provider === 'recaptcha_v3' || saved.captcha_provider === 'recaptcha_v2' || saved.captcha_provider === 'turnstile'
      ? saved.captcha_provider
      : 'turnstile',
  )
  const id = useId()
  // 邮箱后缀在框里是一行逗号隔开的文本，保存时才拆开、校验、去重
  const suffixText = saved.email_suffixes.join(',')
  const savedForm = { ...signupFormFrom(saved), suffix_text: suffixText }

  const form = useSaveForm({
    saved: savedForm,
    build: ({ suffix_text, ...f }: SignupForm & { suffix_text: string }) => {
      if (suffix_text === suffixText) return signupSaveBody(f, saved)
      const suffixes = [...new Set(suffix_text.split(/[,，、;；\s]+/).map(normalizeEmailSuffix).filter(Boolean))]
      const bad = suffixes.find((s) => !isEmailSuffix(s))
      if (bad) return { errors: { email_suffixes: `「${bad}」不是有效的后缀，例如 gmail.com` } }
      return signupSaveBody({ ...f, email_suffixes: suffixes }, saved)
    },
    send: async (body: Record<string, unknown>) => {
      await api.post('v1/settings/signup', signupSettingsSchema, { body })
      await client.invalidateQueries({ queryKey: [...UK, 'signup-settings'] })
    },
    fail,
  })
  const values = form.form
  const errors = form.errors

  const planOptions = useMemo(
    () => (plans.data ?? []).map((p) => ({ value: p.id, label: p.name })),
    [plans.data],
  )

  const captchaOn = captchaEnabled(values)
  const captchaProvider: CaptchaChoice = values.captcha_provider === '' ? lastProvider : values.captcha_provider
  const chooseCaptcha = (provider: CaptchaChoice) => {
    setLastProvider(provider)
    // 阈值只有 v3 有：换走时恢复成已保存的，免得看不见的错值拦住保存
    form.edit({ captcha_provider: provider, ...(provider === 'recaptcha_v3' ? {} : { recaptcha_v3_threshold: savedForm.recaptcha_v3_threshold }) }, 'captcha_provider')
  }
  /** 密钥没填齐的提示挂在站点密钥下，改任一把密钥就收起 */
  const captchaKey = (key: 'captcha_site_key' | 'captcha_secret') => {
    const text = form.text(key)
    return {
      ...text,
      onChange: (e: { target: { value: string } }) => {
        text.onChange(e)
        form.edit({}, 'captcha_provider')
      },
    }
  }

  if (section === 'security') {
    return (
      <Card title="防滥用" flush>
        <SettingLines>
          <div>
            <SettingLine toggle focus="captcha" label="人机验证" hint="注册、找回密码和登录前先验证是不是真人">
              <Switch
                aria-label="人机验证"
                checked={captchaOn}
                disabled={form.busy}
                onChange={(e) => {
                  if (e.target.checked) return chooseCaptcha(lastProvider)
                  // 关掉后下面几项收起：没保存的输入一并还原；「清除密钥」要留着，它只能和关闭一起保存
                  form.edit(
                    {
                      captcha_provider: '',
                      captcha_site_key: savedForm.captcha_site_key,
                      captcha_secret: '',
                      recaptcha_v3_threshold: savedForm.recaptcha_v3_threshold,
                    },
                    'captcha_provider',
                  )
                }}
              />
            </SettingLine>
            <Reveal open={captchaOn} className={styles.revealStack}>
              <p className={styles.fieldLabel}>验证服务</p>
              <RadioCards label="验证服务" options={CAPTCHA_RADIO_OPTIONS} value={captchaProvider} columns={3} onChange={chooseCaptcha} />
              <p className={styles.fieldLabel}>触发方式</p>
              <RadioCards label="触发方式" options={CAPTCHA_MODE_OPTIONS} value={values.captcha_mode} columns={2} onChange={(v) => form.edit({ captcha_mode: v })} />
              <div className={styles.fieldGrid}>
                <Input
                  label="站点密钥"
                  mono
                  hint="site key，会下发到用户端页面"
                  {...captchaKey('captcha_site_key')}
                  error={errors.captcha_site_key ?? errors.captcha_provider}
                />
                <Input
                  label="服务端密钥"
                  type="password"
                  autoComplete="off"
                  hint="保存后不再显示"
                  {...captchaKey('captcha_secret')}
                  placeholder={saved.has_captcha_secret ? '已保存，留空不改' : '未设置'}
                  disabled={form.busy || values.clear_secret}
                />
              </div>
              {saved.has_captcha_secret && (
                <Checkbox
                  label="清除已保存的服务端密钥"
                  checked={values.clear_secret}
                  disabled={form.busy}
                  onChange={(e) => form.edit({ clear_secret: e.target.checked, ...(e.target.checked ? { captcha_secret: '' } : {}) }, 'captcha_secret')}
                />
              )}
              {values.captcha_provider === 'recaptcha_v3' && (
                <Input label="分数阈值" inputMode="decimal" hint="低于这个分数拒绝，建议 0.5" className={styles.inputThreshold} {...form.text('recaptcha_v3_threshold')} />
              )}
            </Reveal>
          </div>
          <div>
            <SettingLine toggle focus="email_suffix" label="邮箱后缀白名单" hint="只允许这些后缀的邮箱注册">
              <Switch
                aria-label="邮箱后缀白名单"
                {...form.toggle('email_suffix_whitelist_enabled')}
                onChange={(e) =>
                  form.edit({ email_suffix_whitelist_enabled: e.target.checked, ...(e.target.checked ? {} : { suffix_text: suffixText }) }, 'email_suffixes')
                }
              />
            </SettingLine>
            <Reveal open={values.email_suffix_whitelist_enabled} className={styles.revealStack}>
              <Input aria-label="邮箱后缀" mono placeholder="gmail.com,qq.com" hint="用逗号隔开" {...form.text('suffix_text', 'email_suffixes')} />
            </Reveal>
          </div>
          <SettingLine toggle label="禁止 Gmail 别名" hint="拦掉地址里带「.」或「+」的变体">
            <Switch aria-label="禁止 Gmail 别名" {...form.toggle('gmail_alias_block')} />
          </SettingLine>
          <div>
            <SettingLine toggle focus="signup_limit" label="注册 IP 限额" hint="同一个 IP 短时间内注册太多次就拒绝">
              <Switch
                aria-label="注册 IP 限额"
                {...form.toggle('ip_limit_enabled')}
                onChange={(e) =>
                  form.edit({
                    ip_limit_enabled: e.target.checked,
                    ...(e.target.checked ? {} : { ip_limit_count: savedForm.ip_limit_count, ip_limit_window_minutes: savedForm.ip_limit_window_minutes }),
                  })
                }
              />
            </SettingLine>
            <Reveal open={values.ip_limit_enabled} className={styles.revealStack}>
              <div className={styles.sent}>
                同一 IP 每
                <Input aria-label="分钟" inputMode="numeric" className={styles.inputMinutes} {...form.text('ip_limit_window_minutes')} />
                分钟内最多注册
                <Input aria-label="次数" inputMode="numeric" className={styles.inputCount} {...form.text('ip_limit_count')} />
                次
              </div>
            </Reveal>
          </div>
        </SettingLines>
      </Card>
    )
  }

  return (
    <div className={styles.growthCards}>
      <Card title="注册试用" flush>
        <SettingLines>
          <SettingLine label="试用套餐" hint="每人只发一次，不建订单">
            <Select aria-label="试用套餐" emptyOption="不试用" options={planOptions} {...form.text('trial_plan_id')} />
          </SettingLine>
          <SettingLine label="试用时长" hint="0 表示关闭" htmlFor={`${id}-trial`}>
            <Input id={`${id}-trial`} suffix="小时" inputMode="numeric" {...form.text('trial_hours')} />
          </SettingLine>
          {/* 每月 5 位与后端 identity 的 ReferralTrialMonthlyMax 一致；每次注册现读设置，保存后立即生效 */}
          <SettingLine toggle label="只给带邀请码注册的人" hint="邀请人须付过费，每月限 5 位，同源不送">
            <Switch aria-label="只给带邀请码注册的人" {...form.toggle('trial_referral_only')} />
          </SettingLine>
        </SettingLines>
      </Card>

      <Card title="邀请与登录" flush>
        <SettingLines>
          <SettingLine label="每人最多同时持有的邀请码" htmlFor={`${id}-invite`}>
            <Input id={`${id}-invite`} suffix="个" inputMode="numeric" {...form.text('invite_max_codes')} />
          </SettingLine>
          <SettingLine toggle label="邀请码永不失效" hint="关闭后个人码只能用一次，后台发的不受影响">
            <Switch aria-label="邀请码永不失效" {...form.toggle('invite_never_expire')} />
          </SettingLine>
          <div>
            <SettingLine toggle label="邮件链接登录" hint={saved.mail_configured ? '登录页多一个「邮件登录」' : '先在「设置 › 通知渠道」配好发信'}>
              <Switch
                aria-label="邮件链接登录"
                aria-invalid={errors.mail_link_login ? true : undefined}
                {...form.toggle('mail_link_login')}
                disabled={form.busy || (!saved.mail_configured && !values.mail_link_login)}
              />
            </SettingLine>
            {errors.mail_link_login && (
              <p className={styles.alert} role="alert">
                {errors.mail_link_login}
              </p>
            )}
          </div>
        </SettingLines>
      </Card>
    </div>
  )
}
