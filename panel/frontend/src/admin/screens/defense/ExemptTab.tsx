import { useState, type FormEvent } from 'react'
import { useApi } from '../../../shell/runtime'
import { formatCount, formatDateTime, relativeTime } from '../../../core/format'
import { Button, Card, Input, Modal, QueryView, Select, StatStrip, Table, Tag, useToast, type TableColumn } from '../../../ui'
import { Callout } from '../../kit'
import {
  EXPIRY_OPTIONS,
  EXEMPT_LABEL,
  NOTE_MAX,
  buildExemptionBody,
  buildWriteReason,
  emptyExemptionForm,
  exemptTitle,
  exemptTone,
  expiryText,
  gateSummary,
  observedText,
  prefixOfSource,
  type ExemptionForm,
} from './exempt'
import { asnLine, classTitle, confidenceText } from './logic'
import { useExemptions, useFailure, useIntentKey, useInvalidateDefense, useReplay } from './queries'
import { exemptionSchema, type Exemption, type ExemptionList, type ReplayReport, type ReplaySource } from './schemas'
import { noContent } from '../../../core/api'
import css from './defense.module.css'

export function ExemptTab() {
  const replay = useReplay()
  const list = useExemptions()
  /** null = 弹窗关闭；字符串 = 弹窗打开并预填的网段（空串 = 手填） */
  const [adding, setAdding] = useState<string | null>(null)
  const [removing, setRemoving] = useState<Exemption | null>(null)
  return (
    <div className={css.stack}>
      <Callout>
        “封国内机房”启用前，先看这里：已通过认证的真用户如果来自机房网段（公司出口、云桌面、自家中转、合作机房），封这个网段就会误伤他们。观察满 30 天、且这些来源都登记了豁免，才允许启用。豁免永远优先于自动生成的封禁规则。
      </Callout>
      <QueryView query={replay} rows={5} isEmpty={() => false} empty={null}>
        {(r) => <ReplayCard r={r} onExempt={(source) => setAdding(prefixOfSource(source))} />}
      </QueryView>
      <QueryView query={list} rows={4} isEmpty={() => false} empty={null}>
        {(l) => <ExemptionCard l={l} onAdd={() => setAdding('')} onRemove={setRemoving} />}
      </QueryView>
      {adding !== null && <AddModal key={adding} initialPrefix={adding} onClose={() => setAdding(null)} />}
      <RemoveModal target={removing} onClose={() => setRemoving(null)} />
    </div>
  )
}

function ReplayCard({ r, onExempt }: { r: ReplayReport; onExempt: (source: string) => void }) {
  const gate = gateSummary(r)
  return (
    <>
      <StatStrip
        label="误判回放"
        count={4}
        items={[
          { label: '观察进度', value: observedText(r) },
          { label: '认证成功的国内机房来源', value: formatCount(r.domestic_total) },
          { label: r.high_uncovered > 0 ? `还没登记豁免（${r.high_uncovered} 个把握高）` : '还没登记豁免', value: formatCount(r.uncovered) },
          { label: '境外机房来源（参考）', value: formatCount(r.overseas_datacenter) },
        ]}
      />
      <Card
        flush
        title="封国内机房的启用门禁"
        subtitle="最近 30 天认证成功过、却落在国内机房网段里的来源"
        extra={<Tag tone={gate.tone}>{gate.label}</Tag>}
        footer={
          r.gate_reasons.length > 0 ? (
            <ul className={css.reasons}>
              {r.gate_reasons.map((t) => (
                <li key={t}>{t}</li>
              ))}
            </ul>
          ) : (
            <span className={css.noteQuiet}>观察期已满，所有认证成功过的国内机房来源都已登记豁免。</span>
          )
        }
      >
        <ReplayTable rows={r.sources} onExempt={onExempt} />
      </Card>
    </>
  )
}

function ReplayTable({ rows, onExempt }: { rows: ReplaySource[]; onExempt: (source: string) => void }) {
  const columns: TableColumn<ReplaySource>[] = [
    {
      key: 'source',
      header: '来源',
      mono: true,
      render: (s) => (
        <>
          {s.source}
          <span className={css.mobileKind}>
            <Tag tone={exemptTone(s.exemption)}>{EXEMPT_LABEL[s.exemption]}</Tag>
          </span>
        </>
      ),
    },
    {
      key: 'net',
      header: '网络',
      hideOnMobile: true,
      render: (s) => (
        <span className={css.net} title={classTitle(s.class)}>
          <span>{asnLine(s.class)}</span>
          <span className={css.netAsn}>{confidenceText(s.class)}</span>
        </span>
      ),
    },
    { key: 'hits', header: '认证次数', align: 'right', mono: true, hideOnMobile: true, render: (s) => formatCount(s.hits) },
    { key: 'last', header: '最近', render: (s) => relativeTime(s.last_seen) },
    {
      key: 'state',
      header: '状态',
      hideOnMobile: true,
      render: (s) => (
        <Tag tone={exemptTone(s.exemption)} title={exemptTitle(s)}>
          {EXEMPT_LABEL[s.exemption]}
        </Tag>
      ),
    },
    {
      key: 'act',
      header: '',
      align: 'right',
      render: (s) =>
        s.exemption === 'manual' || s.exemption === 'infra' ? null : (
          <Button size="sm" variant="outline" onClick={() => onExempt(s.source)}>
            豁免
          </Button>
        ),
    },
  ]
  return <Table columns={columns} rows={rows} rowKey={(s) => s.source} label="认证成功的国内机房来源" empty="最近 30 天没有认证成功的用户来自国内机房网段" />
}

function ExemptionCard({ l, onAdd, onRemove }: { l: ExemptionList; onAdd: () => void; onRemove: (e: Exemption) => void }) {
  const columns: TableColumn<Exemption>[] = [
    {
      key: 'prefix',
      header: '网段',
      mono: true,
      render: (e) => (
        <>
          <span className={css.nowrap}>{e.prefix}</span>
          {e.note && <span className={css.mobileKind}>{e.note}</span>}
        </>
      ),
    },
    { key: 'note', header: '备注', hideOnMobile: true, render: (e) => e.note || '—' },
    { key: 'exp', header: '有效期', render: (e) => <span className={e.active ? undefined : css.faint}>{expiryText(e, formatDateTime)}</span> },
    {
      key: 'act',
      header: '',
      align: 'right',
      render: (e) => (
        <Button size="sm" variant="outline" onClick={() => onRemove(e)}>
          删除
        </Button>
      ),
    },
  ]
  return (
    <>
      <Card
        flush
        title="人工豁免"
        subtitle="自家中转、探针、合作机房的出口；可设到期时间"
        extra={
          <Button size="sm" variant="primary" onClick={onAdd}>
            新增豁免
          </Button>
        }
      >
        <Table columns={columns} rows={l.manual} rowKey={(e) => e.id} label="人工豁免" empty="还没有人工豁免" />
      </Card>
      <Card title="自家服务器" subtitle="从服务器表自动推出，不需要登记；永远不会被封">
        {l.infra.length === 0 ? (
          <p className={css.empty}>服务器表里还没有公网地址。</p>
        ) : (
          <div className={css.chips}>
            {l.infra.map((a) => (
              <Tag key={a} tone="outline">
                {a}
              </Tag>
            ))}
          </div>
        )}
      </Card>
    </>
  )
}

function AddModal({ initialPrefix, onClose }: { initialPrefix: string; onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateDefense()
  const [form, setForm] = useState<ExemptionForm>({ ...emptyExemptionForm, prefix: initialPrefix })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const set = <K extends keyof ExemptionForm>(key: K, value: ExemptionForm[K]) => {
    setForm((f) => ({ ...f, [key]: value }))
    setErrors((e) => ({ ...e, [key]: '' }))
  }

  const submit = async (event?: FormEvent) => {
    event?.preventDefault()
    const built = buildExemptionBody(form, new Date())
    if (!built.ok) return setErrors(built.errors)
    setBusy(true)
    try {
      await api.post('v1/node-defense/exemptions', exemptionSchema, { body: built.body, idempotencyKey: intent.keyFor(built.body) })
      intent.reset()
      toast('已登记豁免')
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
      title="新增豁免"
      subtitle="命中的来源永远不会被自动封禁或处置"
      size={480}
      dismissible={!busy}
      actions={
        <>
          <Button size="dialog" onClick={onClose} disabled={busy}>
            取消
          </Button>
          <Button size="dialog" variant="primary" busy={busy} onClick={() => void submit()}>
            登记
          </Button>
        </>
      }
    >
      <form onSubmit={(e) => void submit(e)} noValidate className={css.form}>
        <Input
          label="网段或地址"
          placeholder="203.0.113.0/24"
          mono
          value={form.prefix}
          error={errors.prefix}
          hint="IPv4 最宽 /16，IPv6 最宽 /48；单个地址可直接写"
          onChange={(e) => set('prefix', e.target.value)}
        />
        <Input label="备注" placeholder="谁的出口、为什么豁免" value={form.note} error={errors.note} hint={`最多 ${NOTE_MAX} 字`} onChange={(e) => set('note', e.target.value)} />
        <Select label="有效期" options={EXPIRY_OPTIONS} value={form.days} onChange={(e) => set('days', e.target.value)} />
        <button type="submit" hidden />
      </form>
    </Modal>
  )
}

function RemoveModal({ target, onClose }: { target: Exemption | null; onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateDefense()
  const [note, setNote] = useState('')
  const [error, setError] = useState('')
  const remove = async () => {
    if (!target) return
    const built = buildWriteReason(note)
    if (!built.ok) return setError(built.error)
    const body = { note: built.note }
    try {
      await api.delete(`v1/node-defense/exemptions/${target.id}`, noContent, { body, idempotencyKey: intent.keyFor({ id: target.id, ...body }) })
      intent.reset()
      toast('已删除豁免')
      onClose()
    } catch (e) {
      fail(e, { intent })
    } finally {
      void invalidate()
    }
  }
  return (
    <Modal
      open={target !== null}
      onClose={onClose}
      eyebrow="敏感操作 · 需要重新认证"
      title="删除这条豁免？"
      subtitle={target ? target.prefix : undefined}
      size={480}
      actions={
        <>
          <Button size="dialog" onClick={onClose}>
            取消
          </Button>
          <Button size="dialog" variant="danger" onClick={() => void remove()}>
            删除
          </Button>
        </>
      }
    >
      <div className={css.form}>
        <div className={css.rowDesc}>
          删除后，这个网段重新受自动规则管辖；如果里面有真用户，启用“封国内机房”的门禁会重新变成未通过。
        </div>
        <Input
          label="原因"
          placeholder="为什么删除"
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
