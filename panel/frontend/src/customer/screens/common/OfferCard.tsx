import * as m from 'motion/react-m'
import type { ReactNode } from 'react'
import { buttonVariants } from '@/components/ui/button'
import { DUR, EASE, SHIFT, STAGGER } from '@/lib/motion'
import { cn } from '@/lib/utils'
import { Icon } from '../../kit'

// ---------------------------------------------------------------------------
// 选购卡：按时间、一次性、独立节点三个页签，和「再买一份」页，卖的东西都用这一种卡（design-spec 第 5 节）。
// 桌面并排成网格，各卡的名称、价格、按钮、要点四行对齐（子网格）；手机一列，价格提到名字右边、要点折成一行，省高度。
// ---------------------------------------------------------------------------

export interface OfferBadge {
  text: string
  /** soft = 你在用（主题色浅底）、solid = 推荐（主题色实底）、warn = 要注意（已暂停） */
  tone: 'soft' | 'solid' | 'warn'
}

export interface OfferFact {
  key: string
  content: ReactNode
}

export interface OfferCardProps {
  /** section 的 id（页面内锚点） */
  id: string
  title: string
  badge?: OfferBadge | null
  description?: ReactNode
  /** 大价格：amount 不带 ¥，没有价为 null（画「—」）；整项为 null 时这一格只写 alt（后台直接给的节点没有价） */
  price: { amount: string | null; unit: string } | null
  /** 价格下的一行小字：折合每月、有效期、用到哪天 */
  alt?: ReactNode
  /** 按钮（OfferAction）；不能买也不能续的不给 */
  action?: ReactNode
  /** 按钮下的小字 */
  note?: ReactNode
  facts: readonly OfferFact[]
  /** 要点下的一行小字，如「下期起每期 200G」 */
  factsNote?: ReactNode
  /** 正在用的这一款：主题色描边 */
  current?: boolean
}

const BADGE_TONE: Readonly<Record<OfferBadge['tone'], string>> = {
  soft: 'bg-brand/10 text-brand',
  solid: 'bg-primary text-primary-foreground',
  warn: 'bg-warn/10 text-warn',
}

const cardMotion = {
  hidden: { opacity: 0, y: SHIFT },
  show: { opacity: 1, y: 0, transition: { duration: DUR.base, ease: EASE.out } },
}

/**
 * 一组选购卡的网格。换页签时整组重挂（调用方给 key），卡片依次进场；进场期间照样能点。
 * still：不做进场（骨架里用：量位置时卡片得已经在原位）
 */
export function OfferGrid({ children, className, still = false }: { children: ReactNode; className?: string; still?: boolean }) {
  return (
    <m.div
      data-slot="offers"
      className={cn('grid grid-cols-1 gap-x-4 sm:grid-cols-2 lg:grid-cols-3', className)}
      initial={still ? false : 'hidden'}
      animate="show"
      variants={{ show: { transition: { staggerChildren: STAGGER } } }}
    >
      {children}
    </m.div>
  )
}

export function OfferCard({ id, title, badge, description, price, alt, action, note, facts, factsNote, current = false }: OfferCardProps) {
  const hasAction = Boolean(action) || Boolean(note)
  return (
    <m.section
      id={id}
      variants={cardMotion}
      className={cn(
        'mb-3 grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-4 rounded-2xl border bg-card p-5 transition-[translate,box-shadow] duration-200',
        'sm:row-span-4 sm:mb-4 sm:grid-cols-1 sm:gap-y-5 sm:p-6 sm:hover:-translate-y-0.5 sm:hover:shadow-[var(--shadow)] sm:supports-[grid-template-rows:subgrid]:grid-rows-subgrid',
        current ? 'border-primary ring-1 ring-primary' : 'border-border',
      )}
    >
      {/* 手机上这一层不成盒（contents）：名字与价格同一行，描述另起一行占满宽度，不被价格挤成窄列 */}
      <div className="contents sm:block sm:min-w-0">
        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 self-center sm:self-auto">
          <h3 className="text-lg font-semibold">{title}</h3>
          {badge && <span className={cn('rounded-full px-2 py-0.5 text-xs font-medium', BADGE_TONE[badge.tone])}>{badge.text}</span>}
        </div>
        {description && <div className="col-span-full -mt-2 text-sm text-muted-foreground sm:mt-1">{description}</div>}
      </div>

      <div className="col-start-2 row-start-1 self-center text-right sm:col-start-auto sm:row-start-auto sm:self-auto sm:text-left">
        {price ? (
          <>
            <Price amount={price.amount} unit={price.unit} />
            {alt && <div className="mt-0.5 text-sm text-muted-foreground sm:mt-1">{alt}</div>}
          </>
        ) : (
          // 没有价（后台直接给的、长期有效的）：状态顶在价格的位置上，字号小一档
          alt && <div className="text-base font-semibold sm:text-2xl sm:leading-10">{alt}</div>
        )}
      </div>

      {/* 手机上按钮排到要点后面（先看清再点），桌面在价格下面 */}
      {hasAction && (
        <div className="order-last col-span-full sm:order-none sm:col-span-1">
          {action}
          {note && <p className={cn('text-xs text-muted-foreground', action ? 'mt-2 text-center' : 'sm:pt-1')}>{note}</p>}
        </div>
      )}

      {/* 没有按钮的卡：要点顶上来占掉按钮那一行，空白留在卡片底部 */}
      <div className={cn('col-span-full border-t border-border pt-4 sm:col-span-1 sm:pt-5', !hasAction && 'sm:row-span-2')}>
        <ul className="flex flex-wrap gap-x-4 gap-y-1.5 text-sm sm:flex-col sm:gap-y-2.5">
          {facts.map((f) => (
            <li key={f.key} className="flex items-start gap-1.5 sm:gap-2 [&_b]:font-semibold">
              <Icon name="check" size={16} className="mt-0.5 text-brand" />
              {f.content}
            </li>
          ))}
        </ul>
        {factsNote && <p className="mt-2 text-xs text-muted-foreground sm:mt-3">{factsNote}</p>}
      </div>
    </m.section>
  )
}

/**
 * 大价格「¥59 / 月」。数字变了（切付款时长）时新数字自下淡入，单位跟着滑到新位置。
 * 用重挂（key）触发进场，不用 AnimatePresence 的 popLayout：它要往页面注入 <style>，入口 CSP 不许。
 */
function Price({ amount, unit }: { amount: string | null; unit: string }) {
  return (
    <div className="flex items-baseline justify-end gap-1 sm:justify-start">
      <span className="text-base font-semibold sm:text-xl">¥</span>
      <m.span
        key={amount ?? '—'}
        className="num text-2xl font-semibold tracking-tight sm:text-4xl"
        initial={{ opacity: 0, y: SHIFT }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: DUR.base, ease: EASE.out }}
      >
        {amount ?? '—'}
      </m.span>
      <m.span layout="position" className="text-sm whitespace-nowrap text-muted-foreground" transition={{ duration: DUR.base, ease: EASE.out }}>
        {unit}
      </m.span>
    </div>
  )
}

export interface OfferActionProps {
  href: string
  /** 主按钮（推荐的、在用的那款）；其余是描边按钮 */
  primary?: boolean
  id?: string
  'aria-label'?: string
  children: ReactNode
}

/** 卡上的按钮：去确认页的链接，画成按钮的样子 */
export function OfferAction({ href, primary = false, children, ...rest }: OfferActionProps) {
  return (
    <a href={href} data-slot="button" className={cn(buttonVariants({ variant: primary ? 'default' : 'outline' }), 'h-11 w-full rounded-xl text-[15px]', !primary && 'bg-card')} {...rest}>
      {children}
    </a>
  )
}

// 骨架用的样例：字数与常见套餐相当，只用来占位置，不会被看到
const SAMPLE_FACTS: readonly OfferFact[] = [
  { key: 'traffic', content: <span>每期 500G 流量</span> },
  { key: 'devices', content: <span>5 台设备同时用</span> },
  { key: 'speed', content: <span>不限速</span> },
]

/** 三张样例选购卡，放进 SkeletonOf 当加载骨架：不做进场，量位置时卡片已经在原位 */
export function SampleOffers() {
  return (
    <OfferGrid still>
      {['a', 'b', 'c'].map((k) => (
        <OfferCard
          key={k}
          id={`offer-sample-${k}`}
          title="套餐名称"
          description="一句话说明这个套餐适合谁"
          price={{ amount: '00', unit: '/ 月' }}
          facts={SAMPLE_FACTS}
          action={<OfferAction href="#">购买</OfferAction>}
        />
      ))}
    </OfferGrid>
  )
}
