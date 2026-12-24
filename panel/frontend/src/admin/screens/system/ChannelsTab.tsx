import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { SaveScopeProvider, useSaveForm } from '../../../components/ui/save-scope'
import { SettingLine, SettingLines } from '../../../components/ui/setting-line'
import { href } from '../../../core/router'
import { useApi } from '../../../shell/runtime'
import { Button, Card, Checkbox, Input, Modal, QueryView, Select, Switch, Tag, useToast } from '../../../ui'
import { Row, RowList, SectionTitle } from '../../kit'
import { StatusChip } from './ChannelCard'
import { adminAlertsFrom, formatSender, smtpAutoBuild, smtpBody, smtpFormFrom, smtpStatus, type AdminAlert, type SmtpForm } from './logic'
import { useSwitches } from '../security/queries'
import { useFailure, useInvalidateSystem, useMailSettings, useTelegramExtras, useTelegramSettings } from './queries'
import { ENCRYPTIONS, mailTested, okResponse, telegramExtrasSchema, type MailSettings, type TelegramExtras } from './schemas'
import css from './notify.module.css'
import sys from './system.module.css'
import { TelegramDialog } from './TelegramCard'

/** 降级开关里与注册有关的两项；还没取到时为 null（摘要只按注册设置写） */
export interface SignupSwitches {
  /** 「新用户注册」（auth.registration）关着：缺行也算关，与后端 RegistrationPolicy 一致 */
  registrationPaused: boolean
  /** 「邮件投递」（notify.email）关着：缺行算照常；要验证邮箱的注册第 1 步此时回 503 */
  mailPaused: boolean
}

export function signupSwitches(rows: readonly { code: string; enabled: boolean }[] | undefined): SignupSwitches | null {
  if (!rows) return null
  const reg = rows.find((r) => r.code === 'auth.registration')
  const mail = rows.find((r) => r.code === 'notify.email')
  return { registrationPaused: !reg || !reg.enabled, mailPaused: mail ? !mail.enabled : false }
}

export function ChannelsTab() {
  const mail = useMailSettings()
  const telegram = useTelegramSettings()
  const extras = useTelegramExtras()
  const [open, setOpen] = useState<'mail' | 'telegram' | null>(null)
  const close = () => setOpen(null)
  const tg = telegram.data
  const tgOn = tg?.enabled ?? false
  const tgTag = !tg || !tg.has_token ? { label: '未配置', tone: 'neutral' as const } : tg.enabled ? { label: '能发', tone: 'ok' as const } : { label: '已停用', tone: 'warn' as const }
  // 配好了也可能发不出去：降级开关把邮件投递停了
  const mailPaused = signupSwitches(useSwitches().data)?.mailPaused ?? false

  return (
    <div>
      <SectionTitle variant="group">发送渠道</SectionTitle>
      <QueryView query={mail} rows={3} empty={null}>
        {(saved) => {
          const status = smtpStatus(saved)
          const configured = status.tone === 'ok'
          return (
            <Card flush>
              <RowList label="发送渠道">
                <Row
                  title={
                    <span className="tag-end">
                      站内信 <Tag tone="ok">能发</Tag>
                    </span>
                  }
                  meta="显示在用户端和后台的铃铛里，无需配置"
                />
                <Row
                  focus="mail"
                  title={
                    <span className="tag-end">
                      邮件 <Tag tone={!configured ? 'neutral' : mailPaused ? 'warn' : 'ok'}>{!configured ? '未配置' : mailPaused ? '停发中' : '能发'}</Tag>
                    </span>
                  }
                  meta={
                    configured && mailPaused ? (
                      <>
                        邮件留在队列里，到 <a href={href('/system/switches')}>降级开关</a> 打开「邮件投递」
                      </>
                    ) : configured ? (
                      <>
                        经 <span className={css.mono}>{saved.smtp_host}</span> 发出 · 发件人 {formatSender(saved.from_name, saved.from_address)}
                      </>
                    ) : (
                      '配好 SMTP 服务器后才能发邮件'
                    )
                  }
                  actions={
                    <Button size="sm" onClick={() => setOpen('mail')}>
                      配置
                    </Button>
                  }
                />
                <Row
                  focus="telegram"
                  title={
                    <span className="tag-end">
                      Telegram <Tag tone={tgTag.tone}>{tgTag.label}</Tag>
                    </span>
                  }
                  meta={
                    !tg?.enabled ? (
                      '启用后用户和管理员都能在 Telegram 收到通知'
                    ) : (
                      <>
                        {tg.bot_username ? `Bot @${tg.bot_username}` : null}
                        {tg.bot_username && tg.admin_chat_id !== null ? ' · ' : null}
                        {tg.admin_chat_id !== null ? (
                          <>
                            管理群 <span className={css.mono}>{tg.admin_chat_id}</span>
                          </>
                        ) : null}
                        {!tg.bot_username && tg.admin_chat_id === null ? '启用后用户和管理员都能在 Telegram 收到通知' : null}
                      </>
                    )
                  }
                  actions={
                    <Button size="sm" onClick={() => setOpen('telegram')}>
                      配置
                    </Button>
                  }
                />
              </RowList>
            </Card>
          )
        }}
      </QueryView>

      <div className="mt-6">
        <SaveScopeProvider>
          <SectionTitle variant="group" hint={tgOn ? '推送到 Telegram 管理群' : '先在上面启用 Telegram'}>
            管理员提醒
          </SectionTitle>
          <QueryView query={extras} rows={3} empty={null}>
            {(saved) => <AdminAlerts saved={saved} enabled={tgOn} />}
          </QueryView>
        </SaveScopeProvider>
      </div>

      {/* 弹窗各存各的，不进页面的保存条 */}
      <MailDialog open={open === 'mail'} onClose={close} />
      <TelegramDialog open={open === 'telegram'} onClose={close} />
    </div>
  )
}

// ---------------------------------------------------------------------------
// 管理员提醒：三个开关进保存条（Telegram 未启用时禁用并显示为关）
// ---------------------------------------------------------------------------
const ALERT_ROWS: { key: AdminAlert; label: string; desc: string }[] = [
  { key: 'admin_paid_notify', label: '新订单已支付', desc: '推送订单号与金额' },
  { key: 'admin_ticket_notify', label: '工单提醒', desc: '新工单与用户回复' },
  { key: 'admin_daily_report', label: '每日日报', desc: '每天 9 点后推送昨日概况' },
]

function AdminAlerts({ saved, enabled }: { saved: TelegramExtras; enabled: boolean }) {
  const api = useApi()
  const fail = useFailure()
  const invalidate = useInvalidateSystem()
  const form = useSaveForm({
    saved: adminAlertsFrom(saved),
    build: (f, was) => (ALERT_ROWS.every((r) => f[r.key] === was[r.key]) ? null : { body: { ...saved, ...f } }),
    send: async (body: TelegramExtras) => {
      await api.post('v1/settings/telegram/extras', telegramExtrasSchema, { body })
      await invalidate('telegram-extras')
    },
    fail,
  })
  return (
    <SettingLines>
      {ALERT_ROWS.map((row) => {
        const toggle = form.toggle(row.key)
        return (
          <SettingLine toggle key={row.key} label={row.label} hint={row.desc}>
            <Switch aria-label={row.label} {...toggle} checked={enabled && toggle.checked} disabled={!enabled || toggle.disabled} />
          </SettingLine>
        )
      })}
    </SettingLines>
  )
}

// ---------------------------------------------------------------------------
// 邮件弹窗（原 SMTP 卡）
// ---------------------------------------------------------------------------
interface DialogProps {
  open: boolean
  onClose: () => void
}

function MailDialog({ open, onClose }: DialogProps) {
  const mail = useMailSettings()
  if (mail.data === undefined) return null
  return <MailForm saved={mail.data} open={open} onClose={onClose} />
}

/** SMTP：点「保存」才提交。发送测试用的是已存的配置，所以存完弹窗不关，接着就能测 */
function MailForm({ saved, open, onClose }: DialogProps & { saved: MailSettings }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateSystem()
  const [to, setTo] = useState('')
  const [testErrors, setTestErrors] = useState<Record<string, string>>({})
  const base = smtpFormFrom(saved)
  const auto = useSaveForm({
    saved: base,
    build: (f: SmtpForm) => smtpAutoBuild(f, base),
    send: async (body: ReturnType<typeof smtpBody>) => {
      await api.post('v1/settings/mail', okResponse, { body })
      await invalidate('mail')
    },
    fail,
  })
  const errors = { ...testErrors, ...auto.errors }
  const form = auto.form

  const submit = async () => {
    if ((await auto.save()) !== false) toast('邮件设置已保存')
  }
  const cancel = () => {
    auto.reset()
    setTestErrors({})
    onClose()
  }

  const test = useMutation({
    mutationFn: (address: string) => api.post('v1/settings/mail/test', mailTested, { body: { to: address } }),
    onSuccess: (r) => toast(`测试邮件已发送至 ${r.to}`),
    onError: (error) => fail(error, (f) => setTestErrors(f)),
  })

  const status = smtpStatus(saved)
  return (
    <Modal
      open={open}
      onClose={cancel}
      dismissible={!auto.dirty && !auto.busy}
      size={640}
      divided
      title="SMTP 邮件"
      headExtra={<StatusChip label={status.label} tone={status.tone} />}
      footerStart={
        <>
          <Input aria-label="测试收件地址" fieldClassName={sys.grow} placeholder="测试收件地址" value={to} error={errors.to} onChange={(e) => setTo(e.target.value)} />
          <Button size="dialog" disabled={auto.dirty || !to.trim()} busy={test.isPending} title={auto.dirty ? '先保存，测试用的是已保存的配置' : undefined} onClick={() => test.mutate(to.trim())}>
            发送测试
          </Button>
        </>
      }
      actions={
        <>
          <Button size="dialog" disabled={auto.busy} onClick={cancel}>
            {auto.dirty ? '取消' : '关闭'}
          </Button>
          <Button size="dialog" variant="primary" disabled={!auto.dirty} busy={auto.busy} onClick={() => void submit()}>
            保存
          </Button>
        </>
      }
    >
      <div className={css.mailGrid}>
        <Input label="服务器" mono placeholder="smtp.example.com" {...auto.text('host', 'smtp_host')} />
        <Input label="端口" mono inputMode="numeric" {...auto.text('port', 'smtp_port')} />
        <Select
          label="加密"
          options={ENCRYPTIONS.map((v) => ({ value: v, label: v === 'ssl' ? 'SSL' : v === 'tls' ? 'STARTTLS' : '不加密' }))}
          {...auto.text('encryption')}
        />
        <Input label="用户名" mono {...auto.text('username', 'smtp_username')} />
        <div className={sys.span2}>
          <Input
            label="密码"
            type="password"
            autoComplete="new-password"
            placeholder={saved.has_password ? '已设置，留空不修改' : '未设置'}
            {...auto.text('password', 'smtp_password')}
            disabled={auto.busy || form.clearPassword}
          />
          {saved.has_password && (
            <Checkbox
              className={sys.inlineCheck}
              label="清除已存密码"
              checked={form.clearPassword}
              disabled={auto.busy}
              onChange={(e) => auto.edit({ clearPassword: e.target.checked, password: '' }, 'smtp_password')}
            />
          )}
        </div>
        <Input
          label="发件人"
          fieldClassName={sys.span2}
          mono
          placeholder="Pandora <noreply@example.com>"
          {...auto.text('sender', 'from_address')}
          error={errors.from_address ?? errors.from_name}
        />
      </div>
    </Modal>
  )
}
