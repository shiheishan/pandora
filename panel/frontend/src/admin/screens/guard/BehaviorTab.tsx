import { useState } from 'react'
import { formatDateTime } from '../../../core/format'
import { Card, FilterTabs, Pager, QueryView, Table, Tag, type TableColumn } from '../../../ui'
import { Callout } from '../../kit'
import { useBehaviorRules, useVerdicts } from './behaviorQueries'
import { VERDICT_NAME } from './behaviorLogic'
import type { RuleDef, Verdict } from './behaviorSchemas'
import { ProfileDrawer, type ProfileTarget } from './ProfileDrawer'
import css from './guard.module.css'

const PAGE = 30
type Filter = 'pending' | 'would_ban' | 'watch' | 'all'

/** 行为判定：每个账号的订阅使用方式过一遍规则，分够了就标「关注」或「建议封禁」；这里只标记，处置在案件里做 */
export function BehaviorTab() {
  const [filter, setFilter] = useState<Filter>('pending')
  const [offset, setOffset] = useState(0)
  const [target, setTarget] = useState<ProfileTarget | null>(null)
  const list = useVerdicts({
    ...(filter === 'would_ban' || filter === 'watch' ? { verdict: filter } : {}),
    ...(filter === 'pending' ? { pending: true } : {}),
    limit: PAGE,
    offset,
  })
  const rules = useBehaviorRules()

  const columns: TableColumn<Verdict>[] = [
    {
      key: 'email',
      header: '账号',
      render: (v) => (
        <button type="button" className={css.link} onClick={() => setTarget({ kind: 'account', key: v.user_id })}>
          {v.email || v.user_id.slice(0, 8)}
        </button>
      ),
    },
    { key: 'verdict', header: '判定', width: '100px', render: (v) => <Tag tone={v.verdict === 'would_ban' ? 'danger' : 'warn'}>{VERDICT_NAME[v.verdict] ?? v.verdict}</Tag> },
    { key: 'score', header: '风险分', width: '80px', render: (v) => v.score },
    { key: 'hits', header: '命中的规则', hideOnMobile: true, render: (v) => <span className={`${css.ellipsis} ${css.muted}`}>{v.hits.map((h) => h.name).join('、')}</span> },
    {
      key: 'review',
      header: '复核',
      width: '110px',
      hideOnMobile: true,
      render: (v) => (v.review ? <Tag tone={v.review === 'confirmed' ? 'danger' : 'ok'}>{v.review === 'confirmed' ? '已确认' : '误报'}</Tag> : <span className={css.muted}>待处理</span>),
    },
    { key: 'at', header: '更新', width: '168px', hideOnMobile: true, render: (v) => <span className={css.time}>{formatDateTime(v.updated_at)}</span> },
  ]

  return (
    <div className={css.stack}>
      <Callout>行为判定只标记、不自动封号：点账号看证据，确认违规或标为误报，需要进一步处理就立案。标为误报的账号 30 天内不再出现在「待处理」里。</Callout>
      <FilterTabs<Filter>
        label="按状态筛选"
        value={filter}
        onChange={(f) => {
          setFilter(f)
          setOffset(0)
        }}
        items={[
          { value: 'pending', label: '待处理' },
          { value: 'would_ban', label: '建议封禁' },
          { value: 'watch', label: '关注' },
          { value: 'all', label: '全部' },
        ]}
      />
      <Card flush>
        <QueryView query={list} rows={6} isEmpty={(d) => d.verdicts.length === 0} empty={<p className={css.reasonRow}><span className={css.muted}>没有符合条件的账号。</span></p>}>
          {(d) => (
            <Table<Verdict>
              label="行为判定"
              columns={columns}
              rows={d.verdicts}
              rowKey={(v) => v.user_id}
              footer={d.total > PAGE ? <Pager inline total={d.total} limit={PAGE} offset={offset} onChange={setOffset} /> : <span className={css.footText}>共 {d.total} 个</span>}
            />
          )}
        </QueryView>
      </Card>
      <Card title="规则一览" subtitle="按家族分组；强信号单独就能让账号进入关注" flush>
        <QueryView query={rules} rows={4} isEmpty={(d) => d.rules.length === 0} empty={null}>
          {(d) => <RuleTable rows={d.rules} />}
        </QueryView>
      </Card>
      <ProfileDrawer start={target} onClose={() => setTarget(null)} />
    </div>
  )
}

function RuleTable({ rows }: { rows: readonly RuleDef[] }) {
  const sorted = [...rows].sort((a, b) => a.family.localeCompare(b.family, 'zh-CN'))
  return (
    <Table<RuleDef>
      label="行为规则"
      rows={sorted}
      rowKey={(r) => r.code}
      columns={[
        { key: 'family', header: '家族', width: '80px', render: (r) => <Tag tone="outline">{r.family}</Tag> },
        { key: 'name', header: '规则', render: (r) => <><strong>{r.name}</strong>{r.strong && <> <Tag tone="danger">强信号</Tag></>}<div className={css.faint}>{r.desc}</div></> },
        { key: 'threshold', header: '触发条件', hideOnMobile: true, render: (r) => <span className={css.muted}>{r.threshold}</span> },
        { key: 'weight', header: '分值', width: '60px', render: (r) => r.weight },
        { key: 'accounts', header: '当前命中', width: '90px', render: (r) => `${r.accounts} 个` },
      ]}
    />
  )
}
