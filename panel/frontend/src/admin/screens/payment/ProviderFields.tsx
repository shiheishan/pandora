import { Input } from '../../../ui'
import css from '../billing/Billing.module.css'
import type { ProviderForm } from './provider-form'

export function FeeFields({
  form,
  errors,
  set,
}: {
  form: ProviderForm
  errors: Record<string, string>
  set: <K extends keyof ProviderForm>(key: K, value: ProviderForm[K]) => void
}) {
  return (
    <div className={css.grid2}>
      <Input
        label="固定手续费"
        suffix="元"
        hint="向用户加收，用余额付不收"
        inputMode="decimal"
        value={form.fee_fixed}
        onChange={(e) => set('fee_fixed', e.target.value)}
        error={errors.fee_fixed}
      />
      <Input
        label="比例手续费"
        suffix="%"
        inputMode="decimal"
        value={form.fee_percent}
        onChange={(e) => set('fee_percent', e.target.value)}
        error={errors.fee_percent}
      />
    </div>
  )
}

/** 填凭据时才用得上的一句：密钥去哪拿、对方后台要关什么。回调地址在建好后的那一步给 */
export function CredentialNote({ adapter }: { adapter: ProviderForm['adapter'] }) {
  if (adapter === 'btcpay') return <p className={css.small}>Webhook 密钥和 BTCPay「Settings › Webhooks」里填的相同。</p>
  if (adapter === 'coinbase') return <p className={css.small}>Webhook 密钥是 Coinbase Commerce「Webhook subscriptions」里的 Shared secret。</p>
  if (adapter === 'coinpayments') return <p className={css.small}>在 CoinPayments 商户后台关闭「接受部分付款」，少付容差设为 0。</p>
  return null
}
