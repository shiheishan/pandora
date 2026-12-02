import { href } from '../../../core/router'
import { Btn, Chip, Num } from '../../kit'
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
 * 版式与一次性套餐的行列表同一张表（.once / .onRow）：名字与说明 | 最短一档的价格 | 按钮，列对齐（用户 12-02「做成和普通套餐一样的表格」）。
 */
export function NodeList({ items, h }: { items: readonly NodeShopItem[]; h: Holdings }) {
  const hasLiveSub = h.held.some(isLive)
  return (
    <div className={css.once}>
      {items.map((item) => {
        const v = nodeShopView(item, hasLiveSub)
        const prices = [...item.prices].sort((a, b) => months(a) - months(b))
        const [first, ...rest] = prices
        // 说明后面接其余各档价格；最短一档在价格列
        const sub = [item.description, ...rest.map((p) => `${periodLabel(p.interval, p.interval_count)} ${moneyShort(p.amount)}`)].filter(Boolean).join(' · ')
        const note = [item.held ? placedIn(item, h) : '', v.note ?? ''].filter(Boolean).join('；')
        return (
          <section key={item.id} id={`node-${item.id}`} className={`${css.onRow} ${css.nodeRow}`} data-current={item.held ? 'true' : undefined}>
            <div className={css.onT}>
              <h3 className={css.onName}>{item.name}</h3>
              <Chip tone={item.held ? 'solid' : 'soft'} className={css.chip}>
                {v.status}
              </Chip>
              {sub && <small className={css.onSub}>{sub}</small>}
              {note && <small className={css.nodeNote}>{note}</small>}
            </div>
            <div className={css.onP}>
              <Num className={css.pNum}>{first ? moneyShort(first.amount) : '—'}</Num>
              {first && <small className={css.pUnit}>/ {periodLabel(first.interval, first.interval_count)}</small>}
            </div>
            <div className={css.onA}>
              {v.action && hasLiveSub && (
                <Btn size="sm" full href={href('/checkout', { node: item.id })} tone={item.held ? 'soft' : 'primary'} id={`btn-node-${item.id}`}>
                  {v.action.label}
                </Btn>
              )}
            </div>
          </section>
        )
      })}
    </div>
  )
}
