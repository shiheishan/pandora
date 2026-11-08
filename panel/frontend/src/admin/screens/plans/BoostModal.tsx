import { useState } from 'react'
import { Button, Input, Modal, useToast } from '../../../ui'
import type { PlanDetail } from './api'
import css from './Detail.module.css'
import { usePlanWrite } from './EditModals'
import { boostBody, boostForm, boostProblems, MAX_BOOST_TIERS, type BoostForm } from './model'

export function BoostModal(props: { plan: PlanDetail; open: boolean; onClose: () => void }) {
  return <BoostModalBody key={props.open ? `open:${props.plan.row_version}` : 'closed'} {...props} />
}

function BoostModalBody({ plan, open, onClose }: { plan: PlanDetail; open: boolean; onClose: () => void }) {
  const toast = useToast()
  const { busy, run } = usePlanWrite()
  const [form, setForm] = useState<BoostForm>(() => boostForm(plan))
  const [errors, setErrors] = useState<Record<string, string>>({})

  const setRow = (i: number, patch: Partial<BoostForm['rows'][number]>) => {
    setForm((f) => ({ rows: f.rows.map((r, j) => (j === i ? { ...r, ...patch } : r)) }))
    setErrors({})
  }

  const save = async () => {
    const problems = boostProblems(form)
    if (Object.keys(problems).length > 0) {
      setErrors(problems)
      return
    }
    const res = await run('put', `v1/plans/${encodeURIComponent(plan.id)}/boosts`, boostBody(form, plan.row_version), { onFields: setErrors })
    if (res) {
      toast('已保存')
      onClose()
    }
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      size={520}
      title="编辑流量加油包"
      subtitle="流量不够时用户可以按档位付费加流量，加的流量只在本期有效"
      dismissible={!busy}
      actions={
        <>
          <Button size="dialog" onClick={onClose} disabled={busy}>
            取消
          </Button>
          <Button size="dialog" variant="primary" busy={busy} onClick={() => void save()}>
            保存
          </Button>
        </>
      }
    >
      <div className={css.stack}>
        {form.rows.length === 0 && <p>还没有档位，用户看不到加油包。</p>}
        {form.rows.map((r, i) => (
          <div key={i} className={css.grid2}>
            <Input
              mono
              inputMode="numeric"
              label={`第 ${i + 1} 档流量（GB）`}
              value={r.gb}
              onChange={(e) => setRow(i, { gb: e.target.value })}
              error={errors[`boosts.${i}.traffic_bytes`]}
            />
            <Input
              mono
              inputMode="decimal"
              label="价格（元）"
              value={r.price}
              onChange={(e) => setRow(i, { price: e.target.value })}
              error={errors[`boosts.${i}.price`]}
            />
            <Button
              size="sm"
              onClick={() => {
                setForm((f) => ({ rows: f.rows.filter((_, j) => j !== i) }))
                setErrors({})
              }}
            >
              删除这一档
            </Button>
          </div>
        ))}
        {errors.boosts && <p role="alert">{errors.boosts}</p>}
        <Button
          size="sm"
          disabled={form.rows.length >= MAX_BOOST_TIERS}
          onClick={() => setForm((f) => ({ rows: [...f.rows, { gb: '', price: '' }] }))}
        >
          添加一档
        </Button>
      </div>
    </Modal>
  )
}
