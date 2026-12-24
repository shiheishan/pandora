import { useState } from 'react'
import { useApi } from '../../../shell/runtime'
import { Button, Checkbox, focusFirstError, Input, QueryView, Segmented, Select, TextArea, useToast } from '../../../ui'
import { DetailPage, Fold, SectionTitle } from '../../kit'
import { useIntentKey } from '../../actions'
import { planResponseSchema, useApplyPlan, usePlanToCopy, usePoolOptions, type PlanKind } from './queries'
import { keepErrors } from '../marketing/logic'
import { useCatalogFailure } from './failure'
import { PlanPreview } from './PlanPreview'
import { OnceSection, ResetFields, Section, TierSection } from './PlanFields'
import { previewFromForm } from './preview-model'
import { copyForm } from './list-actions'
import { createBody, createdToast, createFieldKey, createProblems, emptyCreate, extrasBrief, hasExtraError, type CreateForm } from './form'
import { DESCRIPTION_HINT, KIND_LABELS, pickPool, resetLimitLabel, TIERS, TRAFFIC_RESET_OPTIONS, trafficFieldLabel, type Fields } from './logic'
import css from './Detail.module.css'

interface Props {
  kind: PlanKind
  back: { href: string; label: string }
  onCreated: (id: string) => void
}

/** 新建套餐整页：地址 /plans/new，复制时 /plans/new?copy=<id>，用那个套餐的内容预填 */
export function PlanCreatePage({ copyId, ...props }: Props & { copyId: string | null }) {
  return copyId ? <CopyLoader key={copyId} id={copyId} {...props} /> : <CreateBody initial={emptyCreate(props.kind)} title="新建套餐" {...props} />
}

function CopyLoader({ id, ...props }: Props & { id: string }) {
  const source = usePlanToCopy(id)
  if (source.data) return <CreateBody initial={copyForm(source.data)} title={`复制「${source.data.name}」`} {...props} />
  return (
    <DetailPage back={props.back} title="新建套餐">
      <QueryView query={source} shape="detail" empty={null}>
        {() => null}
      </QueryView>
    </DetailPage>
  )
}

const KINDS: ReadonlyArray<{ value: PlanKind; hint: string }> = [
  { value: 'subscription', hint: '按周期付费，到期可以续费' },
  { value: 'one_time', hint: '付一次用到到期或用完，不能续费' },
]

function CreateBody({ initial, title, back, onCreated }: Omit<Props, 'kind'> & { initial: CreateForm; title: string }) {
  const api = useApi()
  const toast = useToast()
  const fail = useCatalogFailure()
  const intent = useIntentKey()
  const applyPlan = useApplyPlan()
  const pools = usePoolOptions()
  const [form, setForm] = useState<CreateForm>(initial)
  const [errors, setErrors] = useState<Fields>({})
  const [busy, setBusy] = useState(false)
  const [extras, setExtras] = useState(false)

  const set = (patch: Partial<CreateForm>) => {
    setForm((f) => ({ ...f, ...patch }))
    setErrors((shown) => keepErrors(shown, createProblems({ ...form, ...patch })))
  }
  // 收起的字段有错就展开并留着：改字段会清掉错误，只跟着 errors 展开的话会当场收起
  const showErrors = (next: Fields) => {
    setErrors(next)
    if (hasExtraError(next)) setExtras(true)
    focusFirstError()
  }

  const submit = async () => {
    const problems = createProblems(form)
    if (Object.keys(problems).length) return showErrors(problems)
    const body = createBody(form)
    setBusy(true)
    try {
      const res = await api.post('v1/plans', planResponseSchema, { body, idempotencyKey: intent.keyFor(['plan-create', body]) })
      intent.reset()
      void applyPlan(res.plan)
      toast(createdToast(form.publish))
      onCreated(res.plan.id)
    } catch (e) {
      fail(e, {
        fields: (fs) => showErrors(Object.fromEntries(Object.entries(fs).map(([k, v]) => [createFieldKey(k, form), v]))),
        intent,
      })
    } finally {
      setBusy(false)
    }
  }

  const sub = form.kind === 'subscription'
  const loose = Object.entries(errors).filter(([k]) => !KNOWN_KEYS.has(k))
  return (
    <DetailPage
      back={back}
      title={title}
      side={
        <div className={css.stack}>
          <SectionTitle>用户会看到</SectionTitle>
          <PlanPreview data={previewFromForm(form)} />
        </div>
      }
    >
      <div className={css.form}>
      <div className={css.stack}>
        <div className={css.choice}>
          <Segmented label="套餐类型" options={KINDS.map((k) => ({ value: k.value, label: KIND_LABELS[k.value] }))} value={form.kind} onChange={(kind) => set({ kind })} />
          <p className={css.mutedSmall}>{KINDS.find((k) => k.value === form.kind)?.hint}</p>
        </div>
        <Input label="名称" placeholder={sub ? '如：标准版' : '如：年度买断'} value={form.name} error={errors.name} onChange={(e) => set({ name: e.target.value })} />
      </div>

      {sub ? (
        <TierSection tiers={form.tiers} errors={errors} onChange={(key, value) => set({ tiers: { ...form.tiers, [key]: value } })} />
      ) : (
        <OnceSection value={{ amount: form.amount, days: form.days }} errors={errors} onChange={(once) => set(once)} />
      )}

      <Section title="流量与设备">
        {sub && (
          <div className={css.choice}>
            <Segmented
              label="流量清零方式"
              options={TRAFFIC_RESET_OPTIONS.map((o) => ({ value: o.value, label: o.label }))}
              value={form.trafficReset}
              onChange={(trafficReset) => set({ trafficReset })}
            />
            <p className={css.mutedSmall}>{TRAFFIC_RESET_OPTIONS.find((o) => o.value === form.trafficReset)?.hint}建好后不能改。</p>
          </div>
        )}
        {errors.traffic_reset && (
          <p className={css.fieldError} role="alert">
            {errors.traffic_reset}
          </p>
        )}
        <div className={css.grid2}>
          <Input label={trafficFieldLabel(form.kind, form.trafficReset)} suffix="GB" placeholder="留空为不限" inputMode="numeric" value={form.gb} error={errors.traffic_bytes} onChange={(e) => set({ gb: e.target.value })} />
          <Input label="同时在线设备" suffix="台" placeholder="留空为不限" inputMode="numeric" value={form.devices} error={errors.max_devices} onChange={(e) => set({ devices: e.target.value })} />
        </div>
      </Section>

      <Section title="权限组" hint="决定用户能用哪些节点">
        <QueryView query={pools} rows={1} isEmpty={(list) => list.length === 0} empty={<p className={css.mutedSmall}>还没有可用的权限组，先到「节点 › 权限组」建一个。</p>}>
          {(list) => (
            <Select
              aria-label="权限组"
              placeholder="请选择"
              options={list.map((p) => ({ value: p.id, label: `${p.name} · ${p.active_nodes} 个节点` }))}
              value={form.poolIds.length === 1 ? form.poolIds[0] : ''}
              error={errors.pool_ids}
              onChange={(e) => set({ poolIds: pickPool(e.target.value) })}
            />
          )}
        </QueryView>
      </Section>

      <TextArea
        label="说明（选填）"
        placeholder={'- 100 GB 流量\n- 最多 3 台设备\n- 解锁流媒体'}
        hint={DESCRIPTION_HINT}
        rows={4}
        value={form.description}
        error={errors.description}
        onChange={(e) => set({ description: e.target.value })}
      />

      <Fold title="更多设置" hint={extrasBrief(form)} open={extras} onToggle={setExtras}>
        <div className={css.grid2}>
          <Input label="同时连接数上限" placeholder="留空为不限" inputMode="numeric" value={form.conns} error={errors.max_conns} onChange={(e) => set({ conns: e.target.value })} />
        </div>
        <ResetFields
          value={{ on: form.resetOn, price: form.resetPrice, limit: form.resetLimit }}
          limitLabel={resetLimitLabel(form.kind, form.trafficReset)}
          errors={errors}
          onChange={(r) => set({ resetOn: r.on, resetPrice: r.price, resetLimit: r.limit })}
        />
      </Fold>

      <div className={css.saveBar}>
        {loose.length > 0 && (
          <p className={css.fieldError} role="alert">
            {loose.map(([, v]) => v).join('；')}
          </p>
        )}
        <div className={css.saveRow}>
          <Checkbox label="创建后立即上架" checked={form.publish} onChange={(e) => set({ publish: e.target.checked })} />
          <Button variant="primary" busy={busy} onClick={() => void submit()}>
            {form.publish ? '创建并上架' : '存为草稿'}
          </Button>
        </div>
      </div>
      </div>
    </DetailPage>
  )
}

/** 422 里不属于任何输入框的错误键（kind、reference 等）集中列在按钮上面 */
const KNOWN_KEYS = new Set(['name', 'description', 'traffic_reset', 'traffic_bytes', 'max_devices', 'max_conns', 'pool_ids', 'reset.price', 'reset.limit', ...TIERS.map((t) => `tier.${t.key}`), 'unit_amount', 'validity_days'])
