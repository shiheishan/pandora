import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useApi } from '../../../shell/runtime'
import { Button, Input, Modal, Switch, useToast } from '../../../ui'
import { useFailure } from '../../actions'
import { renewalPriceBody, renewalPriceErrors, renewalPriceFormFrom, type RenewalPriceForm } from './renewal-price'
import billingCss from './Billing.module.css'
import css from './Orders.module.css'
import { renewalPriceSettingsSchema, type RenewalPriceSettings } from './schemas'

// 放在 billing 前缀下：useInvalidateBilling 整段失效时一并刷新
const RENEWAL_PRICE_KEY = ['admin', 'billing', 'renewal-price'] as const

/** 续费保持原价的设置（套餐编辑页的改价提示也读它） */
export function useRenewalPrice() {
  const api = useApi()
  return useQuery({
    queryKey: RENEWAL_PRICE_KEY,
    queryFn: ({ signal }) => api.get('v1/settings/renewal-price', renewalPriceSettingsSchema, { signal }),
  })
}

export function RenewalPriceDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  return open ? <RenewalPriceFormView onClose={onClose} /> : null
}

function RenewalPriceFormView({ onClose }: { onClose: () => void }) {
  const api = useApi()
  const client = useQueryClient()
  const toast = useToast()
  const fail = useFailure()
  const q = useRenewalPrice()
  const [draft, setDraft] = useState<RenewalPriceForm | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})

  const save = useMutation({
    mutationFn: (body: RenewalPriceSettings) => api.post('v1/settings/renewal-price', renewalPriceSettingsSchema, { body }),
    onSuccess: () => {
      toast('续费价格设置已保存')
      void client.invalidateQueries({ queryKey: RENEWAL_PRICE_KEY })
      onClose()
    },
    onError: (e) => fail(e, (f) => setErrors(f)),
  })

  const form = draft ?? (q.data ? renewalPriceFormFrom(q.data) : null)
  const submit = () => {
    if (!form) return
    const local = renewalPriceErrors(form)
    if (Object.keys(local).length) return setErrors(local)
    setErrors({})
    save.mutate(renewalPriceBody(form))
  }

  return (
    <Modal
      open
      onClose={onClose}
      dismissible={!save.isPending}
      title="续费价格"
      actions={
        <>
          <Button size="dialog" onClick={onClose} disabled={save.isPending}>取消</Button>
          <Button size="dialog" variant="primary" busy={save.isPending} disabled={!form} onClick={submit}>保存</Button>
        </>
      }
    >
      {!form ? (
        <p>加载中…</p>
      ) : (
        <div className={billingCss.dialogBody}>
          <Switch
            label="老用户续费保持原价"
            checked={form.keep_price}
            disabled={save.isPending}
            onChange={(e) => setDraft({ ...form, keep_price: e.target.checked })}
          />
          <Input
            label="到期后原价保留几天"
            hint="1 到 30 天，缺省 3 天"
            suffix="天"
            inputMode="numeric"
            value={form.keep_days}
            error={errors.keep_days}
            disabled={save.isPending}
            onChange={(e) => {
              setDraft({ ...form, keep_days: e.target.value })
              if (errors.keep_days) setErrors((prev) => ({ ...prev, keep_days: '' }))
            }}
          />
          <p className={css.small}>
            打开后，套餐涨价时老用户续同一个时长仍按他原来的价格（现价更低时按现价），优惠券在这个价上再减；到期超过保留天数、换时长或新购按现价。保存后下一次续费报价即生效，关掉就回到全部按现价。
          </p>
        </div>
      )}
    </Modal>
  )
}
