import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { useApi } from '../../../shell/runtime'
import { useSaveForm } from '../../../components/ui/save-scope'
import { Button, Input, Modal, QueryView, Switch, TextArea, useToast } from '../../../ui'
import { StatusChip } from './ChannelCard'
import {
  extrasAutoBuild,
  extrasFormFrom,
  parseChatId,
  telegramAutoBuild,
  telegramFormFrom,
  telegramStatus,
  type ExtrasForm,
  type TelegramForm,
  TOPIC_FIELDS,
} from './logic'
import { useFailure, useInvalidateSystem, useTelegramExtras, useTelegramSettings } from './queries'
import { telegramExtrasSchema, telegramSaved, telegramTested, type TelegramExtras, type TelegramSettings } from './schemas'
import css from './system.module.css'

/**
 * Telegram 渠道配置弹窗（一直挂载，由页面控制 open）：
 * 主设置与扩展设置是两个接口，点「保存」时各自有改动才提交；发送测试用的是已保存的配置，所以存完弹窗不关。
 */
export function TelegramDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const main = useTelegramSettings()
  const extras = useTelegramExtras()
  if (main.data && extras.data) return <TelegramDialogForm open={open} onClose={onClose} savedMain={main.data} savedExtras={extras.data} />
  // 两份数据没齐时组件挂在页面上不画任何东西；打开了才在弹窗里显示加载中 / 出错
  if (!open) return null
  return (
    <Modal open onClose={onClose} size={640} title="Telegram">
      {main.data ? (
        <QueryView query={extras} rows={4} empty={null}>
          {() => null}
        </QueryView>
      ) : (
        <QueryView query={main} rows={4} empty={null}>
          {() => null}
        </QueryView>
      )}
    </Modal>
  )
}

function TelegramDialogForm({
  open,
  onClose,
  savedMain,
  savedExtras,
}: {
  open: boolean
  onClose: () => void
  savedMain: TelegramSettings
  savedExtras: TelegramExtras
}) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateSystem()
  const [testErrors, setTestErrors] = useState<Record<string, string>>({})
  const [to, setTo] = useState('')

  const baseMain = telegramFormFrom(savedMain)
  const baseExtras = extrasFormFrom(savedExtras)
  const main = useSaveForm({
    saved: baseMain,
    build: (f: TelegramForm) => telegramAutoBuild(f, baseMain, savedMain),
    send: async (body: object) => {
      await api.post('v1/settings/telegram', telegramSaved, { body })
      await invalidate('telegram')
    },
    fail,
  })
  const extras = useSaveForm({
    saved: baseExtras,
    build: (f: ExtrasForm) => extrasAutoBuild(f, baseExtras, savedExtras),
    send: async (body: TelegramExtras) => {
      await api.post('v1/settings/telegram/extras', telegramExtrasSchema, { body })
      await invalidate('telegram-extras')
    },
    fail,
  })
  const errors = { ...testErrors, ...main.errors, ...extras.errors }
  const dirty = main.dirty || extras.dirty
  const busy = main.busy || extras.busy
  // 一份没存成不拦另一份：已经存成的不该因为别处填错而丢掉
  const submit = async () => {
    const results = [await main.save(), await extras.save()]
    if (!results.includes(false)) toast('Telegram 设置已保存')
  }
  const cancel = () => {
    main.reset()
    extras.reset()
    setTestErrors({})
    onClose()
  }

  const test = useMutation({
    mutationFn: (chat: number | null) => api.post('v1/settings/telegram/test', telegramTested, { body: chat === null ? {} : { chat_id: chat } }),
    onSuccess: () => toast('Telegram 测试消息已发送'),
    onError: (e) => fail(e, (f) => setTestErrors(f)),
  })

  const sendTest = () => {
    const chat = parseChatId(to)
    if (!chat.ok) return setTestErrors({ chat_id: 'chat id 必须是非 0 整数' })
    if (chat.value === null && savedMain.admin_chat_id === null) return setTestErrors({ chat_id: '请填写要接收测试消息的 chat id，或先保存管理员群组 chat id' })
    setTestErrors({})
    test.mutate(chat.value)
  }

  const status = telegramStatus(savedMain)
  return (
    <Modal
      open={open}
      onClose={cancel}
      dismissible={!dirty && !busy}
      size={640}
      divided
      title="Telegram"
      headExtra={<StatusChip label={status.label} tone={status.tone} />}
      footerStart={
        <>
          <Input
            aria-label="测试 chat id"
            mono
            fieldClassName={css.grow}
            placeholder={savedMain.admin_chat_id === null ? '接收测试的 chat id' : '留空发送到管理员群组'}
            value={to}
            error={errors.chat_id}
            onChange={(e) => setTo(e.target.value)}
          />
          <Button size="dialog" disabled={dirty} busy={test.isPending} title={dirty ? '先保存，测试用的是已保存的配置' : undefined} onClick={sendTest}>
            发送测试
          </Button>
        </>
      }
      actions={
        <>
          <Button size="dialog" disabled={busy} onClick={cancel}>
            {dirty ? '取消' : '关闭'}
          </Button>
          <Button size="dialog" variant="primary" disabled={!dirty} busy={busy} onClick={() => void submit()}>
            保存
          </Button>
        </>
      }
    >
      <div className={css.formGrid}>
        <div className={css.span2}>
          <Switch label="启用 Telegram 通知" {...main.toggle('enabled')} />
        </div>
        <Input
          label="Bot Token"
          fieldClassName={css.span2}
          type="password"
          autoComplete="off"
          mono
          placeholder={savedMain.has_token ? '已设置，留空不修改' : '未设置'}
          {...main.text('token', 'bot_token')}
        />
        <Input
          label="管理员群组 Chat ID"
          mono
          inputMode="numeric"
          placeholder="如 -1002231180042"
          hint="测试、收款与工单提醒发到这里"
          {...main.text('chatId', 'admin_chat_id')}
        />
        <Input label="Bot 用户名" mono placeholder="@pandora_notify_bot" {...main.text('username', 'bot_username')} />
        <div className={`${css.span2} ${css.sectionHead}`}>管理员群组话题</div>
        <div className={`${css.span2} ${css.faint}`}>
          话题 id 是话题链接 t.me/c/…/<b>数字</b> 的最后一段
        </div>
        {TOPIC_FIELDS.map((t) => (
          <Input key={t.key} label={t.label} mono inputMode="numeric" placeholder="留空 = 群主线" hint={t.hint} {...extras.text(t.form, t.key)} />
        ))}
        <div className={`${css.span2} ${css.sectionHead}`}>机器人与群组</div>
        <div className={css.span2}>
          <Switch label="/sub 命令：在 Telegram 里发订阅链接" {...extras.toggle('subCommand')} />
          <div className={css.faint}>私聊里发出的订阅链接谁拿到都能用</div>
        </div>
        <div className={css.span2}>
          <TextArea
            label="/start 欢迎文案"
            placeholder="留空使用内置欢迎语"
            hint="不带绑定码发 /start 时回复"
            rows={3}
            {...extras.text('startMessage', 'start_message')}
          />
        </div>
        <div className={css.span2}>
          <Switch label="入群审核" {...extras.toggle('joinReview')} />
          <div className={css.faint}>有效订阅的绑定账号自动通过；bot 需是群管理员</div>
        </div>
        <Input label="用户群 Chat ID" mono inputMode="numeric" placeholder="如 -1001234567890" {...extras.text('userGroupChatId', 'user_group_chat_id')} />
        <Input
          label="讨论群链接"
          placeholder="https://t.me/…"
          hint="显示在用户端「账号 → Telegram」"
          {...extras.text('discussLink', 'discuss_link')}
        />
      </div>
    </Modal>
  )
}
