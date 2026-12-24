// 分销兑换码的弹层：生成、取卡密、作废。

import { useState } from 'react'
import { copyText } from '../../../core/clipboard'
import { saveFile } from '../../../core/download'
import { formatMoney } from '../../../core/format'
import { HoldButton, Input, Select, Skeleton, useToast } from '../../../ui'
import { Btn, Num, Sheet } from '../../kit'
import type { ResellerMe } from '../../queries'
import { usePlans } from '../common/catalog'
import { endsIntent, useIntentKey } from '../common/intent'
import { periodLabel } from '../common/purchase'
import { Fold } from './Fold'
import { GIFT_BATCH_MAX, giftCodesText, giftFileName, giftPickSummary, parseGiftCount } from './gift-logic'
import { resellerUnitPrice } from './logic'
import { useGiftOpen, useGiftReveal, useGiftVoid } from './queries'
import type { GiftCard } from './schemas'
import css from './Reseller.module.css'
import g from './Gift.module.css'
import pick from './OpenSheets.module.css'

/** 交给取卡密弹层的卡：列表里的，或刚生成的一批 */
export type RevealCard = Pick<GiftCard, 'id' | 'plan_name' | 'status'>

export function GiftOpenSheet({ open, onClose, me, onOpened }: { open: boolean; onClose: () => void; me: ResellerMe; onOpened: (cards: RevealCard[]) => void }) {
  const toast = useToast()
  const plans = usePlans()
  const mutation = useGiftOpen()
  const key = useIntentKey()
  const [planId, setPlanId] = useState('')
  const [priceId, setPriceId] = useState('')
  const [count, setCount] = useState('10')
  const [errors, setErrors] = useState<{ plan?: string; price?: string; count?: string; form?: string }>({})
  const openable = (plans.data ?? []).filter((p) => p.allow_new_purchase && p.prices.length > 0)
  const plan = openable.find((p) => p.id === planId)
  const price = plan?.prices.find((pr) => pr.id === priceId)
  const parsed = parseGiftCount(count)

  function close() {
    setErrors({})
    onClose()
  }

  function submit() {
    if (!plan) return setErrors({ plan: '先选套餐' })
    if (!price) return setErrors({ price: '再选买多久' })
    if ('error' in parsed) return setErrors({ count: parsed.error })
    setErrors({})
    const body = { plan_id: plan.id, price_id: price.id, count: parsed.count, pay_on_redeem: true } as const
    mutation.mutate(
      { body, key: key.keyFor(body) },
      {
        onSuccess: (r) => {
          key.reset()
          close()
          toast(`已开 ${r.count} 张${plan.name}，未扣款。当前参考价 ${formatMoney(r.unit_price)}/张`)
          // 生成完直接取出这一批，省得回列表一张张勾
          if (r.card_ids.length > 0) onOpened(r.card_ids.map((id) => ({ id, plan_name: plan.name, status: 'stock' as const })))
        },
        onError: (e) => {
          if (endsIntent(e)) key.reset()
          const f = (e as { fields?: Record<string, string> }).fields
          setErrors({ count: f?.count, plan: f?.plan_id, price: f?.price_id, form: f?.count || f?.plan_id || f?.price_id ? undefined : f?.pay_on_redeem || e.message || '没开成，请稍后再试' })
        },
      },
    )
  }

  return (
    <Sheet
      open={open}
      onClose={close}
      title="生成兑换码"
      size={480}
      dismissible={!mutation.isPending}
      actions={
        <>
          <Btn tone="soft" onClick={close}>
            再想想
          </Btn>
          <Btn tone="hot" busy={mutation.isPending} onClick={submit}>
            确认生成，不扣款
          </Btn>
        </>
      }
    >
      <div className={css.form}>
        {plans.isPending ? (
          <Skeleton height={50} />
        ) : (
          <Select
            label="套餐"
            placeholder="选一个套餐"
            options={openable.map((p) => ({ value: p.id, label: p.name }))}
            value={planId}
            onChange={(e) => {
              const next = openable.find((p) => p.id === e.target.value)
              setPlanId(e.target.value)
              setPriceId(next?.prices.length === 1 ? next.prices[0]!.id : '')
            }}
            error={errors.plan}
          />
        )}
        {plan && (
          <fieldset className={pick.period}>
            <legend>买多久 · 每张当前参考价</legend>
            <div className={pick.tiers}>
              {plan.prices.map((pr) => (
                <label key={pr.id} className={pick.tier}>
                  <input type="radio" name="gift-price" checked={priceId === pr.id} onChange={() => setPriceId(pr.id)} />
                  <b>{periodLabel(pr.billing_interval, pr.interval_count)}</b>
                  <Num>{formatMoney(resellerUnitPrice(pr.unit_amount, me.discount_bp))}</Num>
                </label>
              ))}
            </div>
            {errors.price && (
              <p className={css.error} role="alert">
                {errors.price}
              </p>
            )}
          </fieldset>
        )}
        <Input
          label="生成几张"
          inputMode="numeric"
          hint={`一次 1–${GIFT_BATCH_MAX} 张`}
          value={count}
          onChange={(e) => setCount(e.target.value)}
          error={errors.count}
        />
        <Fold title="客户兑换时才扣款">
          <p>按兑换那天的套餐价格和你的折扣从余额扣，占用当天的开通额度。</p>
          <p>余额或额度不够、套餐停售时，暂时兑换不了。</p>
          <p>兑换码永不过期，App 第一次连上才开始计时。</p>
        </Fold>
        {errors.form && (
          <p className={css.error} role="alert">
            {errors.form}
          </p>
        )}
      </div>
    </Sheet>
  )
}

/** 取出卡密；刚生成的（fresh）与都取出过的打开就取。 */
export function GiftRevealSheet({ cards, fresh = false, redeemUrl, onClose }: { cards: readonly RevealCard[] | null; fresh?: boolean; redeemUrl: string; onClose: () => void }) {
  const toast = useToast()
  const reveal = useGiftReveal()
  const [codes, setCodes] = useState<string[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const list = cards ?? []
  // 刚生成的和都取出过的不用再提示：打开就取
  const [auto, setAuto] = useState<readonly RevealCard[] | null>(null)
  if (cards !== auto) {
    setAuto(cards)
    setCodes(null)
    setError(null)
    if (cards && cards.length > 0 && (fresh || cards.every((c) => c.status === 'revealed'))) go(cards)
  }

  function go(target: readonly RevealCard[] = list) {
    reveal.mutate(
      target.map((c) => c.id),
      {
        onSuccess: (r) => {
          const by = new Map(r.cards.map((c) => [c.id, c.code]))
          setCodes(target.map((c) => by.get(c.id) ?? '').filter(Boolean))
        },
        onError: (e) => setError(e.message || '没取成，请稍后再试'),
      },
    )
  }

  async function copy() {
    if (codes && (await copyText(giftCodesText(codes, redeemUrl)))) toast(`已复制 ${codes.length} 个兑换码${redeemUrl ? '，开头带兑换页地址' : ''}`)
    else toast('复制失败，请手动选中复制', 'danger')
  }

  function download() {
    if (!codes) return
    saveFile(new Blob([giftCodesText(codes, '')], { type: 'text/plain;charset=utf-8' }), giftFileName(list[0]?.plan_name ?? '', codes.length))
  }

  return (
    <Sheet
      open={cards !== null}
      onClose={onClose}
      title={codes ? `${fresh ? '生成好了：' : ''}${codes.length} 个兑换码` : fresh ? `正在取出 ${list.length} 个兑换码` : `取出 ${list.length} 个兑换码`}
      size={520}
      dismissible={!reveal.isPending}
      actions={
        codes ? (
          <>
            <Btn tone="soft" onClick={onClose}>
              好了
            </Btn>
            <Btn tone="soft" onClick={download}>
              存成 txt
            </Btn>
            <Btn tone="hot" onClick={() => void copy()}>
              复制全部
            </Btn>
          </>
        ) : (
          <>
            <Btn tone="soft" onClick={onClose} disabled={reveal.isPending}>
              取消
            </Btn>
            <Btn tone="hot" busy={reveal.isPending} onClick={() => go()}>
              取出兑换码
            </Btn>
          </>
        )
      }
    >
      {codes ? (
        <>
          <p className={css.p}>{redeemUrl ? <>兑换页：<span className={g.mono}>{redeemUrl}</span></> : '暂时没有可用的兑换地址。'}</p>
          <pre className={g.codes}>{codes.join('\n')}</pre>
          <Fold title="怎么发给买家">
            <p>直接发：点「复制全部」，开头带着兑换页地址。</p>
            <p>放到发卡网：点「存成 txt」，一行一个，可以批量添加；兑换页地址写进商品说明。</p>
          </Fold>
        </>
      ) : fresh && !error ? (
        <Skeleton height={120} />
      ) : (
        <p className={css.p}>取出不扣款，买家兑换时才从你的余额扣。请只发给买家。</p>
      )}
      {error && (
        <p className={css.error} role="alert">
          {error}
        </p>
      )}
    </Sheet>
  )
}

/** 作废没兑换的兑换码，确认前列出全部尾号。 */
export function GiftVoidSheet({ cards, onClose }: { cards: GiftCard[] | null; onClose: () => void }) {
  const toast = useToast()
  const voiding = useGiftVoid()
  const key = useIntentKey()
  const [error, setError] = useState<string | null>(null)
  const list = cards ?? []

  function close() {
    setError(null)
    onClose()
  }

  async function go() {
    setError(null)
    const ids = list.map((c) => c.id)
    try {
      const r = await voiding.mutateAsync({ ids, key: key.keyFor(ids) })
      key.reset()
      toast(`已作废 ${r.count} 张，未扣款`)
      close()
    } catch (e) {
      if (endsIntent(e)) key.reset()
      setError((e instanceof Error && e.message) || '作废失败，请稍后再试')
      throw e
    }
  }

  return (
    <Sheet
      open={cards !== null}
      onClose={close}
      title={`作废 ${list.length} 张`}
      dismissible={!voiding.isPending}
      actions={
        <>
          <Btn tone="soft" onClick={close} disabled={voiding.isPending}>
            取消
          </Btn>
          <HoldButton variant="danger" onConfirm={go} confirmAgainLabel="再点一次确认作废" doneLabel="已作废">
            按住作废
          </HoldButton>
        </>
      }
    >
      <p className={css.p}>{giftPickSummary(list)}</p>
      <p className={css.warn}>立即失效且不能恢复，已收到的买家也不能再兑换。还没扣过款，所以没有退款。</p>
      {error && (
        <p className={css.error} role="alert">
          {error}
        </p>
      )}
    </Sheet>
  )
}
