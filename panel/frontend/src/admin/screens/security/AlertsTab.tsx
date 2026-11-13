import { formatCount, formatDateTime } from '../../../core/format'
import { href, navigate, useHashLocation } from '../../../core/router'
import { Button, Empty, FilterTabs, Pager, QueryView, Tag, useToast } from '../../../ui'
import { EmptyArt, PageActions } from '../../kit'
import { ALERT_SEVERITY_LABEL, ALERT_SEVERITY_TONE, alertMeta, alertStateFromQuery, alertTraceQuery, type AdminAlert, type AlertState } from './alerts'
import { useAckAlert, useAckAllAlerts, useAlerts } from './alertsQueries'
import { useFailure } from './queries'
import css from './security.module.css'

const PAGE = 20

/** 告警中心：节点防御、订阅防御、访问记录、数据巡检四类告警，没配 Telegram 群组也记在这里；确认后不再算待处理 */
export function AlertsTab() {
  const location = useHashLocation()
  const state = alertStateFromQuery(location.query)
  const offset = Math.max(0, Number(location.query.get('o')) || 0)
  const alerts = useAlerts(state, PAGE, offset)
  const ackAll = useAckAllAlerts()
  const toast = useToast()
  const fail = useFailure()
  const go = (s: AlertState, o: number) => navigate('/security/logs/alerts', { replace: true, query: { state: s === 'all' ? 'all' : null, o: o || null } })
  const open = alerts.data?.open ?? 0

  return (
    <div className={css.stack}>
      <PageActions>
        <Button
          disabled={open === 0}
          busy={ackAll.isPending}
          onClick={() =>
            ackAll.mutate(undefined, {
              onSuccess: (r) => toast(r.acked > 0 ? `已确认 ${r.acked} 条告警` : '没有待确认的告警'),
              onError: (e) => fail(e),
            })
          }
        >
          全部确认
        </Button>
      </PageActions>

      <FilterTabs
        label="告警范围"
        value={state}
        onChange={(v) => go(v, 0)}
        items={[{ value: 'open', label: '待确认', ...(alerts.data ? { count: open } : {}) }, { value: 'all', label: '全部' }] satisfies { value: AlertState; label: string; count?: number }[]}
      />

      <QueryView
        query={alerts}
        rows={5}
        isEmpty={(p) => p.alerts.length === 0}
        empty={
          state === 'open' ? (
            <Empty bare icon={<EmptyArt module="security" />} title="没有待确认的告警" description="节点防御、订阅防御、访问记录和数据巡检出了状况会记在这里，没配 Telegram 管理员群组也一样。" />
          ) : (
            <Empty bare icon={<EmptyArt module="security" />} title="还没有告警" description="告警保留 180 天。" />
          )
        }
      >
        {(page) => (
          <div className={css.alertList}>
            {page.alerts.map((a) => (
              <AlertCard key={a.id} a={a} />
            ))}
            <div className={css.alertFoot}>
              {page.total > PAGE ? <Pager inline total={page.total} limit={PAGE} offset={offset} onChange={(o) => go(state, o)} /> : <span>共 {formatCount(page.total)} 条</span>}
            </div>
          </div>
        )}
      </QueryView>
    </div>
  )
}

function AlertCard({ a }: { a: AdminAlert }) {
  const ack = useAckAlert()
  const fail = useFailure()
  const acked = a.acked_at != null
  const trace = alertTraceQuery(a.trace)
  return (
    <article className={acked ? `${css.alert} ${css.alertAcked}` : css.alert} aria-label={a.title}>
      <div className={css.alertHead}>
        <Tag tone={ALERT_SEVERITY_TONE[a.severity]}>{ALERT_SEVERITY_LABEL[a.severity]}</Tag>
        <strong className={css.alertTitle}>{a.title}</strong>
        <span className={css.alertTime} title={`第一次 ${formatDateTime(a.first_at)}`}>
          {formatDateTime(a.last_at)}
        </span>
        {acked ? (
          <span className={css.alertDone}>已确认 {formatDateTime(a.acked_at!)}</span>
        ) : (
          <Button size="sm" busy={ack.isPending} onClick={() => ack.mutate(a.id, { onError: (e) => fail(e) })}>
            确认
          </Button>
        )}
      </div>
      <div className={css.alertMeta}>{alertMeta(a)}</div>
      {a.detail && <p className={css.alertBody}>{a.detail}</p>}
      {a.advice && <p className={css.alertAdvice}>建议：{a.advice}</p>}
      {trace && (
        <p className={css.alertAdvice}>
          <a href={href('/security/todo/trace', trace)}>{'account' in trace ? '溯源这个账号 →' : '溯源这个 IP →'}</a>
        </p>
      )}
    </article>
  )
}
