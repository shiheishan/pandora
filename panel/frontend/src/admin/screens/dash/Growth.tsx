import { useMemo, useState } from 'react'
import { Card, Segmented, Table, Tag, type TableColumn } from '../../../ui'
import { renewalsView, sourcesView, type RenewalRowView, type SourceRowView } from './growth-model'
import { CardEmpty, CardError, PanelSkeleton, Section } from './parts'
import { useRenewals, useSources, type RevenueDays, type SourceBy } from './queries'
import css from './Growth.module.css'

const DAY_OPTIONS = [
  { value: '7', label: '7 天' },
  { value: '30', label: '30 天' },
  { value: '90', label: '90 天' },
] as const

const BY_OPTIONS = [
  { value: 'channel', label: '渠道标记' },
  { value: 'referrer', label: '来路网站' },
  { value: 'invite', label: '邀请码' },
] as const

const name = (r: SourceRowView) => <span className={r.muted ? css.muted : r.mono ? css.mono : undefined}>{r.label}</span>

const SOURCE_COLUMNS: TableColumn<SourceRowView>[] = [
  { key: 'label', header: '来源', render: name, fill: true },
  { key: 'signups', header: '注册', render: (r) => r.signups, align: 'right' },
  { key: 'paid', header: '付过钱', render: (r) => r.paid, align: 'right', hideOnMobile: true },
  { key: 'revenue', header: '30 天内付款', render: (r) => r.revenue, align: 'right' },
]
const VISITS_COLUMN: TableColumn<SourceRowView> = { key: 'visits', header: '链接打开', render: (r) => r.visits, align: 'right', hideOnMobile: true }

const RENEWAL_COLUMNS: TableColumn<RenewalRowView>[] = [
  {
    key: 'label',
    header: '到期周',
    render: (r) => (
      <span className="tag-end">
        <span>{r.label}</span>
        {r.observing && <Tag>观察中</Tag>}
      </span>
    ),
    fill: true,
  },
  { key: 'periods', header: '期数', render: (r) => r.periods, align: 'right' },
  { key: 'renewed', header: '已续', render: (r) => r.renewed, align: 'right', hideOnMobile: true },
  { key: 'rate', header: '续费率', render: (r) => r.rate, align: 'right' },
]

/** 「来源与续费」：按来源看注册与付费、按到期批次看续费率；两张卡各自请求 */
export function Growth() {
  return (
    <Section id="dash-growth" title="来源与续费" sub="注册从哪来、到期的续了多少">
      <div className={css.stack}>
        <SourcesCard />
        <RenewalsCard />
      </div>
    </Section>
  )
}

function SourcesCard() {
  const [days, setDays] = useState<RevenueDays>(30)
  const [by, setBy] = useState<SourceBy>('channel')
  const q = useSources(days, by)
  const view = useMemo(() => (q.data ? sourcesView(q.data) : null), [q.data])
  const columns = view?.showVisits ? [...SOURCE_COLUMNS, VISITS_COLUMN] : SOURCE_COLUMNS

  return (
    <Card
      flush
      title="按来源"
      subtitle={`近 ${days} 天注册`}
      extra={
        <span className={css.controls}>
          <Segmented size="sm" label="按什么分" options={BY_OPTIONS} value={by} onChange={(v) => setBy(v as SourceBy)} />
          <Segmented
            size="sm"
            label="区间"
            options={DAY_OPTIONS}
            value={String(days) as '7' | '30' | '90'}
            onChange={(v) => setDays(Number(v) as RevenueDays)}
          />
        </span>
      }
    >
      {q.isError && !q.data ? (
        <CardError what="来源" error={q.error} onRetry={() => void q.refetch()} />
      ) : !view ? (
        <div className={css.pad}>
          <PanelSkeleton rows={5} height={22} />
        </div>
      ) : view.empty ? (
        <CardEmpty title="这段时间没有记下来源的注册" text="链接后面加 ?from=渠道名（如 ?from=tg），从这条链接来的人注册后按渠道算在这里" />
      ) : (
        <>
          <Table label="按来源的注册与付费" columns={columns} rows={[...view.rows, view.total]} rowKey={(r) => r.key} />
          <p className={css.hint}>
            渠道标记取链接上的 ?from=，来路网站只记域名；都按访客第一次落地时算，30 天内有效。
            {view.note !== '' && <>{view.note}。</>}
          </p>
        </>
      )}
    </Card>
  )
}

function RenewalsCard() {
  const q = useRenewals()
  const view = useMemo(() => (q.data ? renewalsView(q.data) : null), [q.data])

  return (
    <Card flush title="按到期批次" subtitle="最近 12 周，按到期日所在的周分批">
      {q.isError && !q.data ? (
        <CardError what="续费批次" error={q.error} onRetry={() => void q.refetch()} />
      ) : !view ? (
        <div className={css.pad}>
          <PanelSkeleton rows={6} height={22} />
        </div>
      ) : view.empty ? (
        <CardEmpty title="最近 12 周没有到期的订阅" text="有订阅到期后，这里按周算续了多少" />
      ) : (
        <>
          <Table label="按到期周的续费率" columns={RENEWAL_COLUMNS} rows={view.rows} rowKey={(r) => r.key} />
          <p className={css.hint}>
            只算零售、有到期日的订阅，不含后台终止的，只算主人到过本面板的。到期后 14 天内续上，或到期前 7 天到后 14 天内新买一份，都算续了；观察中的那周还不满 14 天，数还会涨。
          </p>
        </>
      )}
    </Card>
  )
}
