import { useState, type FormEvent } from 'react'
import { noContent } from '../../../core/api'
import { useApi } from '../../../shell/runtime'
import { Button, ConfirmModal, Input, Modal, Select, useToast } from '../../../ui'
import { useFailure, useIntentKey, useInvalidateDefense } from './queries'
import {
  LEVEL_LABEL,
  NOTE_MAX,
  POLICY_MODES,
  buildPolicyBody,
  buildRuleBody,
  canEnforce,
  defaultTTL,
  emptyRuleForm,
  evidenceBrief,
  ttlOptions,
  ttlText,
  type PolicyForm,
  type RuleForm,
} from './rules'
import { policySchema, ruleSchema, type DefensePolicy, type DefenseRule } from './schemas'
import css from './defense.module.css'

const LEVEL_OPTIONS = [
  { value: '4', label: LEVEL_LABEL[4] },
  { value: '5', label: LEVEL_LABEL[5] },
]

/** 新增一条手工规则：直接生效，视为已确认 */
export function RuleModal({ onClose }: { onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateDefense()
  const [form, setForm] = useState<RuleForm>(emptyRuleForm)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const set = <K extends keyof RuleForm>(key: K, value: RuleForm[K]) => {
    setForm((f) => ({ ...f, [key]: value }))
    setErrors((e) => ({ ...e, [key]: '' }))
  }
  const setLevel = (raw: string) => {
    const level = raw === '5' ? 5 : 4
    setForm((f) => ({ ...f, level, ttl: defaultTTL(level) }))
  }

  const submit = async (event?: FormEvent) => {
    event?.preventDefault()
    const built = buildRuleBody(form)
    if (!built.ok) return setErrors(built.errors)
    setBusy(true)
    try {
      await api.post('v1/node-defense/rules', ruleSchema, { body: built.body, idempotencyKey: intent.keyFor(built.body) })
      intent.reset()
      toast('已新增规则，正在下发给节点')
      onClose()
    } catch (e) {
      fail(e, { fields: setErrors, intent })
    } finally {
      setBusy(false)
      void invalidate()
    }
  }

  return (
    <Modal
      open
      onClose={onClose}
      eyebrow="敏感操作 · 需要重新认证"
      title="新增规则"
      subtitle="规则到期自动失效；与豁免重叠的地址不能封"
      size={480}
      dismissible={!busy}
      actions={
        <>
          <Button size="dialog" onClick={onClose} disabled={busy}>
            取消
          </Button>
          <Button size="dialog" variant="primary" busy={busy} onClick={() => void submit()}>
            新增
          </Button>
        </>
      }
    >
      <form onSubmit={(e) => void submit(e)} noValidate className={css.form}>
        <Input
          label="来源地址或网段"
          placeholder="203.0.113.9"
          mono
          value={form.prefix}
          error={errors.prefix}
          hint="IPv4 最宽 /16，IPv6 最宽 /32；单个 IPv6 地址按 /64 处理；整段机房请用策略"
          onChange={(e) => set('prefix', e.target.value)}
        />
        <Select label="级别" options={LEVEL_OPTIONS} value={String(form.level)} onChange={(e) => setLevel(e.target.value)} />
        <Select label="有效期" options={ttlOptions(form.level)} value={form.ttl} error={errors.ttl} onChange={(e) => set('ttl', e.target.value)} />
        <Input label="备注" placeholder="为什么封" value={form.note} error={errors.note} hint={`最多 ${NOTE_MAX} 字`} onChange={(e) => set('note', e.target.value)} />
        <button type="submit" hidden />
      </form>
    </Modal>
  )
}

/** 确认一条自动提议的 L5：可以把有效期改短 */
export function ConfirmRuleModal({ rule, onClose }: { rule: DefenseRule; onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateDefense()
  const options = ttlOptions(5)
  const initial = options.some((o) => o.value === String(rule.ttl_seconds)) ? String(rule.ttl_seconds) : defaultTTL(5)
  const [ttl, setTtl] = useState(initial)
  const [busy, setBusy] = useState(false)

  const submit = async () => {
    setBusy(true)
    const body = { ttl_seconds: Number(ttl) }
    try {
      await api.post(`v1/node-defense/rules/${rule.id}/confirm`, ruleSchema, { body, idempotencyKey: intent.keyFor({ id: rule.id, ...body }) })
      intent.reset()
      toast('已确认，规则开始生效')
      onClose()
    } catch (e) {
      fail(e, { intent })
    } finally {
      setBusy(false)
      void invalidate()
    }
  }

  return (
    <Modal
      open
      onClose={onClose}
      eyebrow="敏感操作 · 需要重新认证"
      title="确认长期封禁"
      subtitle={`${rule.prefix} · ${LEVEL_LABEL[5]}`}
      size={480}
      dismissible={!busy}
      actions={
        <>
          <Button size="dialog" onClick={onClose} disabled={busy}>
            取消
          </Button>
          <Button size="dialog" variant="primary" busy={busy} onClick={() => void submit()}>
            确认并生效
          </Button>
        </>
      }
    >
      <div className={css.form}>
        {evidenceBrief(rule) !== '' && <div className={css.rowDesc}>依据：{evidenceBrief(rule)}（30 天内被封 {rule.strikes} 次）</div>}
        <Select label="封禁时长" options={options} value={ttl} onChange={(e) => setTtl(e.target.value)} />
        <div className={css.noteQuiet}>提议默认 {ttlText(rule.ttl_seconds)}；从确认这一刻起算，到期自动解除。</div>
      </div>
    </Modal>
  )
}

/** 撤销一条生效中的规则，或驳回一条待确认的提议 */
export function RevokeRuleModal({ rule, onClose }: { rule: DefenseRule; onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateDefense()
  const pending = rule.status === 'pending'
  const revoke = async () => {
    try {
      await api.delete(`v1/node-defense/rules/${rule.id}`, noContent, { idempotencyKey: intent.keyFor({ id: rule.id }) })
      intent.reset()
      toast(pending ? '已驳回提议' : '已撤销规则，节点会很快放行')
    } catch (e) {
      fail(e, { intent })
    } finally {
      onClose()
      void invalidate()
    }
  }
  return (
    <ConfirmModal
      open
      tone="danger"
      title={pending ? '驳回这条提议？' : '撤销这条规则？'}
      body={
        <ul className={css.changes}>
          <li>
            {rule.prefix} · {LEVEL_LABEL[rule.level]}
          </li>
          <li className={css.changesNote}>
            {pending ? '驳回后不会生效；该来源再次达到阈值时系统会重新提议。' : '撤销后下一版规则包里不再有它，节点收到后立即放行。'}撤销需要二次认证，并写入审计。
          </li>
        </ul>
      }
      confirmLabel={pending ? '驳回' : '撤销'}
      onCancel={onClose}
      onConfirm={revoke}
    />
  )
}

/** 改「国内机房」策略的模式：必须写原因；切到强制执行要先过误判回放门禁 */
export function PolicyModal({ policy, onClose }: { policy: DefensePolicy; onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateDefense()
  const [form, setForm] = useState<PolicyForm>({ mode: policy.mode, note: '' })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const blocked = form.mode === 'enforce' && !canEnforce(policy)

  const submit = async (event?: FormEvent) => {
    event?.preventDefault()
    if (blocked) return
    const built = buildPolicyBody(form, policy)
    if (!built.ok) return setErrors(built.errors)
    setBusy(true)
    try {
      await api.put('v1/node-defense/policy', policySchema, { body: built.body, idempotencyKey: intent.keyFor(built.body) })
      intent.reset()
      toast('已修改策略，正在重新下发')
      onClose()
    } catch (e) {
      fail(e, { fields: setErrors, intent })
    } finally {
      setBusy(false)
      void invalidate()
    }
  }

  return (
    <Modal
      open
      onClose={onClose}
      eyebrow="敏感操作 · 需要重新认证"
      title="修改国内机房策略"
      subtitle="任何改动都要写原因，并进审计"
      size={520}
      dismissible={!busy}
      actions={
        <>
          <Button size="dialog" onClick={onClose} disabled={busy}>
            取消
          </Button>
          <Button size="dialog" variant="primary" busy={busy} disabled={blocked} onClick={() => void submit()}>
            保存
          </Button>
        </>
      }
    >
      <form onSubmit={(e) => void submit(e)} noValidate className={css.form}>
        <Select
          label="模式"
          options={POLICY_MODES.map((m) => ({ value: m.value, label: m.label }))}
          value={form.mode}
          error={errors.mode}
          onChange={(e) => {
            const mode = e.target.value as PolicyForm['mode']
            setForm((f) => ({ ...f, mode }))
            setErrors((x) => ({ ...x, mode: '' }))
          }}
        />
        {blocked && (
          <div className={css.noteWarn}>
            误判回放门禁还没通过，不能切到“强制执行”：{policy.gate_reasons.length > 0 ? policy.gate_reasons.join('；') : '请先到“误判与豁免”页处理。'}
          </div>
        )}
        <Input
          label="原因"
          placeholder="为什么改"
          value={form.note}
          error={errors.note}
          hint={`必填，最多 ${NOTE_MAX} 字`}
          onChange={(e) => {
            setForm((f) => ({ ...f, note: e.target.value }))
            setErrors((x) => ({ ...x, note: '' }))
          }}
        />
        <button type="submit" hidden />
      </form>
    </Modal>
  )
}
