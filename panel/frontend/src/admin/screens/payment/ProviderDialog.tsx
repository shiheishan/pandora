import { useState } from 'react'
import { useApi } from '../../../shell/runtime'
import { Button, Checkbox, Input, Modal, Select, useToast } from '../../../ui'
import { Fold } from '../../kit'
import { useFailure, useIntentKey } from '../../actions'
import { providerWrittenSchema, useInvalidateBilling, useProviders, useTestProvider, type Provider } from '../billing/queries'
import css from '../billing/Billing.module.css'
import {
  PROVIDER_ADAPTERS,
  adapterLabel,
  credentialLabels,
  emptyProviderForm,
  hasMoreError,
  minAmountHint,
  moreSummary,
  providerBody,
  providerFormFrom,
  providerProblems,
  switchAdapter,
  setMethodsText,
  type ProviderForm,
} from './provider-form'
import { methodLabel } from '../billing/logic'
import { keepErrors } from '../marketing/logic'
import { providerTestText, secretLine } from './providers'
import { ProviderCreated } from './ProviderCreated'
import { CredentialNote, FeeFields } from './ProviderFields'

/** 新建（editing 为空）或编辑在线渠道。每次打开都是一张新表单，也是一次新的写意图；新建成功后接着走收尾那一步 */
export function ProviderDialog({ open, editing, onStart, onClose }: { open: boolean; editing: Provider | null; onStart: (p: Provider) => Promise<boolean>; onClose: () => void }) {
  return open ? <ProviderFlow key={editing?.id ?? 'new'} editing={editing} onStart={onStart} onClose={onClose} /> : null
}

function ProviderFlow({ editing, onStart, onClose }: { editing: Provider | null; onStart: (p: Provider) => Promise<boolean>; onClose: () => void }) {
  const providers = useProviders()
  const toast = useToast()
  const [created, setCreated] = useState<Provider | null>(null)
  // 建渠道的接口只回编码，回调地址要重取列表才有；取不到就退回原来的提示，渠道已经建好，不能让人再点一次创建
  const onCreated = async (code: string) => {
    const made = (await providers.refetch()).data?.find((p) => p.code === code)
    if (made) return setCreated(made)
    toast(`渠道 ${code} 已创建，默认不收新单，核对无误后在列表里打开`)
    onClose()
  }
  if (created) return <ProviderCreated provider={created} onStart={onStart} onClose={onClose} />
  return <ProviderFormModal editing={editing} onCreated={onCreated} onClose={onClose} />
}

function ProviderFormModal({ editing, onCreated, onClose }: { editing: Provider | null; onCreated: (code: string) => Promise<void>; onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateBilling()
  const mode = editing ? 'edit' : 'create'
  const [form, setForm] = useState<ProviderForm>(() => (editing ? providerFormFrom(editing) : emptyProviderForm()))
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const [more, setMore] = useState(false)
  // 收起的字段有错就展开并留着：只跟着 errors 展开的话，管理员一改那个框错误就清空，折叠块当场收起
  const showErrors = (next: Record<string, string>) => {
    setErrors(next)
    if (hasMoreError(next)) setMore(true)
  }
  const testProvider = useTestProvider()
  const [testing, setTesting] = useState(false)
  const [tested, setTested] = useState<ReturnType<typeof providerTestText> | null>(null)
  const existing = editing ? { hasCredentials: editing.has_credentials, hasWebhookSecret: editing.has_webhook_secret, baseURL: editing.base_url } : undefined
  const recheck = (next: ProviderForm) => setErrors((shown) => keepErrors(shown, providerProblems(next, mode, existing)))
  const set = <K extends keyof ProviderForm>(key: K, value: ProviderForm[K]) => {
    setForm((f) => ({ ...f, [key]: value }))
    recheck({ ...form, [key]: value })
    setTested(null)
  }

  // 用表单里的值（含没保存的）测一次连通；只在编辑已有渠道时有，新建要先保存
  const test = async () => {
    if (!editing) return
    setTesting(true)
    setTested(null)
    try {
      setTested(providerTestText(await testProvider(editing.code, providerBody(form, 'edit'))))
    } catch (e) {
      fail(e, { fields: showErrors })
    } finally {
      setTesting(false)
    }
  }

  const submit = async () => {
    const problems = providerProblems(form, mode, existing)
    if (Object.keys(problems).length) return showErrors(problems)
    const body = providerBody(form, mode)
    setBusy(true)
    try {
      if (editing) {
        const r = await api.put(`v1/payment-providers/${encodeURIComponent(editing.code)}`, providerWrittenSchema, {
          body,
          idempotencyKey: intent.keyFor([editing.code, body]),
        })
        toast(`${form.display_name.trim()} 已保存${r.credentials_changed ? '，凭据已更新' : ''}，结账页最多 5 分钟内生效`)
        intent.reset()
        onClose()
      } else {
        const r = await api.post('v1/payment-providers', providerWrittenSchema, { body, idempotencyKey: intent.keyFor(body) })
        intent.reset()
        await onCreated(r.code)
      }
    } catch (e) {
      fail(e, { fields: showErrors, intent })
    } finally {
      setBusy(false)
      void invalidate()
    }
  }

  const cred = credentialLabels(form.adapter)
  const baseLabel = form.adapter === 'btcpay' ? 'BTCPay 服务地址' : form.adapter === 'coinpayments' || form.adapter === 'coinbase' ? 'API 地址' : '站点地址'
  const basePlaceholder =
    form.adapter === 'btcpay' ? 'https://btcpay.example.com' : form.adapter === 'coinpayments' ? 'https://a-api.coinpayments.net' : 'https://pay.example.com'
  const baseHint = form.adapter === 'coinpayments' || form.adapter === 'coinbase' ? '留空用官方地址' : undefined

  return (
    <Modal
      open
      size="md"
      onClose={onClose}
      dismissible={!busy}
      title={editing ? `编辑 ${editing.display_name}` : `新建${adapterLabel(form.adapter)}渠道`}
      footerStart={
        editing && (
          <Button size="dialog" variant="text" busy={testing} disabled={busy} onClick={() => void test()}>
            测试连通
          </Button>
        )
      }
      actions={
        <>
          <Button size="dialog" onClick={onClose} disabled={busy}>
            取消
          </Button>
          <Button size="dialog" variant="primary" busy={busy} onClick={() => void submit()}>
            {editing ? '保存' : '创建'}
          </Button>
        </>
      }
    >
      <div className={css.dialogBody}>
        {!editing && (
          <Select
            label="渠道类型"
            options={PROVIDER_ADAPTERS.map((a) => ({ value: a.value, label: a.label }))}
            value={form.adapter}
            onChange={(e) => {
              setForm((f) => switchAdapter(f, e.target.value as ProviderForm['adapter']))
              setErrors({})
            }}
          />
        )}
        <div className={css.grid2}>
          <Input label="名称" hint="用户在结账页看到" value={form.display_name} onChange={(e) => set('display_name', e.target.value)} error={errors.display_name} />
          <Input
            label="渠道编码"
            mono
            placeholder="如 epay2"
            hint="建后不可改"
            value={form.code}
            onChange={(e) => set('code', e.target.value)}
            error={errors.code}
            disabled={editing !== null}
            data-autofocus={editing ? undefined : ''}
          />
        </div>
        <Input
          label={baseLabel}
          mono
          placeholder={basePlaceholder}
          hint={baseHint}
          value={form.base_url}
          onChange={(e) => set('base_url', e.target.value)}
          error={errors.base_url}
        />
        <div className={cred.merchant === '' ? undefined : css.grid2}>
          {cred.merchant !== '' && (
            <Input
              label={cred.merchant}
              mono
              autoComplete="off"
              value={form.merchant_id}
              onChange={(e) => set('merchant_id', e.target.value)}
              error={errors.merchant_id}
            />
          )}
          <Input
            label={cred.key}
            mono
            type="password"
            autoComplete="new-password"
            placeholder={editing?.has_credentials ? '留空表示不改' : undefined}
            hint={secretLine(editing?.key_info ?? null)}
            value={form.key}
            onChange={(e) => set('key', e.target.value)}
            error={errors.key}
          />
        </div>
        {(form.adapter === 'btcpay' || form.adapter === 'coinbase') && (
          <Input
            label="Webhook 密钥"
            mono
            type="password"
            autoComplete="new-password"
            placeholder={editing?.has_webhook_secret ? '留空表示不改' : undefined}
            hint={secretLine(editing?.webhook_secret_info ?? null)}
            value={form.webhook_secret}
            onChange={(e) => set('webhook_secret', e.target.value)}
            error={errors.webhook_secret}
          />
        )}
        <CredentialNote adapter={form.adapter} />
        <Fold title="更多设置" hint={moreSummary(form)} open={more} onToggle={setMore}>
          {form.adapter === 'epay' && (
            <div className={css.grid2}>
              <Input
                label="支付类型"
                mono
                autoComplete="off"
                placeholder="alipay, wxpay"
                hint="逗号分隔"
                value={form.methods_text}
                onChange={(e) => {
                  setForm((f) => setMethodsText(f, e.target.value))
                  recheck(setMethodsText(form, e.target.value))
                  setTested(null)
                }}
                error={errors.methods}
              />
              <Select
                label="默认方式"
                hint="用户没选方式时用它"
                options={form.methods.map((m) => ({ value: m, label: methodLabel(m) }))}
                value={form.default_method}
                onChange={(e) => set('default_method', e.target.value)}
                error={errors.default_method}
                disabled={form.methods.length === 0}
              />
            </div>
          )}
          <FeeFields form={form} errors={errors} set={set} />
          <div className={css.grid2}>
            <Input
              label="最低付款额"
              suffix="元"
              inputMode="decimal"
              hint={minAmountHint(mode)}
              value={form.min_amount}
              onChange={(e) => set('min_amount', e.target.value)}
              error={errors.min_amount}
            />
            <Input
              label="通知域名"
              mono
              placeholder="https://pay-cb.example.com"
              hint="留空沿用全局回调前缀"
              value={form.notify_domain}
              onChange={(e) => set('notify_domain', e.target.value)}
              error={errors.notify_domain}
            />
          </div>
          {form.adapter === 'epay' && (
            <div className={css.grid2}>
              <Input label="下单路径" mono value={form.submit_path} onChange={(e) => set('submit_path', e.target.value)} error={errors.submit_path} />
              <Input label="查询接口路径" mono value={form.api_path} onChange={(e) => set('api_path', e.target.value)} error={errors.api_path} />
            </div>
          )}
          <Checkbox
            label="允许内网或 http 地址（仅开发环境）"
            checked={form.allow_private_host}
            onChange={(e) => set('allow_private_host', e.target.checked)}
          />
          {errors.allow_private_host && <span className={`${css.small} ${css.tone_danger}`}>{errors.allow_private_host}</span>}
        </Fold>
        {/* 结果的位置一直占着：测完才冒出来的话，整个弹窗会跳一下 */}
        {editing && (
          <p role="status" className={`${css.small} ${tested ? (tested.tone === 'ok' ? css.tone_ok : css.tone_danger) : ''}`}>
            {tested?.text ?? '测试连通用的是上面现在填的内容，不产生订单'}
          </p>
        )}
      </div>
    </Modal>
  )
}
