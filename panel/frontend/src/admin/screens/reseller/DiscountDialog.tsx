import { useMutation } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { z } from 'zod'
import { useApi } from '../../../shell/runtime'
import { Button, Input, Modal, useToast } from '../../../ui'
import { aboveUnified, aboveUnifiedText, bpToPercent, discountText, ownDailyLimitBody, ownDiscountBody, unifiedFromConflict } from './logic'
import { useFailure, useInvalidateReseller, type Reseller, type ResellerSettings } from './queries'
import css from './reseller.module.css'

// 专属折扣与每天上限：留空 = 跟统一值；只影响之后的开通与续费，已卖出的不动。动钱，填完点保存。
// 专属折扣比统一折扣更优惠时要再确认一次（用户 12-01 定）；后端没收到确认回 409，带当时的统一折扣，同样进确认。
export function DiscountDialog({ reseller, unified, onClose }: { reseller: Reseller | null; unified: ResellerSettings | undefined; onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateReseller()
  const [text, setText] = useState(reseller?.discount_bp === null || reseller === null ? '' : bpToPercent(reseller.discount_bp))
  const [limitText, setLimitText] = useState(reseller?.daily_limit == null ? '' : String(reseller.daily_limit))
  const [error, setError] = useState<string | undefined>()
  const [limitError, setLimitError] = useState<string | undefined>()
  // 要确认时是当时的统一折扣（万分比），否则 null
  const [confirming, setConfirming] = useState<number | null>(null)
  const built = ownDiscountBody(text)
  const save = useMutation({
    mutationFn: (body: { discount_bp: number | null; daily_limit: number | null; confirm_above_unified?: true }) =>
      api.request(`v1/resellers/${reseller!.user_id}`, z.undefined(), { method: 'PATCH', body }),
    onSuccess: () => {
      toast('已保存，只影响之后的开通与续费')
      void invalidate()
      onClose()
    },
    onError: (e) => {
      const u = unifiedFromConflict(e)
      if (u !== undefined) return setConfirming(u)
      if (
        !fail(e, (f) => {
          setError(f.discount_bp)
          setLimitError(f.daily_limit)
        })
      )
        onClose()
    },
  })
  const body = () => {
    const limit = ownDailyLimitBody(limitText)
    if ('error' in built) setError(built.error)
    if ('error' in limit) setLimitError(limit.error)
    if ('error' in built || 'error' in limit) return undefined
    return { ...built.body, ...limit.body }
  }
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const b = body()
    if (b === undefined) return
    // 只问改动：原样带回的存量折扣不用确认（同 Go）
    const own = b.discount_bp
    if (own !== null && own !== reseller?.discount_bp && aboveUnified(own, unified?.discount_bp)) return setConfirming(unified!.discount_bp)
    save.mutate(b)
  }
  const confirm = () => {
    const b = body()
    return b === undefined ? undefined : save.mutateAsync({ ...b, confirm_above_unified: true }).then(() => undefined)
  }
  const unifiedText = unified === undefined ? '统一折扣' : `统一折扣（${discountText(unified.discount_bp)}）`
  const unifiedLimit = unified === undefined ? '统一上限' : `统一上限（每天 ${unified.daily_limit} 份）`
  const hint =
    'body' in built
      ? built.body.discount_bp === null
        ? `留空：跟${unifiedText}，后台改统一折扣时跟着变`
        : `优惠 ${bpToPercent(built.body.discount_bp)}%，即零售价${discountText(built.body.discount_bp)}${aboveUnified(built.body.discount_bp, unified?.discount_bp) ? `，比${unifiedText}更优惠` : ''}`
      : '填优惠的百分数，如 30 = 打 7 折；留空跟统一折扣'
  const ownBp = 'body' in built ? built.body.discount_bp : null
  return (
    <Modal
      open={reseller !== null}
      onClose={onClose}
      dismissible={!save.isPending}
      title={confirming !== null ? '比统一折扣更优惠，确认保存？' : '专属折扣与每天上限'}
      subtitle={reseller?.email}
      actions={
        confirming !== null ? (
          <>
            <Button size="dialog" onClick={() => setConfirming(null)} disabled={save.isPending}>
              返回修改
            </Button>
            {/* 和「保存」在同一个位置：双击的第二下不算确认 */}
            {/* 改专属折扣不算高风险（随时改回），普通确认（xiaobai 12-06 定的长按清单） */}
            <Button size="dialog" variant="primary" busy={save.isPending} onClick={(e) => e.detail < 2 && void confirm()}>
              确认保存
            </Button>
          </>
        ) : (
          <>
            {(text.trim() !== '' || limitText.trim() !== '') && (
              <Button
                size="dialog"
                variant="text"
                onClick={() => {
                  setText('')
                  setLimitText('')
                }}
                disabled={save.isPending}
              >
                改回统一
              </Button>
            )}
            <Button size="dialog" onClick={onClose} disabled={save.isPending}>
              取消
            </Button>
            <Button size="dialog" variant="primary" type="submit" form="reseller-discount" busy={save.isPending}>
              保存
            </Button>
          </>
        )
      }
    >
      <form id="reseller-discount" className={css.stack} onSubmit={submit} noValidate>
        <Input
          label="专属折扣"
          suffix="%"
          inputMode="decimal"
          value={text}
          onChange={(e) => {
            setText(e.target.value)
            setError(undefined)
            setConfirming(null)
          }}
          placeholder={`留空跟${unifiedText}`}
          error={error && <span className={css.note2}>{error}</span>}
          data-autofocus=""
          hint={
            confirming !== null && ownBp !== null ? (
              <span className={`${css.note2} ${css.warnText}`} role="alert">
                {aboveUnifiedText(ownBp, confirming)}。开通与续费照专属折扣算。
              </span>
            ) : (
              <span className={css.note2}>{hint}</span>
            )
          }
        />
        <Input
          label="每天最多新开"
          suffix="份"
          inputMode="numeric"
          value={limitText}
          onChange={(e) => {
            setLimitText(e.target.value)
            setLimitError(undefined)
          }}
          placeholder={`留空跟${unifiedLimit}`}
          error={limitError}
        />
      </form>
    </Modal>
  )
}
