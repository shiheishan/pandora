import { SkeletonOf } from '@/components/ui/skeleton-of'
import { Btn, Eyebrow, Hero, Meta, Row, Rows, SectionTitle } from '../../kit'
import css from './Copy.module.css'
import { TrafficMeter } from './Meter'

const GIB = 1024 ** 3
const SAMPLE = { plan_kind: 'subscription', traffic_limit: 200 * GIB, traffic_used: 100 * GIB, bonus_bytes: 0 } as const

/** 我的套餐的加载占位：主卡用样例数据排版，数据回来时位置不变（进度条的深色填充不画） */
export function SubsSkeleton() {
  return (
    <SkeletonOf label="套餐加载中" className="[&_i]:invisible">
      <Hero pill="还剩 30 天">
        <Eyebrow className={css.eyebrow}>站点名 · 按时间</Eyebrow>
        <h2 className={css.title}>套餐名称</h2>
        <TrafficMeter sub={SAMPLE} />
        <Meta size="sm" className={css.metaLine}>
          2026年1月1日 00:00 到期 · 1 / 3 台设备在线
        </Meta>
        <div className={css.heroFoot}>
          <Btn tone="hot" grow>
            添加到 App
          </Btn>
          <Btn tone="soft">续费 · 到 2026年1月1日</Btn>
        </div>
      </Hero>
      <SectionTitle as="h3">这一份</SectionTitle>
      <Rows>
        <Row icon="link" title="链接" sub="····0000 · App 里显示为 套餐名称" />
        <Row icon="chart" title="节点和每天用量" />
        <Row icon="swap" title="换个套餐" />
      </Rows>
    </SkeletonOf>
  )
}

/** 「流量不够」页的加载占位 */
export function MeterSkeleton() {
  return (
    <SkeletonOf label="流量加载中" className="[&_i]:invisible">
      <Hero>
        <div className="-mt-6">
          <TrafficMeter sub={SAMPLE} />
        </div>
      </Hero>
    </SkeletonOf>
  )
}
