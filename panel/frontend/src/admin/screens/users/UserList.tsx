import { useEffect, useMemo, useState } from 'react'
import { isApiError } from '../../../core/api'
import { formatDateTime, formatMoney, relativeTime } from '../../../core/format'
import { navigate } from '../../../core/router'
import { Avatar, BulkAction, BulkBar, PageCount, StatusDot } from '../../kit'
import {
  Button,
  CountBadge,
  Empty,
  Menu,
  offsetAfterLimitChange,
  Pager,
  QueryView,
  SearchField,
  Select,
  Table,
  Tag,
  Toolbar,
  type TableColumn,
} from '../../../ui'
import { useInvalidateUsers, usePlanOptions, useUserGroups, useUsers, type UserRow } from './api'
import type { DetailTab } from './UserDetail'
import { dotTone, listStatusView } from './detail'
import {
  deviceView,
  groupOptionLabel,
  initial,
  isStatusFilter,
  listParams,
  shortId,
  sortFromOption,
  SORT_OPTIONS,
  sortOption,
  STATUS_FILTERS,
  subExpiryView,
  trafficView,
  userLabel,
  USERS_PAGE_SIZES,
  type StatusFilter,
  type UserSort,
} from './model'
import { bulkPlan, isDialogAction, rowActions, type BulkKind, type RowAction } from './rowActions'
import { AdvancedChips, AdvancedFilterPanel } from './AdvancedFilter'
import { BulkDialog, RowActionHost, type RowTarget } from './UserActions'
import { actionEntries } from './UserMore'
import { advChips, patchAdv, type AdvKey, type AdvState } from './userFilter'
import listCss from './List.module.css'

export interface ListState {
  filter: StatusFilter
  group: string
  q: string
  offset: number
  /** 每页条数，取值见 USERS_PAGE_SIZES */
  limit: number
  /** 高级筛选（身份、订阅与余额条件），键见 userFilter.ts */
  adv: AdvState
  sort: UserSort
}

const statusSelectOptions = STATUS_FILTERS.filter(([k]) => k !== 'all').map(([value, label]) => ({ value, label }))

export function UserList({
  state,
  onChange,
  openUser,
  now,
}: {
  state: ListState
  onChange: (next: Partial<ListState>) => void
  openUser: (id: string, tab?: DetailTab) => void
  now: Date
}) {
  const users = useUsers(listParams(state.filter, state.group, state.q, state.adv, state.offset, state.limit, state.sort))
  const invalidate = useInvalidateUsers()
  const plans = usePlanOptions()
  // 排序超出后端能处理的人数（422 fields.sort）：错误信封的总述不说原因，把字段里的话直接写出来
  const refusal = isApiError(users.error) && users.error.status === 422 ? (users.error.fields.sort ?? users.error.fields.filter) : undefined
  const chips = useMemo(
    () => advChips(state.adv, (id) => plans.data?.find((p) => p.id === id)?.name),
    [state.adv, plans.data],
  )
  // 地址上带着高级筛选打开时面板直接展开；之后由用户自己收放
  const [panelOpen, setPanelOpen] = useState(chips.length > 0)
  const [picked, setPicked] = useState<ReadonlySet<string>>(new Set())
  const [rowTarget, setRowTarget] = useState<RowTarget | null>(null)
  const [bulk, setBulk] = useState<BulkKind | null>(null)
  // 换筛选、搜索、翻页就清掉勾选：看不见的人不能被批量操作碰到
  const listKey = `${state.filter}|${state.group}|${state.q}|${JSON.stringify(state.adv)}|${state.offset}|${state.limit}|${sortOption(state.sort)}`
  const [seenKey, setSeenKey] = useState(listKey)
  if (seenKey !== listKey) {
    setSeenKey(listKey)
    setPicked(new Set())
  }
  const pickedRows = useMemo(() => (users.data?.users ?? []).filter((u) => picked.has(u.id)), [users.data, picked])

  const runRowAction = (u: UserRow, a: RowAction) => {
    switch (a.key) {
      case 'detail':
        return openUser(u.id)
      case 'traffic':
        return openUser(u.id, 'sub')
      case 'order':
        return navigate('/billing/orders', { query: { new: u.id } })
      case 'orders':
        return navigate('/billing/orders', { query: { user_id: u.id } })
      default:
        if (isDialogAction(a.key)) setRowTarget({ id: u.id, action: a.key })
    }
  }
  const groups = useUserGroups()
  const total = users.data?.total ?? 0

  const hasFilter = !!state.q || state.filter !== 'all' || !!state.group || chips.length > 0
  const patchAdvanced = (p: Partial<Record<AdvKey, string | undefined>>) => onChange({ adv: patchAdv(state.adv, p), offset: 0 })
  const clearAdvanced = () => onChange({ adv: {}, offset: 0 })

  const groupOptions = [
    { value: 'none', label: '未分组（默认）' },
    ...(groups.data ?? []).map((g) => ({ value: g.id, label: groupOptionLabel(g) })),
  ]

  const tableFooter = (
    <div className={listCss.foot}>
      <span>共 {total.toLocaleString('en-US')} 位</span>
      <Pager
        inline
        jump
        total={total}
        limit={state.limit}
        offset={state.offset}
        onChange={(offset) => onChange({ offset })}
        sizes={USERS_PAGE_SIZES}
        onLimitChange={(limit) => onChange({ limit, offset: offsetAfterLimitChange(state.offset, limit) })}
      />
    </div>
  )

  return (
    <>
      <PageCount value={users.data?.total ?? null} />
      {picked.size > 0 ? (
        <BulkBar count={picked.size} onClear={() => setPicked(new Set())}>
          {(['disable', 'enable', 'group', 'delete'] as const).map((k) => (
            <BulkAction key={k} onClick={() => setBulk(k)} disabled={bulkPlan(pickedRows, k).todo.length === 0}>
              {BULK_BAR_LABEL[k]}
            </BulkAction>
          ))}
        </BulkBar>
      ) : (
      <Toolbar
        end={
          <Select
            size="sm"
            aria-label="排序"
            options={SORT_OPTIONS}
            value={sortOption(state.sort)}
            fieldClassName={listCss.sortSelect}
            onChange={(e) => {
              const next = sortFromOption(e.target.value)
              if (next) onChange({ sort: next, offset: 0 })
            }}
          />
        }
      >
        <div className={listCss.search}>
          <SearchBox value={state.q} onChange={(q) => onChange({ q, offset: 0 })} />
        </div>
        <Select
          size="sm"
          aria-label="账号状态"
          emptyOption="全部状态"
          options={statusSelectOptions}
          value={state.filter === 'all' ? '' : state.filter}
          fieldClassName={listCss.filterSelect}
          onChange={(e) => {
            const v = e.target.value
            onChange({ filter: v === '' || !isStatusFilter(v) ? 'all' : v, offset: 0 })
          }}
        />
        <Select
          size="sm"
          aria-label="用户组"
          emptyOption="全部用户组"
          options={groupOptions}
          value={state.group}
          fieldClassName={listCss.filterSelect}
          onChange={(e) => onChange({ group: e.target.value, offset: 0 })}
        />
        <Button
          variant="outline"
          size="sm"
          aria-expanded={panelOpen}
          aria-controls="users-advanced-filter"
          onClick={() => setPanelOpen((v) => !v)}
        >
          更多筛选
          <CountBadge count={chips.length} aria-label={`已选 ${chips.length} 项`} />
        </Button>
      </Toolbar>
      )}
      {panelOpen && (
        <div id="users-advanced-filter">
          <AdvancedFilterPanel adv={state.adv} onPatch={patchAdvanced} onClear={clearAdvanced} />
        </div>
      )}
      {!panelOpen && (
        <AdvancedChips chips={chips} onRemove={(c) => patchAdvanced(Object.fromEntries(c.keys.map((k) => [k, undefined])))} onClear={clearAdvanced} />
      )}
      {refusal ? (
        <Empty bare title="这样查不了" description={refusal} />
      ) : (
        <QueryView
          query={users}
          rows={8}
          isEmpty={(d) => d.users.length === 0}
          empty={
            <Empty
              bare
              title={hasFilter ? '没有符合条件的用户' : '还没有用户'}
              description={hasFilter ? '换个关键词或筛选条件再看看。' : '用户在用户端注册后会出现在这里。'}
            />
          }
        >
          {(d) => (
            <Table
              boxed
              label="用户列表"
              overflowVisible
              fixedLayout
              selection={{ selected: picked, onChange: (next) => setPicked(next as Set<string>) }}
              columns={columns(now, runRowAction)}
              rows={d.users}
              rowKey={(u) => u.id}
              onRowClick={(u) => openUser(u.id)}
              footer={tableFooter}
            />
          )}
        </QueryView>
      )}
      <RowActionHost target={rowTarget} onClose={() => setRowTarget(null)} />
      <BulkDialog kind={bulk} rows={pickedRows} onClose={() => setBulk(null)} onDone={() => { setPicked(new Set()); void invalidate() }} />
    </>
  )
}

const BULK_BAR_LABEL: Readonly<Record<BulkKind, string>> = { disable: '禁用', enable: '启用', group: '调整用户组', delete: '注销' }

function columns(now: Date, run: (u: UserRow, a: RowAction) => void): TableColumn<UserRow>[] {
  return [
    {
      key: 'user',
      header: '用户',
      render: (u) => (
        <div className={listCss.who}>
          <Avatar text={u.status === 'deleted' ? '#' : initial(u.email, u.display_name)} />
          <div className={listCss.whoText}>
            <span className={listCss.name} title={userLabel(u)}>{userLabel(u)}</span>
            <span className={listCss.id}>{shortId(u.id)}</span>
            {/* 手机上套餐列隐藏，套餐与到期并进这一格（样稿 m-only） */}
            <span className={`${listCss.small} m-only`}>
              {u.current_subscription
                ? `${u.current_subscription.plan_name}${u.current_subscription.is_trial ? '（试用）' : ''} · ${subExpiryView(u.current_subscription.current_period_end, now).text}`
                : '无套餐'}
            </span>
            {/* 后台备注只露一行，全文在悬停提示里 */}
            {u.admin_note && u.admin_note.trim() !== '' && (
              <span className={listCss.note} title={u.admin_note}>
                备注：{u.admin_note}
              </span>
            )}
          </div>
        </div>
      ),
    },
    {
      key: 'status',
      header: '状态',
      width: '80px',
      render: (u) => {
        const v = listStatusView(u)
        return <StatusDot tone={dotTone(v.tone)}>{v.label}</StatusDot>
      },
    },
    {
      key: 'plan',
      hideOnMobile: true,
      header: '套餐',
      width: '130px',
      render: (u) => {
        const s = u.current_subscription
        if (!s) return <span className={listCss.muted}>无套餐</span>
        const exp = subExpiryView(s.current_period_end, now)
        return (
          <div className={listCss.stack}>
            <span>
              {s.plan_name}
              {s.is_trial && (
                <Tag tone="outline" className={listCss.trial}>
                  试用
                </Tag>
              )}
            </span>
            <span className={listCss.small}>{exp.text}</span>
          </div>
        )
      },
    },
    {
      key: 'traffic',
      hideOnMobile: true,
      header: '本期流量',
      width: '140px',
      render: (u) => {
        const s = u.current_subscription
        if (!s) return <span className={listCss.muted}>—</span>
        const t = trafficView(s.traffic.limit, s.traffic.consumed)
        const fillClass =
          t.tone === 'danger' || t.tone === 'warn' ? listCss.fillWarn : listCss.fill
        return (
          <div className={listCss.stack}>
            <span className={listCss.trafficText}>{t.text}</span>
            <span className={listCss.track} aria-hidden="true">
              <span className={fillClass} style={{ width: `${t.percent}%` }} />
            </span>
          </div>
        )
      },
    },
    {
      key: 'balance',
      hideOnMobile: true,
      header: '余额',
      width: '88px',
      align: 'right',
      mono: true,
      render: (u) => formatMoney(u.balance),
    },
    {
      key: 'devices',
      hideOnMobile: true,
      hideBelow: 'tight',
      header: '设备',
      width: '72px',
      align: 'right',
      mono: true,
      render: (u) => {
        const s = u.current_subscription
        if (!s) return <span className={listCss.muted}>—</span>
        const d = deviceView(s.online_devices, s.device_limit)
        const toneClass = d.tone === 'danger' ? listCss.toneDanger : d.tone === 'warn' ? listCss.toneWarn : undefined
        return <span className={toneClass}>{d.text}</span>
      },
    },
    {
      key: 'group',
      hideOnMobile: true,
      header: '用户组',
      width: '84px',
      render: (u) => <span className={listCss.muted}>{u.group_name || '默认'}</span>,
    },
    {
      key: 'invite',
      hideOnMobile: true,
      hideBelow: 'narrow',
      header: '邀请',
      width: '150px',
      render: (u) => (
        <div className={listCss.stack}>
          {u.referrer ? (
            <span className={listCss.ref} title={`邀请人：${u.referrer.email}`}>
              {u.referrer.email}
            </span>
          ) : (
            <span className={listCss.muted}>—</span>
          )}
          {u.invitee_count > 0 && <span className={listCss.small}>邀请了 {u.invitee_count} 人</span>}
        </div>
      ),
    },
    {
      key: 'seen',
      hideOnMobile: true,
      header: '登录 / 注册',
      width: '132px',
      align: 'right',
      // 注册时间并在第二行：两项都是时间，合成一列免得表格在笔记本宽度撑出页宽
      render: (u) => (
        <div className={listCss.stack}>
          <span className={listCss.muted}>{u.last_login_at ? relativeTime(u.last_login_at, now) : '从未登录'}</span>
          <span className={listCss.when} title="注册时间">
            {formatDateTime(u.created_at)}
          </span>
        </div>
      ),
    },
    {
      key: 'actions',
      header: '',
      width: '56px',
      align: 'right',
      render: (u) => <RowMenu user={u} run={run} />,
    },
  ]
}

/** 行末「⋯」：点它不进详情（点击与按键都拦在这一格里） */
function RowMenu({ user, run }: { user: UserRow; run: (u: UserRow, a: RowAction) => void }) {
  const label = userLabel(user)
  return (
    <span onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()}>
      <Menu
        label={`${label}的操作`}
        triggerLabel={`${label}的操作`}
        triggerClassName={listCss.menuTrigger}
        trigger={<span aria-hidden="true">⋯</span>}
        align="end"
        entries={actionEntries(rowActions({ status: user.status, hasSub: user.current_subscription !== null }), (a) => run(user, a))}
      />
    </span>
  )
}

/** 搜索框：输入 300ms 后才回写地址；地址被外部改了（前进后退）跟着地址走 */
function SearchBox({ value, onChange }: { value: string; onChange: (q: string) => void }) {
  const [text, setText] = useState(value)
  const [synced, setSynced] = useState(value)
  if (value !== synced) {
    setSynced(value)
    setText(value)
  }
  useEffect(() => {
    if (text === value) return
    const timer = setTimeout(() => onChange(text), 300)
    return () => clearTimeout(timer)
  }, [text, value, onChange])
  return (
    <SearchField
      aria-label="搜索用户"
      placeholder="邮箱、用户 ID 或订阅令牌"
      width={240}
      value={text}
      onChange={(e) => setText(e.target.value)}
    />
  )
}
