import { useState, type ReactNode } from 'react'
import { Input } from '@/components/ui/input'
import { Icon } from '../../kit'
import { gb } from '../common/catalog'
import { grantExpiry, nodePriceTag, nodeShopView, useMyNodeGrants, type MyNodeGrant, type NodeShopItem } from '../common/node-shop'
import { OfferAction, OfferCard, OfferGrid, type OfferFact } from '../common/OfferCard'
import { nodeSections } from './labels'

/** 节点总数到这么多才给搜索框：两三个一眼就看完了 */
const SEARCH_FROM = 6

/**
 * 独立节点页签：与套餐同一种卡。上面「我的节点」（商店里持有的，加后台直接给的），下面其余节点；节点多时顶上给搜索。
 * 流量怎么算只在卡上写两个要点，完整规则在确认页。
 */
export function NodeList({ items, timeZone }: { items: readonly NodeShopItem[]; timeZone?: string }) {
  const grants = useMyNodeGrants()
  const [query, setQuery] = useState('')
  // 后台直接给的不在商店里；读失败当作没有，不挡商店
  const allGifted = (grants.data ?? []).filter((g) => g.source !== 'order' && g.state !== 'ended')
  const { mine, gifted, rest } = nodeSections(items, allGifted, query)
  const mineCount = items.filter((i) => i.held).length + allGifted.length
  const found = mine.length + gifted.length + rest.length

  return (
    <div>
      {items.length + allGifted.length >= SEARCH_FROM && (
        <label data-slot="node-search" className="relative mb-6 block sm:max-w-xs">
          <Icon name="search" size={18} className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-muted-foreground" />
          <Input type="search" aria-label="搜索节点" placeholder="搜索节点" className="h-10 rounded-xl bg-card pl-10 text-base" value={query} onChange={(e) => setQuery(e.target.value)} />
        </label>
      )}
      {found === 0 && <p className="py-10 text-center text-sm text-muted-foreground">没有找到「{query.trim()}」</p>}

      {mine.length + gifted.length > 0 && (
        <Group id="node-mine" title="我的节点" count={mine.length + gifted.length}>
          {mine.map((item) => (
            <ShopCard key={item.id} item={item} timeZone={timeZone} />
          ))}
          {gifted.map((g) => (
            <GiftedCard key={g.id} g={g} timeZone={timeZone} />
          ))}
        </Group>
      )}

      {rest.length > 0 && (
        <Group id="node-rest" title={mineCount > 0 ? '更多节点' : '全部节点'} count={rest.length} bare={mineCount === 0}>
          {rest.map((item) => (
            <ShopCard key={item.id} item={item} />
          ))}
        </Group>
      )}
    </div>
  )
}

/** 一组节点：小标题加卡片网格；只有一组时（bare）标题只给读屏 */
function Group({ id, title, count, bare = false, children }: { id: string; title: string; count: number; bare?: boolean; children: ReactNode }) {
  return (
    <section aria-labelledby={id} className="mb-4">
      <h2 id={id} data-slot="group-title" className={bare ? 'sr-only' : 'mb-3 text-sm font-medium text-muted-foreground'}>
        {title} <span className="num">{count}</span>
      </h2>
      <OfferGrid>{children}</OfferGrid>
    </section>
  )
}

/** 流量的两个要点：带每月流量的单独算，不限额的记在订阅上 */
const trafficFacts = (bytes: number | null): OfferFact[] =>
  bytes === null
    ? [{ key: 'traffic', content: <span>用订阅的流量</span> }]
    : [
        {
          key: 'traffic',
          content: (
            <span>
              每月 <b>{gb(bytes)}</b> 流量
            </span>
          ),
        },
        { key: 'separate', content: <span>不占订阅的流量</span> },
      ]

/** 商店里的节点：没持有的写价签与「购买」；持有的标「你在用」、写用到哪天，能续的给「续费」 */
function ShopCard({ item, timeZone }: { item: NodeShopItem; timeZone?: string }) {
  const v = nodeShopView(item, timeZone)
  const tag = nodePriceTag(item)
  return (
    <OfferCard
      id={`node-${item.id}`}
      title={item.name}
      badge={item.held ? { text: '你在用', tone: 'soft' } : null}
      description={item.description || null}
      // 持有但续不了的不写价（没得买）；其余都写，暂停销售的也写（看得到原来多少钱）
      price={tag && (v.action || !item.held) ? { amount: tag.amount.replace(/^¥/, ''), unit: tag.per } : null}
      alt={v.status}
      facts={trafficFacts(item.traffic_bytes)}
      action={
        v.action && (
          <OfferAction href={v.action.href} primary={item.held} aria-label={`${v.action.label}${item.name}`}>
            {v.action.label}
          </OfferAction>
        )
      }
      // 长期有效的不再写「不用再买」：没有按钮、价格下已写长期有效
      note={v.status === '长期有效' ? null : v.note}
      current={item.held}
    />
  )
}

/** 后台直接给的节点：只读，写到期与流量；暂停的标出来 */
function GiftedCard({ g, timeZone }: { g: MyNodeGrant; timeZone?: string }) {
  return (
    <OfferCard
      id={`grant-${g.id}`}
      title={g.node_name}
      badge={g.state === 'paused' ? { text: '已暂停', tone: 'warn' } : { text: '你在用', tone: 'soft' }}
      price={null}
      alt={grantExpiry(g, timeZone)}
      facts={trafficFacts(g.traffic?.limit_bytes ?? null)}
      current
    />
  )
}
