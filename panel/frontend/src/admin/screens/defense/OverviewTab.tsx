import { useState } from 'react'
import { formatCount, formatDateTime, relativeTime } from '../../../core/format'
import { Card, QueryView, Segmented, StatStrip, Table, Tag, type TableColumn } from '../../../ui'
import { useNow } from '../../kit'
import {
  asnLine,
  classTitle,
  hourBars,
  intelNote,
  kindText,
  kindTone,
  LEVELS,
  levelLabel,
  levelTone,
  MODE_LABEL,
  nodeModeLabel,
  parseEffective,
  scenarioLabel,
  serverSync,
  WINDOWS,
} from './logic'
import { useDefenseSettings, useOverview } from './queries'
import type { DefenseOverview, DefenseScenario, DefenseServer, DefenseSettings, DefenseSource } from './schemas'
import css from './defense.module.css'

const WINDOW_OPTIONS = WINDOWS.map(([hours, label]) => ({ value: String(hours), label }))

export function OverviewTab() {
  const [hours, setHours] = useState(24)
  const overview = useOverview(hours)
  const settings = useDefenseSettings()
  return (
    <div className={css.stack}>
      <div className={css.toolbar}>
        <Segmented label="统计窗口" options={WINDOW_OPTIONS} value={String(hours)} onChange={(v) => setHours(Number(v))} />
        <span className={css.spacer} />
        {overview.data && <span className={css.faint}>更新于 {formatDateTime(overview.data.generated_at)}</span>}
      </div>
      <QueryView query={overview} rows={6} isEmpty={() => false} empty={null}>
        {(o) => <OverviewBody o={o} settings={settings.data} />}
      </QueryView>
    </div>
  )
}

function OverviewBody({ o, settings }: { o: DefenseOverview; settings: DefenseSettings | undefined }) {
  const t = o.totals
  const quiet = t.events === 0
  return (
    <>
      <StatStrip
        label="防御统计"
        count={5}
        items={[
          { label: '探测事件', value: formatCount(t.events) },
          { label: '可疑来源', value: formatCount(t.sources) },
          { label: '被降级 / 拖延的来源', value: `${formatCount(t.level2_sources)} / ${formatCount(t.level3_sources)}` },
          { label: '仅观察（未处置）事件', value: formatCount(t.observe_only_events) },
          { label: '已认证来源（不处置）', value: formatCount(t.authenticated_sources) },
        ]}
      />
      <div className={css.pair}>
        <Card title="每小时事件" subtitle={`最近 ${o.window_hours} 小时`}>
          {quiet ? <p className={css.empty}>这个窗口里节点没有报告探测事件。</p> : <Trend o={o} />}
        </Card>
        <Card title="场景分布" flush>
          <ScenarioTable rows={o.scenarios} />
        </Card>
      </div>
      <SourceCard o={o} />
      <Card title="节点状态" subtitle={settings ? `面板开关第 ${settings.revision} 版` : undefined} flush>
        <ServerTable rows={o.servers} settings={settings} />
      </Card>
    </>
  )
}

function SourceCard({ o }: { o: DefenseOverview }) {
  const now = useNow()
  const note = intelNote(o.ip_intel, now)
  return (
    <Card
      title="来源排行"
      subtitle="按事件数；窗口内认证成功过的来源（多半是真用户）不在此列"
      flush
      footer={note && <span className={note.tone === 'warn' ? css.noteWarn : css.noteQuiet}>{note.text}</span>}
    >
      <SourceTable rows={o.top_sources} />
    </Card>
  )
}

function Trend({ o }: { o: DefenseOverview }) {
  const bars = hourBars(o.hours, o.window_hours, o.generated_at)
  const peak = Math.max(...bars.map((b) => b.events))
  return (
    <>
      <div className={css.bars} role="img" aria-label={`最近 ${o.window_hours} 小时事件数，每根柱 ${bars[0]!.span} 小时，最高 ${peak}`}>
        {bars.map((b) => (
          <span key={b.start} className={css.barCell} title={`${formatDateTime(b.start)} 起 ${b.span} 小时 · ${b.events} 次`}>
            <span className={css.bar} style={{ height: `${b.pct}%` }} />
          </span>
        ))}
      </div>
      <div className={css.axis} aria-hidden="true">
        <span>{formatDateTime(bars[0]!.start)}</span>
        <span>现在</span>
      </div>
    </>
  )
}

const scenarioColumns: TableColumn<DefenseScenario>[] = [
  { key: 'name', header: '场景', render: (r) => scenarioLabel(r.name) },
  { key: 'events', header: '事件', align: 'right', mono: true, render: (r) => formatCount(r.events) },
  { key: 'sources', header: '来源', align: 'right', hideOnMobile: true, mono: true, render: (r) => formatCount(r.sources) },
]

function ScenarioTable({ rows }: { rows: DefenseScenario[] }) {
  return <Table columns={scenarioColumns} rows={rows} rowKey={(r) => r.code} label="场景分布" empty="没有场景数据" />
}

const sourceColumns: TableColumn<DefenseSource>[] = [
  {
    key: 'source',
    header: '来源',
    mono: true,
    render: (r) => (
      <>
        {r.source}
        <span className={css.mobileKind}>
          <Tag tone={kindTone(r.class.kind)}>{kindText(r.class)}</Tag>
        </span>
      </>
    ),
  },
  {
    key: 'class',
    header: '网络',
    hideOnMobile: true,
    render: (r) => (
      <span className={css.net} title={classTitle(r.class)}>
        <Tag tone={kindTone(r.class.kind)}>{kindText(r.class)}</Tag>
        <span className={css.netAsn}>{asnLine(r.class)}</span>
      </span>
    ),
  },
  { key: 'level', header: '最高级别', render: (r) => <Tag tone={levelTone(r.max_level)}>{levelLabel(r.max_level)}</Tag> },
  { key: 'events', header: '事件', align: 'right', mono: true, render: (r) => formatCount(r.events) },
  {
    key: 'scenarios',
    header: '场景',
    hideOnMobile: true,
    render: (r) => (r.scenarios.length ? r.scenarios.map(scenarioLabel).join('、') : '—'),
  },
  { key: 'servers', header: '节点数', align: 'right', hideOnMobile: true, mono: true, render: (r) => r.servers },
  { key: 'last', header: '最近', render: (r) => relativeTime(r.last_seen) },
  { key: 'mode', header: '性质', hideOnMobile: true, render: (r) => (r.observe_only ? <Tag tone="neutral">仅观察</Tag> : <Tag tone="outline">已处置</Tag>) },
]

function SourceTable({ rows }: { rows: DefenseSource[] }) {
  return <Table columns={sourceColumns} rows={rows} rowKey={(r) => r.source} label="来源排行" empty="窗口内没有可疑来源" />
}

function ServerTable({ rows, settings }: { rows: DefenseServer[]; settings: DefenseSettings | undefined }) {
  const now = useNow()
  const columns: TableColumn<DefenseServer>[] = [
    { key: 'name', header: '服务器', render: (r) => r.name },
    {
      key: 'sync',
      header: '开关同步',
      render: (r) => {
        if (!settings) return '—'
        const v = serverSync(r, settings, now)
        return (
          <Tag tone={v.tone} title={v.detail}>
            {v.label}
          </Tag>
        )
      },
    },
    { key: 'mode', header: '总开关', render: (r) => (r.tripped ? <Tag tone="danger">已熔断</Tag> : nodeModeLabel(r.mode)) },
    { key: 'levels', header: '各级实际', hideOnMobile: true, render: (r) => effectiveText(r.effective_levels) },
    { key: 'tracked', header: '跟踪来源', align: 'right', hideOnMobile: true, mono: true, render: (r) => formatCount(r.tracked_sources) },
    { key: 'act', header: '已处置', align: 'right', hideOnMobile: true, mono: true, render: (r) => formatCount(r.throttled_handshakes + r.refused_fallbacks + r.tarpitted) },
    { key: 'would', header: '若强制将处置', align: 'right', hideOnMobile: true, mono: true, render: (r) => formatCount(r.would_degrade + r.would_tarpit) },
    { key: 'seen', header: '上报', render: (r) => relativeTime(r.reported_at) },
  ]
  return <Table columns={columns} rows={rows} rowKey={(r) => r.server_id} label="节点状态" empty="还没有节点上报防御数据" />
}

function effectiveText(raw: string): string {
  const eff = parseEffective(raw)
  const parts = LEVELS.filter((l) => eff[l.code] !== undefined).map((l) => `${l.code} ${MODE_LABEL[eff[l.code]!]}`)
  return parts.length ? parts.join(' · ') : '—'
}
