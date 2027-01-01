import { useState } from 'react'
import { HelpTip } from '@/components/ui/help-tip'
import { Button, Checkbox, focusFirstError, Input, QueryView, Reveal, Select, Switch, TextArea, useToast } from '../../../ui'
import { Callout, Fold } from '../../kit'
import { keepErrors } from '../marketing/logic'
import { formatCount } from '../../../core/format'
import { useUserGroups } from '../users/queries'
import { assignableGroups, groupOptionLabel } from '../users/groups'
import { usePlanPools, VISIBILITIES, type PlanDetail, type Visibility } from './queries'
import css from './Detail.module.css'
import {
  boostBrief,
  canSyncExisting,
  editBody,
  editDirty,
  editFieldKey,
  editForm,
  editProblems,
  hasExtraError,
  MAX_BOOST_TIERS,
  resetBrief,
  savedToast,
  type BoostRowForm,
  type EditForm,
} from './form'
import {
  DESCRIPTION_HINT,
  pickPool,
  poolBindingWarning,
  resetLimitLabel,
  trafficFieldLabel,
  VISIBILITY_LABELS,
  type Fields,
} from './logic'
import { OnceSection, ResetFields, Section, TierSection } from './PlanFields'
import { useSavePlan } from './write'
import { useRenewalPrice } from '../billing/RenewalPriceDialog'
import { repriceHint } from '../billing/renewal-price'

const VISIBILITY_OPTIONS = VISIBILITIES.map((v) => ({ value: v, label: VISIBILITY_LABELS[v] }))

/** 表单里有输入框能标出来的错误键；其余（如 pool_ids、update_existing）集中列在保存按钮上面 */
function shownKey(k: string): boolean {
  return (
    /^(name|description|traffic_bytes|max_devices|max_conns|throttle_kbps|unit_amount|validity_days|visible_group_ids|reset\.price|reset\.limit)$/.test(k) ||
    /^tier\./.test(k) ||
    /^boosts\.\d+\.(traffic_bytes|price)$/.test(k)
  )
}

/**
 * 套餐详情的一张表单（2026-11-29 照 GVBoard）：改完点一次「保存」全部生效。
 * base 是表单打开时的套餐快照；别人在这期间改过（row_version 变了）时，没改过表单就静默载入最新，改过就提示。
 */
export function PlanEditForm({ plan }: { plan: PlanDetail }) {
  const toast = useToast()
  const renewalPrice = useRenewalPrice()
  const { busy, save } = useSavePlan()
  const [base, setBase] = useState(plan)
  const [form, setForm] = useState<EditForm>(() => editForm(plan))
  const [errors, setErrors] = useState<Fields>({})
  const [pending, setPending] = useState(false)
  const [resetOpen, setResetOpen] = useState(false)
  const [boostOpen, setBoostOpen] = useState(false)

  const dirty = editDirty(form, base)
  const stale = !pending && plan.row_version !== base.row_version
  if (stale && !dirty) {
    // 没动过表单：直接换成最新的（React 允许在渲染里按新 props 调整 state）
    setBase(plan)
    setForm(editForm(plan))
  }

  const set = (patch: Partial<EditForm>) => {
    setForm((f) => ({ ...f, ...patch }))
    setErrors((shown) => keepErrors(shown, editProblems({ ...form, ...patch }, base.kind)))
  }
  // 收起的字段有错就展开并留着：改字段会清掉错误，只跟着 errors 展开的话会当场收起
  const showErrors = (next: Fields) => {
    setErrors(next)
    if (hasExtraError(next)) setResetOpen(true)
    if (Object.keys(next).some((k) => k.startsWith('boosts'))) setBoostOpen(true)
    focusFirstError()
  }
  const reload = () => {
    setBase(plan)
    setForm(editForm(plan))
    setErrors({})
  }

  const submit = async () => {
    const problems = editProblems(form, base.kind)
    if (Object.keys(problems).length > 0) {
      showErrors(problems)
      toast('有几处没填对，看标红的地方', 'danger')
      return
    }
    const body = editBody(form, base)
    setPending(true)
    const res = await save(base.id, body, (f) => showErrors(Object.fromEntries(Object.entries(f).map(([k, v]) => [editFieldKey(k), v]))))
    if (res) {
      setBase(res.plan)
      setForm(editForm(res.plan))
      setErrors({})
      toast(savedToast(body, res.synced_subscriptions))
    }
    setPending(false)
  }

  const sub = base.kind === 'subscription'
  const reprice = repriceHint(renewalPrice.data)
  const canSave = dirty || form.publish || form.updateExisting
  const loose = Object.entries(errors).filter(([k]) => !shownKey(k))

  return (
    <div className={css.form}>
      {stale && dirty && (
        <Callout
          action={
            <Button size="sm" onClick={reload}>
              载入最新
            </Button>
          }
        >
          别人刚改过这个套餐。载入最新会丢掉你这里没保存的改动。
        </Callout>
      )}

      <Section title="基本资料">
        <Input label="名称" value={form.name} onChange={(e) => set({ name: e.target.value })} error={errors.name} />
        <TextArea label="说明" hint={DESCRIPTION_HINT} rows={5} value={form.description} onChange={(e) => set({ description: e.target.value })} error={errors.description} />
      </Section>

      {sub ? (
        <TierSection tiers={form.tiers} errors={errors} reprice={reprice} onChange={(key, value) => set({ tiers: { ...form.tiers, [key]: value } })} />
      ) : (
        <OnceSection value={form.once} errors={errors} onChange={(once) => set({ once })} />
      )}

      <Section title="用量" hint={sub ? '老用户默认下个周期切换' : undefined}>
        <div className={css.grid2}>
          <Input inputMode="numeric" label={trafficFieldLabel(base.kind, base.traffic_reset)} suffix="GB" placeholder="留空为不限" value={form.usage.gb} onChange={(e) => set({ usage: { ...form.usage, gb: e.target.value } })} error={errors.traffic_bytes} />
          <Input inputMode="numeric" label="同时在线设备" suffix="台" placeholder="留空为不限" value={form.usage.devices} onChange={(e) => set({ usage: { ...form.usage, devices: e.target.value } })} error={errors.max_devices} />
          <Input inputMode="numeric" label="同时连接数上限" placeholder="留空为不限" value={form.usage.conns} onChange={(e) => set({ usage: { ...form.usage, conns: e.target.value } })} error={errors.max_conns} />
          <Input inputMode="numeric" label="限速" suffix="Mbps" placeholder="留空为不限速" value={form.usage.mbps} onChange={(e) => set({ usage: { ...form.usage, mbps: e.target.value } })} error={errors.throttle_kbps} />
        </div>
      </Section>

      <PoolField planId={base.id} picked={form.poolIds} onPick={(ids) => set({ poolIds: ids })} />

      <Section title="销售">
        <div>
          <Select label="可见范围" options={VISIBILITY_OPTIONS} value={form.sales.visibility} onChange={(e) => set({ sales: { ...form.sales, visibility: e.target.value as Visibility } })} />
          <Reveal open={form.sales.visibility === 'group'} className={css.revealed}>
            <GroupPicker picked={form.sales.groupIds} onChange={(ids) => set({ sales: { ...form.sales, groupIds: ids } })} error={errors.visible_group_ids} />
          </Reveal>
        </div>
        <div className={css.toggles}>
          <Switch label="允许新购" checked={form.sales.allowNew} onChange={(e) => set({ sales: { ...form.sales, allowNew: e.target.checked } })} />
          {sub && <Switch label="允许续费" checked={form.sales.allowRenewal} onChange={(e) => set({ sales: { ...form.sales, allowRenewal: e.target.checked } })} />}
          <Switch label="允许从其他套餐变更过来" checked={form.sales.allowUpgrade} onChange={(e) => set({ sales: { ...form.sales, allowUpgrade: e.target.checked } })} />
          <Switch label="标为推荐" checked={form.sales.recommended} onChange={(e) => set({ sales: { ...form.sales, recommended: e.target.checked } })} />
        </div>
      </Section>

      <Section title="加购">
        <Fold title="付费重置流量" hint={resetBrief(form.reset)} open={resetOpen} onToggle={setResetOpen}>
          <ResetFields value={form.reset} limitLabel={resetLimitLabel(base.kind, base.traffic_reset)} errors={errors} onChange={(reset) => set({ reset })} />
        </Fold>
        {sub && (
          <Fold title="流量加油包" hint={boostBrief(form.boosts)} open={boostOpen} onToggle={setBoostOpen}>
            <BoostField rows={form.boosts} errors={errors} onChange={(rows) => set({ boosts: rows })} />
          </Fold>
        )}
      </Section>

      <div className={css.saveBar}>
        {loose.length > 0 && (
          <p className={css.fieldError} role="alert">
            {loose.map(([, v]) => v).join('；')}
          </p>
        )}
        <div className={css.saveRow}>
          {canSyncExisting(base) && (
            <span className={css.inline}>
              <Checkbox label="同时更新老用户" checked={form.updateExisting} onChange={(e) => set({ updateExisting: e.target.checked })} />
              <HelpTip title="同时更新老用户">
                勾上：在用的订阅马上换成新的流量、设备数、连接数和限速，送的流量和已用流量都保留。不勾：老用户下个周期再换。
              </HelpTip>
              {form.updateExisting && <span className={css.mutedSmall}>保存后 {formatCount(base.active_subscriptions)} 份在用订阅马上换成新用量</span>}
            </span>
          )}
          {base.status === 'draft' && <Checkbox label="保存后上架（开始售卖）" checked={form.publish} onChange={(e) => set({ publish: e.target.checked })} />}
          <div className={css.saveActions}>
          <Button disabled={!dirty || busy} onClick={reload}>
            还原
          </Button>
          <Button variant="primary" busy={busy} disabled={!canSave} onClick={() => void submit()}>
            保存
          </Button>
          </div>
        </div>
      </div>
    </div>
  )
}

/** 权限组：照 Xboard 一个下拉选一个，保存后生效 */
function PoolField({ planId, picked, onPick }: { planId: string; picked: string[]; onPick: (ids: string[]) => void }) {
  const poolsQuery = usePlanPools(planId)
  return (
    <Section title="权限组" hint="保存就生效，老用户的节点也跟着换">
      <QueryView query={poolsQuery} rows={2} empty={null} isEmpty={() => false}>
        {(pools) => {
          const warning = poolBindingWarning(pools, picked)
          return (
            <>
              {picked.length > 1 && <Callout>这个套餐现在绑了 {picked.length} 个权限组（旧数据）。在下面选一个，保存后就只绑它。</Callout>}
              {pools.length === 0 ? (
                <p className={css.mutedSmall}>还没有可用的权限组，先到「节点 › 权限组」建一个。</p>
              ) : (
                <Select
                  aria-label="权限组"
                  placeholder="请选择"
                  options={pools.map((pool) => ({ value: pool.id, label: pool.name }))}
                  value={picked.length === 1 ? picked[0] : ''}
                  onChange={(e) => onPick(pickPool(e.target.value))}
                />
              )}
              {warning && <p className={css.warnNote}>{warning}</p>}
            </>
          )
        }}
      </QueryView>
    </Section>
  )
}

/** 流量加油包：每档流量 + 价格，至多 MAX_BOOST_TIERS 档，空 = 不卖 */
function BoostField({ rows, errors, onChange }: { rows: BoostRowForm[]; errors: Fields; onChange: (rows: BoostRowForm[]) => void }) {
  const setRow = (i: number, patch: Partial<BoostRowForm>) => onChange(rows.map((r, j) => (j === i ? { ...r, ...patch } : r)))
  return (
    <>
      <p className={css.mutedSmall}>买到的流量只在本周期有效。</p>
      {rows.map((r, i) => (
        <div key={i} className={css.boostRow}>
          <Input inputMode="numeric" label={`第 ${i + 1} 档流量`} suffix="GB" value={r.gb} onChange={(e) => setRow(i, { gb: e.target.value })} error={errors[`boosts.${i}.traffic_bytes`]} />
          <Input inputMode="decimal" label="价格" suffix="元" value={r.price} onChange={(e) => setRow(i, { price: e.target.value })} error={errors[`boosts.${i}.price`]} />
          <Button variant="danger" size="sm" aria-label={`删除第 ${i + 1} 档`} onClick={() => onChange(rows.filter((_, j) => j !== i))}>
            删除
          </Button>
        </div>
      ))}
      <div>
        <Button size="sm" disabled={rows.length >= MAX_BOOST_TIERS} onClick={() => onChange([...rows, { gb: '', price: '' }])}>
          添加一档
        </Button>
      </div>
    </>
  )
}

function GroupPicker({ picked, onChange, error }: { picked: readonly string[]; onChange: (ids: string[]) => void; error?: string }) {
  const groups = useUserGroups()
  const toggle = (id: string) => onChange(picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id])
  const [initial] = useState(() => [...picked])
  const shown = assignableGroups(groups.data ?? [], [...initial, ...picked])
  return (
    <fieldset className={`${css.stack} ${css.fieldset}`}>
      <legend className={css.legend}>可见的用户组</legend>
      {groups.data && shown.length === 0 ? (
        <p className={css.mutedSmall}>还没有可选的用户组，先到「用户 · 用户组」建一个或启用。</p>
      ) : (
        <div className={css.toggles}>
          {shown.map((g) => (
            <Checkbox key={g.id} label={groupOptionLabel(g)} checked={picked.includes(g.id)} onChange={() => toggle(g.id)} />
          ))}
        </div>
      )}
      {error && (
        <p className={css.fieldError} role="alert">
          {error}
        </p>
      )}
    </fieldset>
  )
}
