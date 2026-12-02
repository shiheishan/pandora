import { href } from '../../../core/router'
import { Btn, Chip } from '../../kit'
import { nodeShopView, type NodeShopItem } from '../common/nodeShop'
import { moneyShort, periodLabel } from '../common/purchase'
import { isLive } from '../common/subscriptions'
import type { Holdings } from '../common/holdings'
import css from './Plans.module.css'

/** 价格档按时长排：月、季、半年、年 */
const months = (p: NodeShopItem['prices'][number]) => (p.interval === 'year' ? 12 : 1) * p.interval_count

/** 持有的节点放在哪一份（续费沿用这一份）；还没放进任何一份时写出来，去我的套餐换一份放 */
function placedIn(item: NodeShopItem, h: Holdings): string {
  const s = item.bound_subscription_id ? h.subs.data?.find((x) => x.id === item.bound_subscription_id) : undefined
  if (s) return `放在「${h.naming.sn(s)}」，续费后还在这一份`
  return item.bound_subscription_id === null ? '还没放进任何一份套餐，到我的套餐里选一份放' : '放在一份已经停用的套餐里，到我的套餐里换一份放'
}

/**
 * 独立节点：单独买一个节点，放进自己的一份套餐（线路与流量都跟那一份走），到期自动消失。需要同时有生效的按时间套餐；不能赠送。
 */
export function NodeList({ items, h }: { items: readonly NodeShopItem[]; h: Holdings }) {
  const hasLiveSub = h.held.some(isLive)
  return (
    <div className={css.nodes}>
      {items.map((item) => {
        const v = nodeShopView(item, hasLiveSub)
        const prices = [...item.prices].sort((a, b) => months(a) - months(b))
        return (
          <section key={item.id} id={`node-${item.id}`} className={css.nodeRow} data-current={item.held ? 'true' : undefined}>
            <div className={css.nodeT}>
              <div className={css.nodeHead}>
                <h3 className={css.onName}>{item.name}</h3>
                <Chip tone={item.held ? 'solid' : 'soft'} className={css.nodeChip}>
                  {v.status}
                </Chip>
              </div>
              {/* 一行写完：说明 · 各档价格；持有时另起一行写放在哪一份 */}
              <small className={css.nodeSub}>{[item.description, prices.map((p) => `${periodLabel(p.interval, p.interval_count)} ${moneyShort(p.amount)}`).join(' · ')].filter(Boolean).join(' · ')}</small>
              {(item.held || v.note) && <small className={css.nodeNote}>{[item.held ? placedIn(item, h) : '', v.note ?? ''].filter(Boolean).join('；')}</small>}
            </div>
            {v.action && hasLiveSub && (
              <Btn size="sm" href={href('/checkout', { node: item.id })} tone={item.held ? 'soft' : 'primary'} id={`btn-node-${item.id}`} className={css.nodeBtn}>
                {v.action.label}
              </Btn>
            )}
          </section>
        )
      })}
    </div>
  )
}
