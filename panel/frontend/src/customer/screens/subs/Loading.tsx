import { SkeletonOf } from '@/components/ui/skeleton-of'
import { Btn, Hero, Row } from '../../kit'
import css from './Copy.module.css'
import { Fact, Facts } from './Facts'
import { TrafficMeter } from './Meter'
import { Tiles } from './Tiles'

const GIB = 1024 ** 3
const SAMPLE = { plan_kind: 'subscription', traffic_limit: 200 * GIB, traffic_used: 100 * GIB, bonus_bytes: 0 } as const
/** 两个页签：多份最少两份，手机上也排得下一行 */
const SAMPLE_TABS = ['妈妈的 iPad', '工作电脑'] as const

/** 照 Copies 与 Copy 排版，不提前画出告警底色和进度条填充。 */
export function SubsSkeleton({ multi }: { multi: boolean }) {
  return (
    <SkeletonOf label="套餐加载中" className="[&_i]:invisible">
      {/* 页签与卡片在页面里是 .page 的两个子元素，中间隔 .page 的 gap */}
      <div className="flex flex-col gap-(--space-16)">
        {/* 页签：与 Copies 同样的外边距与内边距；用 div 让名字和剩余各画一条，不画成一整块 */}
        {multi && (
          <div className="-mx-3 -mt-2 mb-1 flex flex-wrap gap-y-1">
            {SAMPLE_TABS.map((name) => (
              <div key={name} className="flex max-w-full flex-none flex-col gap-1 rounded-lg px-3 pt-2 pb-2.5 text-label whitespace-nowrap">
                <b className="font-semibold">{name}</b> <small className="text-label">剩 000G · 00 天</small>
              </div>
            ))}
          </div>
        )}
        <div className={css.copy}>
          <Hero>
            <div data-slot="copy-head" className="flex items-start gap-3">
              <h2 className="min-w-0 flex-1 text-heading font-semibold">套餐名称</h2>
              <span className="text-label">管理</span>
            </div>
            <div data-slot="copy-main" className="mt-6 grid grid-cols-1 gap-y-6">
              <div className="min-w-0 min-[960px]:col-start-1 min-[960px]:row-start-1">
                <TrafficMeter sub={SAMPLE} />
              </div>
              <div className={css.heroActs}>
                <Btn tone="hot" grow>
                  添加到 App
                </Btn>
                <Btn tone="soft">续费 · 到 2026年1月1日</Btn>
              </div>
              <Facts>
                <Fact label="有效期" note="2026年1月1日 00:00 到期">
                  还剩 30 天
                </Fact>
                <Fact label="在线设备">1 / 3 台</Fact>
                <Fact label="链接">····0000 复制链接</Fact>
              </Facts>
            </div>
          </Hero>
          <Tiles>
            <Row icon="chart" title="节点和每天用量" sub="今天 0.0G · 日均 0.0G" />
            <Row icon="swap" title="换个套餐" />
          </Tiles>
        </div>
      </div>
    </SkeletonOf>
  )
}

/** 「流量不够」页的加载占位 */
export function MeterSkeleton() {
  return (
    <SkeletonOf label="流量加载中" className="[&_i]:invisible">
      <Hero>
        <TrafficMeter sub={SAMPLE} />
      </Hero>
    </SkeletonOf>
  )
}
