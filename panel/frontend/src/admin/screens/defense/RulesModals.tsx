import { useState, type FormEvent } from 'react'
import { noContent } from '../../../core/api'
import { useApi } from '../../../shell/runtime'
import { Button, Input, Modal, Select, useToast } from '../../../ui'
import { useFailure, useIntentKey, useInvalidateDefense } from './queries'
import {
  LEVEL_LABEL,
  NOTE_MAX,
  POLICY_MODES,
  buildPolicyBody,
  buildRuleBody,
  buildWriteReason,
  canEnforce,
  defaultTTL,
  emptyRuleForm,
  evidenceBrief,
  ttlOptions,
  ttlText,
  type PolicyForm,
  type RuleForm,
} from './rules'
import { policySchema, ruleSchema, type DefenseMode, type DefensePolicy, type DefenseRule } from './schemas'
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
        <Input label="原因" placeholder="为什么封这个来源" value={form.note} error={errors.note} hint={`选填，最多 ${NOTE_MAX} 字；会进审计`} onChange={(e) => set('note', e.target.value)} />
        <button type="submit" hidden />
      </form>
    </Modal>
  )
}

/** 确认一条自动提议的 L5：可以把有效期改短；必须写确认原因 */
export function ConfirmRuleModal({ rule, onClose }: { rule: DefenseRule; onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateDefense()
  const options = ttlOptions(5)
  const initial = options.some((o) => o.value === String(rule.ttl_seconds)) ? String(rule.ttl_seconds) : defaultTTL(5)
  const [ttl, setTtl] = useState(initial)
  const [note, setNote] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const submit = async () => {
    const built = buildWriteReason(note)
    if (!built.ok) return setError(built.error)
    setBusy(true)
    const body = { ttl_seconds: Number(ttl), note: built.note }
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
        <Input
          label="确认原因"
          placeholder="为什么确认长期封禁"
          value={note}
          error={error}
          hint={`选填，最多 ${NOTE_MAX} 字`}
          onChange={(e) => {
            setNote(e.target.value)
            setError('')
          }}
        />
        <div className={css.noteQuiet}>提议默认 {ttlText(rule.ttl_seconds)}；从确认这一刻起算，到期自动解除。</div>
      </div>
    </Modal>
  )
}

/** 撤销一条生效中的规则，或驳回一条待确认的提议：必须写原因 */
export function RevokeRuleModal({ rule, onClose }: { rule: DefenseRule; onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateDefense()
  const [note, setNote] = useState('')
  const [error, setError] = useState('')
  const pending = rule.status === 'pending'
  const revoke = async () => {
    const built = buildWriteReason(note)
    if (!built.ok) return setError(built.error)
    const body = { note: built.note }
    try {
      await api.delete(`v1/node-defense/rules/${rule.id}`, noContent, { body, idempotencyKey: intent.keyFor({ id: rule.id, ...body }) })
      intent.reset()
      toast(pending ? '已驳回提议' : '已撤销规则，节点会很快放行')
      onClose()
    } catch (e) {
      fail(e, { intent })
    } finally {
      void invalidate()
    }
  }
  return (
    <Modal
      open
      onClose={onClose}
      eyebrow="敏感操作 · 需要重新认证"
      title={pending ? '驳回这条提议？' : '撤销这条规则？'}
      subtitle={`${rule.prefix} · ${LEVEL_LABEL[rule.level]}`}
      size={480}
      actions={
        <>
          <Button size="dialog" onClick={onClose}>
            取消
          </Button>
          <Button size="dialog" variant="danger" onClick={() => void revoke()}>
            {pending ? '驳回' : '撤销'}
          </Button>
        </>
      }
    >
      <div className={css.form}>
        <div className={css.rowDesc}>
          {pending ? '驳回后不会生效；该来源再次达到阈值时系统会重新提议。' : '撤销后下一版规则包里不再有它，节点收到后立即放行。'}
        </div>
        <Input
          label="原因"
          placeholder={pending ? '为什么驳回' : '为什么撤销'}
          value={note}
          error={error}
          hint={`选填，最多 ${NOTE_MAX} 字；会进审计`}
          onChange={(e) => {
            setNote(e.target.value)
            setError('')
          }}
        />
      </div>
    </Modal>
  )
}

/** 改「国内机房」策略的模式：必须写原因；切到强制执行要先过误判回放门禁 */
export function PolicyModal({ policy, onClose }: { policy: DefensePolicy; onClose: () => void }) {
  return <PolicyDialog title="修改国内机房策略" mode={policy.mode} gate={policy} onClose={onClose} />
}

/** 改「外部情报灰名单」策略的模式：只降级不封禁，所以没有误判回放门禁；但旧版节点不认识灰名单规则，开之前要先升级节点 */
export function GreylistModal({ mode, onClose }: { mode: DefenseMode; onClose: () => void }) {
  return <PolicyDialog title="修改外部情报灰名单策略" mode={mode} greylist onClose={onClose} />
}

interface PolicyDialogProps {
  title: string
  mode: DefenseMode
  /** 国内机房策略才有误判回放门禁 */
  gate?: DefensePolicy
  greylist?: boolean
  onClose: () => void
}

function PolicyDialog({ title, mode, gate, greylist, onClose }: PolicyDialogProps) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateDefense()
  const [form, setForm] = useState<PolicyForm>({ mode, note: '' })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const policy = gate
  const blocked = form.mode === 'enforce' && policy !== undefined && !canEnforce(policy)

  const submit = async (event?: FormEvent) => {
    event?.preventDefault()
    if (blocked) return
    const built = buildPolicyBody(form, { mode }, greylist ? 'greylist' : undefined)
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
      title={title}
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
        {blocked && policy && (
          <div className={css.noteWarn}>
            误判回放门禁还没通过，不能切到“强制执行”：{policy.gate_reasons.length > 0 ? policy.gate_reasons.join('；') : '请先到“误判与豁免”页处理。'}
          </div>
        )}
        {greylist && (
          <div className={css.noteQuiet}>
            灰名单只会把未认证的来源降到 L2 / L3，不会丢弃连接。开启前请先把所有节点升级到支持灰名单的版本：旧版节点不认识这类规则，会拒收整个规则包。建议先开“仅观察”，看“本来会降级”的次数合理再强制执行。
          </div>
        )}
        <Input
          label="原因"
          placeholder="为什么改"
          value={form.note}
          error={errors.note}
          hint={`选填，最多 ${NOTE_MAX} 字`}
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
