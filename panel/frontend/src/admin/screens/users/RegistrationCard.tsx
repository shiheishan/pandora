import { useSaveForm } from '../../../components/ui/save-scope'
import { SettingLine, SettingLines } from '../../../components/ui/setting-line'
import { href } from '../../../core/router'
import { useApi } from '../../../shell/runtime'
import { Card, QueryView, Segmented, Switch } from '../../../ui'
import { useSwitches } from '../security/queries'
import { StatusChip } from '../system/ChannelCard'
import { signupSwitches, type SignupSwitches } from '../system/ChannelsTab'
import { REGISTRATION_LABEL, registrationAutoBuild, registrationBody, type RegistrationForm, type Tone } from '../system/logic'
import { useFailure, useInvalidateSystem, useMailSettings } from '../system/queries'
import { okResponse, REGISTRATION_MODES, type MailSettings, type RegistrationMode } from '../system/schemas'
import styles from './Signup.module.css'

function registrationSummary(mode: RegistrationMode, verify: boolean, sw: SignupSwitches | null): string {
  const base = `${REGISTRATION_LABEL[mode]}注册 · ${verify ? '需验证邮箱' : '不验证邮箱'}`
  if (sw?.registrationPaused) return `新用户注册已关闭（降级开关）· 设置为${base}`
  if (sw?.mailPaused && verify && mode !== 'closed') return `${base} · 邮件投递关着，新用户暂时注册不了`
  return base
}

function registrationTone(mode: RegistrationMode, verify: boolean, sw: SignupSwitches | null): Tone {
  if (mode === 'closed' || sw?.registrationPaused) return 'muted'
  return sw?.mailPaused && verify ? 'warn' : 'ok'
}

/** 注册与验证：注册模式、注册时验证邮箱，读写 v1/settings/mail（与通知渠道的 SMTP 同一个接口） */
export function RegistrationCard() {
  const mail = useMailSettings()
  const sw = signupSwitches(useSwitches().data)
  return (
    <QueryView query={mail} rows={2} empty={null}>
      {(saved) => <RegistrationFields saved={saved} sw={sw} />}
    </QueryView>
  )
}

function RegistrationFields({ saved, sw }: { saved: MailSettings; sw: SignupSwitches | null }) {
  const api = useApi()
  const fail = useFailure()
  const invalidate = useInvalidateSystem()
  const base: RegistrationForm = { mode: saved.registration_mode, verify: saved.email_verification }
  const form = useSaveForm({
    saved: base,
    build: (f) => registrationAutoBuild(f, base, saved),
    send: async (body: ReturnType<typeof registrationBody>) => {
      await api.post('v1/settings/mail', okResponse, { body })
      await invalidate('mail')
    },
    fail,
  })
  const verifyError = form.errors.email_verification
  return (
    <Card
      data-focus="registration"
      title="注册与验证"
      flush
      extra={
        <StatusChip
          label={registrationSummary(saved.registration_mode, saved.email_verification, sw)}
          tone={registrationTone(saved.registration_mode, saved.email_verification, sw)}
        />
      }
    >
      {(sw?.registrationPaused || sw?.mailPaused) && (
        <p className={styles.hint}>
          注册正受 <a href={href('/system/switches')}>降级开关</a> 限制
        </p>
      )}
      <SettingLines>
        <SettingLine toggle label="注册模式">
          <Segmented
            label="注册模式"
            value={form.form.mode}
            options={REGISTRATION_MODES.map((m) => ({ value: m, label: REGISTRATION_LABEL[m] }))}
            onChange={(mode) => form.edit({ mode })}
          />
        </SettingLine>
        <div>
          <SettingLine toggle label="注册时验证邮箱" hint="注册第一步先发验证码">
            <Switch
              aria-label="注册时验证邮箱"
              aria-invalid={verifyError ? true : undefined}
              {...form.toggle('verify')}
              onChange={(e) => form.edit({ verify: e.target.checked }, 'email_verification')}
            />
          </SettingLine>
          {verifyError && (
            <p className={styles.alert} role="alert">
              {verifyError}
            </p>
          )}
        </div>
      </SettingLines>
    </Card>
  )
}
