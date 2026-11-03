import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { formatDateTime } from '../../../core/format'
import { useApi } from '../../../shell/runtime'
import { Button, Card, ConfirmModal, Input, QueryView, useToast } from '../../../ui'
import { Callout, RadioCards } from '../../kit'
import { MODE_LABEL, settingsProblems, type SettingsForm } from './logic'
import { useFailure, useGuardSettings, useInvalidateGuard } from './queries'
import { settingsSchema, type GuardMode, type GuardSettings } from './schemas'
import css from './guard.module.css'

export function GuardSettingsTab() {
  const settings = useGuardSettings()
  return (
    <div className={css.stack}>
      <Callout>防御先记录、后拦截：新规则都建议在「只记录」下观察几天，看「订阅防御」里没有付费用户被命中，再切到拦截。</Callout>
      <QueryView query={settings} rows={4} isEmpty={() => false} empty={null}>
        {(s) => <Form key={s.updated_at} saved={s} />}
      </QueryView>
    </div>
  )
}

function Form({ saved }: { saved: GuardSettings }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateGuard()
  const [form, setForm] = useState<SettingsForm>({ mode: saved.mode, perMinute: String(saved.sub_ip_per_minute) })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [confirming, setConfirming] = useState(false)
  const dirty = form.mode !== saved.mode || form.perMinute !== String(saved.sub_ip_per_minute)

  const save = useMutation({
    mutationFn: () => api.put('v1/guard/settings', settingsSchema, { body: { mode: form.mode, sub_ip_per_minute: Number(form.perMinute) } }),
    onSuccess: () => {
      toast('防御设置已保存')
      void invalidate()
    },
    onError: (error) => fail(error, { fields: (f) => setErrors(f) }),
  })

  const submit = () => {
    const problems = settingsProblems(form)
    setErrors(problems)
    if (Object.keys(problems).length > 0) return
    if (form.mode === 'enforce' && saved.mode !== 'enforce') setConfirming(true)
    else save.mutate()
  }

  return (
    <Card
      title="订阅防御"
      subtitle={`上次保存 ${formatDateTime(saved.updated_at)}`}
      footer={
        <Button variant="primary" disabled={!dirty} busy={save.isPending} onClick={submit}>
          保存
        </Button>
      }
    >
      <div className={css.settingBlock}>
        <RadioCards<GuardMode>
          label="处置方式"
          columns={2}
          value={form.mode}
          onChange={(mode) => setForm((f) => ({ ...f, mode }))}
          options={[
            { value: 'monitor', title: MODE_LABEL.monitor, description: '命中名单的请求照常放行，只在统计和事件里记一笔「本应拦」。新规则先用这个。' },
            { value: 'enforce', title: MODE_LABEL.enforce, description: '命中拦截名单的请求直接收到「不存在」页面，不进认证、不占限流。' },
          ]}
        />
        <Input
          label="同一来源 IP 每分钟最多拉取（次）"
          inputMode="numeric"
          value={form.perMinute}
          onChange={(e) => {
            setForm((f) => ({ ...f, perMinute: e.target.value }))
            setErrors({})
          }}
          error={errors.sub_ip_per_minute}
          hint="0 表示不额外限制。这是在面板原有的按 IP、网段限流之外再加的一道，超了按上面的处置方式记录或拦截。"
        />
      </div>
      <ConfirmModal
        open={confirming}
        title="开始拦截？"
        body="保存后，命中拦截名单与限流的订阅请求会立即收到「不存在」页面。请先确认「订阅防御」里本应拦截的请求里没有付费用户。"
        confirmLabel="开始拦截"
        tone="danger"
        onConfirm={async () => {
          setConfirming(false)
          await save.mutateAsync().catch(() => undefined)
        }}
        onCancel={() => setConfirming(false)}
      />
    </Card>
  )
}
