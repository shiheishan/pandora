import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { useApi } from '../../../shell/runtime'
import { Button, Input, Modal, QueryView, useToast } from '../../../ui'
import { useFailure } from '../../actions'
import { paymentSettingsSchema, useInvalidateBilling, usePaymentSettings } from '../billing/queries'

/** 支付回调地址前缀（payment.notify_base_url）：留空用站点地址，生产只收 https。一年改不了一次，收在页头入口里 */
export function CallbackBaseDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  return open ? <CallbackBase onClose={onClose} /> : null
}

const FORM = 'callback-base'

function CallbackBase({ onClose }: { onClose: () => void }) {
  const settings = usePaymentSettings()
  const [busy, setBusy] = useState(false)
  return (
    <Modal
      open
      size={520}
      onClose={onClose}
      dismissible={!busy}
      title="回调地址"
      actions={
        <>
          <Button size="dialog" onClick={onClose} disabled={busy}>
            取消
          </Button>
          <Button size="dialog" variant="primary" type="submit" form={FORM} busy={busy} disabled={!settings.data}>
            保存
          </Button>
        </>
      }
    >
      <QueryView query={settings} rows={2} empty={null}>
        {(saved) => <CallbackBaseForm saved={saved} onBusy={setBusy} onClose={onClose} />}
      </QueryView>
    </Modal>
  )
}

function CallbackBaseForm({
  saved,
  onBusy,
  onClose,
}: {
  saved: { notify_base_url: string; effective_base: string; public_base_url: string }
  onBusy: (busy: boolean) => void
  onClose: () => void
}) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateBilling()
  const [value, setValue] = useState(saved.notify_base_url)
  const [errors, setErrors] = useState<Record<string, string>>({})

  const save = useMutation({
    mutationFn: () => api.put('v1/payment-settings', paymentSettingsSchema, { body: { notify_base_url: value.trim() } }),
    onMutate: () => onBusy(true),
    onSuccess: () => {
      toast('已保存。BTCPay 商店里的 Webhook 地址要同步改，旧地址先别下线')
      void invalidate()
      onClose()
    },
    onError: (e) => fail(e, setErrors),
    onSettled: () => onBusy(false),
  })

  return (
    <form
      id={FORM}
      data-slot="callback-base"
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault()
        if (value.trim() === saved.notify_base_url) onClose()
        else save.mutate()
      }}
    >
      <div className="flex flex-col gap-1">
        <span className="text-label text-muted-foreground">现在生效</span>
        <code className="font-mono text-label break-all">{saved.effective_base}/v1/webhooks/payments/&lt;渠道编码&gt;</code>
      </div>
      <Input
        label="回调地址前缀"
        mono
        placeholder={saved.public_base_url}
        hint="留空用站点地址"
        value={value}
        onChange={(e) => {
          setValue(e.target.value)
          setErrors({})
        }}
        error={errors.notify_base_url}
        disabled={save.isPending}
      />
    </form>
  )
}
