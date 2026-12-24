import { useState, type DragEvent } from 'react'
import { HugeiconsIcon } from '@hugeicons/react'
import { DragDropVerticalIcon, PlusSignIcon } from '@hugeicons-pro/core-stroke-rounded'
import { useApi } from '../../../shell/runtime'
import { Button, ConfirmModal, Empty, FilterTabs, Menu, QueryView, SearchField, Select, Switch, Table, Tag, Toolbar, useToast, type TableColumn } from '../../../ui'
import { EmptyArt, PageActions } from '../../kit'
import { useIntentKey } from '../../actions'
import { planDeletedSchema, planOrderSchema, planResponseSchema, useInvalidatePlans, usePlans, type PlanRow } from './queries'
import { usePlanWrite } from './write'
import { useCatalogFailure } from './failure'
import { canMove, droppedOrder, flippedSalesBody, movedOrder, orderPlans, primaryFlag, priceSummary, rowFlags, rowMenu, switchView, type RowMenuKey, type SwitchKey } from './list-actions'
import {
  filterPlans,
  hiddenRetiredCount,
  sortPlans,
  kindCounts,
  planListView,
  STATUS_FILTER_OPTIONS,
  isKindFilter,
  isStatusFilter,
  type KindFilter,
  type StatusFilter,
} from './list-actions'
import { filterProducts, useProducts } from '../nodes/products'
import { ProductsTab } from '../nodes/ProductsTab'
import css from './Plans.module.css'

/** 类型筛选之外多一项「独立节点」：列出全部独立节点商品（不挂套餐的只在这里管），地址 /plans?kind=nodes */
export type ListKind = KindFilter | 'nodes'

export const isListKind = (v: string | null): v is ListKind => v === 'nodes' || isKindFilter(v)

export interface ListState {
  kind: ListKind
  status: StatusFilter
  q: string
}

/** 「独立节点」页签的状态下拉：商品只有在售与已下架，「在用」= 没下架的（与套餐同一个查询串 status） */
const PRODUCT_STATUS_OPTIONS = [
  { value: 'inuse', label: '在用' },
  { value: 'all', label: '全部' },
] as const

const KIND_TABS: ReadonlyArray<readonly [Exclude<KindFilter, 'all'>, string]> = [
  ['subscription', '订阅'],
  ['one_time', '一次性'],
]

export function PlanList(props: {
  state: ListState
  onChange: (next: Partial<ListState>) => void
  onOpen: (id: string) => void
  /** 去新建页；给 copy 就用那个套餐的内容预填 */
  onCreate: (copy?: string) => void
}) {
  const { state, onChange, onOpen, onCreate } = props
  const api = useApi()
  const toast = useToast()
  const fail = useCatalogFailure()
  const { run } = usePlanWrite()
  const intent = useIntentKey()
  const invalidate = useInvalidatePlans()
  const plans = usePlans()
  // 「独立节点」页签的计数在任何页签都显示，与 ProductsTab 共用同一份缓存
  const products = useProducts()
  // 正在写的行（开关）：同一行同时只做一件事
  const [busyId, setBusyId] = useState<string | null>(null)
  // 排序正在保存：先按新顺序画，刷新回来或失败再清掉
  const [pendingOrder, setPendingOrder] = useState<string[] | null>(null)
  // 待确认删除的套餐；没用过的物理删除、用过的转为已删除，由后端判
  const [deleting, setDeleting] = useState<PlanRow | null>(null)
  const nodes = state.kind === 'nodes'
  const counts = plans.data ? kindCounts(plans.data, state.status) : null
  const nodeCount = products.data ? filterProducts(products.data.products, { q: '', status: state.status }).length : undefined
  // 表里看到的顺序与「上移 / 下移」找邻居用同一份，别各算各的
  const planKind: KindFilter = state.kind === 'nodes' ? 'all' : state.kind
  const shown = (rows: readonly PlanRow[]) => sortPlans(filterPlans(orderPlans(rows, pendingOrder), { ...state, kind: planKind }))

  // 筛选条在所有页签都是同一条，且总在第一个位置（12-06，用户：切到「独立节点」搜索框没了，页面跳）：
  // 搜索、类型页签、状态下拉位置不变，计数没回来时页签照样先画出来，只换下面的表
  const toolbar = (
    <Toolbar
      end={
        <Select
          aria-label="按状态筛选"
          options={nodes ? PRODUCT_STATUS_OPTIONS : STATUS_FILTER_OPTIONS}
          value={nodes && state.status !== 'all' ? 'inuse' : state.status}
          onChange={(e) => onChange({ status: isStatusFilter(e.target.value) ? e.target.value : 'inuse' })}
        />
      }
    >
      <SearchField aria-label={nodes ? '搜索节点商品' : '搜索套餐'} placeholder={nodes ? '名称或节点' : '名称或代码'} value={state.q} onChange={(q) => onChange({ q })} />
      <FilterTabs<ListKind>
        label="按类型筛选"
        value={state.kind}
        onChange={(kind) => onChange({ kind })}
        items={[
          { value: 'all', label: '全部', count: counts?.all },
          ...KIND_TABS.map(([value, label]) => ({ value, label, count: counts?.[value] })),
          { value: 'nodes', label: '独立节点', count: nodeCount },
        ]}
      />
    </Toolbar>
  )

  if (nodes) {
    return (
      <div className={css.page}>
        {toolbar}
        <div key="nodes" className={css.swap}>
          <ProductsTab filter={{ q: state.q, status: state.status }} onShowAll={() => onChange({ status: 'all' })} />
        </div>
      </div>
    )
  }

  // 行内开关：取最新详情，翻转那一项，整体写回销售设置（接口是整体替换）
  const flip = async (row: PlanRow, key: SwitchKey) => {
    setBusyId(row.id)
    try {
      const { plan: detail } = await api.get(`v1/plans/${encodeURIComponent(row.id)}`, planResponseSchema)
      const res = await run('put', `v1/plans/${encodeURIComponent(row.id)}/sales`, flippedSalesBody(detail, key))
      if (res) toast(key === 'new' ? (res.allow_new_purchase ? `「${row.name}」已开放新购` : `「${row.name}」已停止新购`) : res.allow_renewal ? `「${row.name}」已开放续费` : `「${row.name}」已停止续费`)
    } catch (e) {
      fail(e)
    } finally {
      setBusyId(null)
    }
  }

  // 排序整份写回（接口要求恰好是现有全部套餐）；提示条给「撤销」，换回原来的顺序
  const allIds = (plans.data ?? []).map((p) => p.id)
  const reorder = async (next: string[], message: string, undo?: string[]) => {
    setPendingOrder(next)
    try {
      await api.put('v1/plans/order', planOrderSchema, { body: { ids: next }, idempotencyKey: intent.keyFor(['plans/order', next]) })
      intent.reset()
      toast(message, 'ok', undo && { action: { label: '撤销', onClick: () => void reorder(undo, '已恢复原来的顺序') } })
    } catch (e) {
      fail(e, { intent })
    } finally {
      await invalidate()
      setPendingOrder(null)
    }
  }

  const remove = async (row: PlanRow) => {
    try {
      const res = await api.delete(`v1/plans/${encodeURIComponent(row.id)}`, planDeletedSchema, { idempotencyKey: intent.keyFor(['plans/delete', row.id]) })
      intent.reset()
      setDeleting(null)
      await invalidate()
      toast(res.mode === 'soft' ? `已删除「${row.name}」，已买的用户用到到期` : `已删除「${row.name}」`)
    } catch (e) {
      setDeleting(null)
      fail(e, { intent })
    }
  }

  const onMenu = (row: PlanRow, key: RowMenuKey) => {
    switch (key) {
      case 'edit':
        return onOpen(row.id)
      case 'copy':
        return onCreate(row.id)
      case 'delete':
        return setDeleting(row)
    }
  }

  return (
    <div className={css.page}>
      {toolbar}
      {/* 「新建」进外框页头右侧的操作插槽 */}
      <PageActions>
        <Button variant="primary" icon={PlusSignIcon} onClick={() => onCreate()}>
          新建
        </Button>
      </PageActions>

      <div key={state.kind} className={css.swap}>
        <QueryView
        query={plans}
        rows={8}
        isEmpty={(rows) => rows.length === 0}
        empty={<Empty bare icon={<EmptyArt module="plans" />} title="还没有套餐" description="点「新建」建第一个套餐" />}
      >
        {(rows) => (
          <>
            <PlanTable
              rows={shown(rows)}
              hasAny={rows.length > 0}
              busyId={busyId}
              onOpen={onOpen}
              onFlip={(row, key) => void flip(row, key)}
              onMenu={onMenu}
              ordering={pendingOrder !== null}
              onMove={(row, dir) => {
                const next = movedOrder(allIds, shown(rows).map((p) => p.id), row.id, dir)
                if (next) void reorder(next, dir === 'up' ? `「${row.name}」已上移` : `「${row.name}」已下移`, allIds)
              }}
              onDrop={(id, target) => {
                const next = droppedOrder(allIds, shown(rows), id, target)
                if (next) void reorder(next, '顺序已更新，用户端同步', allIds)
              }}
            />
            {hiddenRetiredCount(rows, state.status) > 0 && (
              <Button variant="text" className={css.hiddenHint} onClick={() => onChange({ status: 'all' })}>
                另有 {hiddenRetiredCount(rows, state.status)} 个停售且没人用的套餐，点这里看全部
              </Button>
            )}
          </>
        )}
        </QueryView>
      </div>

      {/* 不可撤销：长按确认（xiaobai 12-06 定，高风险操作都长按） */}
      {/* 后台外框把 tone="danger" 的确认键换成长按「按住删除套餐」（ui/Modal 的 HoldDangerConfirms） */}
      <ConfirmModal
        open={deleting !== null}
        title={`删除套餐「${deleting?.name ?? ''}」？`}
        body="删除后不能恢复。已经买了的用户照常用到到期，但不能续费。只想暂时不卖：关掉这一行的「新购」开关。"
        confirmLabel="删除套餐"
        tone="danger"
        onConfirm={() => (deleting ? remove(deleting) : undefined)}
        onCancel={() => setDeleting(null)}
      />
    </div>
  )
}

function PlanTable({
  rows,
  hasAny,
  busyId,
  onOpen,
  onFlip,
  onMenu,
  ordering,
  onMove,
  onDrop,
}: {
  rows: readonly PlanRow[]
  hasAny: boolean
  busyId: string | null
  onOpen: (id: string) => void
  onFlip: (row: PlanRow, key: SwitchKey) => void
  onMenu: (row: PlanRow, key: RowMenuKey) => void
  /** 排序正在保存：这时不能再拖、再移 */
  ordering: boolean
  onMove: (row: PlanRow, dir: 'up' | 'down') => void
  onDrop: (id: string, target: string) => void
}) {
  // 拖动排序：手柄在行首，落点按鼠标所在的行算；键盘用行末菜单的上移、下移
  const [dragId, setDragId] = useState<string | null>(null)
  const [overId, setOverId] = useState<string | null>(null)
  const ids = rows.map((r) => r.id)
  const rowUnder = (e: DragEvent): string | null => {
    const tr = (e.target as Element).closest('tbody > tr')
    return tr?.parentElement ? (ids[Array.from(tr.parentElement.children).indexOf(tr)] ?? null) : null
  }
  const endDrag = () => {
    setDragId(null)
    setOverId(null)
  }

  const flipCell = (r: PlanRow, key: SwitchKey) => {
    const v = switchView(r, key)
    if (!v) return null
    return (
      // 开关与菜单所在格自己拦住点击与按键，不会顺带进详情
      <span onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()} title={v.reason ?? undefined}>
        <Switch
          aria-label={`${r.name}${key === 'new' ? '新购' : '续费'}`}
          checked={v.checked}
          disabled={v.disabled || busyId === r.id}
          onChange={() => onFlip(r, key)}
        />
      </span>
    )
  }

  // 12-06 减法：删「状态」「权限组」两列与名称、价格、额度的第二行；正常状态不写，例外标在名称格右端（rowFlags）
  const columns: TableColumn<PlanRow>[] = [
    {
      key: 'drag',
      header: '',
      width: '28px',
      hideOnMobile: true,
      render: (r) => (
        <span
          className={css.handle}
          aria-hidden="true"
          title="按住拖动排序"
          draggable={!ordering}
          onClick={(e) => e.stopPropagation()}
          onDragStart={(e) => {
            e.dataTransfer.effectAllowed = 'move'
            // Firefox 不带数据就不开始拖动
            e.dataTransfer.setData('text/plain', r.id)
            const tr = e.currentTarget.closest('tr')
            if (tr) e.dataTransfer.setDragImage(tr, 16, tr.offsetHeight / 2)
            setDragId(r.id)
          }}
          onDragEnd={endDrag}
        >
          <HugeiconsIcon icon={DragDropVerticalIcon} size={16} strokeWidth={1.6} />
        </span>
      ),
    },
    {
      key: 'name',
      header: '名称',
      render: (r) => (
        <span className={css.cellName}>
          {/* 标签固定在这一格右端，各行对齐（12-06 xiaobai：不跟在长短不一的名字后面） */}
          <span className="tag-end">
            <span className={css.nameText} title={r.name}>
              {r.name}
            </span>
            <span>
              {(() => {
                const f = primaryFlag(rowFlags(r))
                return f ? (
                  <Tag tone={f.tone} title={f.hint}>
                    {f.label}
                  </Tag>
                ) : null
              })()}
            </span>
          </span>
          {/* 手机上价格列收起，主价挪到这里 */}
          <span className={`${css.subText} m-only`}>{priceSummary(r).main}</span>
        </span>
      ),
    },
    {
      key: 'price',
      hideOnMobile: true,
      header: '价格',
      // 价格、额度按比例分，宽屏上名称不会独占大片空白；手机上这两列收起，名称吃满
      width: '20%',
      render: (r) => {
        const p = priceSummary(r)
        return (
          <span className={css.nowrap} title={p.all}>
            {p.main}
            {p.more && <span className={css.moreText}> · {p.more}</span>}
          </span>
        )
      },
    },
    {
      key: 'quota',
      hideOnMobile: true,
      header: '额度',
      width: '20%',
      render: (r) => {
        const view = planListView(r)
        return (
          <span className={css.nowrap}>
            {view.quota}
            <span className={css.moreText}> · {view.devices}</span>
          </span>
        )
      },
    },
    {
      key: 'subs',
      hideOnMobile: true,
      header: '有效订阅',
      width: '84px',
      align: 'right',
      render: (r) => <span className={css.monoText}>{planListView(r).subs}</span>,
    },
    { key: 'new', hideOnMobile: true, header: '新购', width: '64px', render: (r) => flipCell(r, 'new') },
    { key: 'renewal', hideOnMobile: true, header: '续费', width: '64px', render: (r) => flipCell(r, 'renewal') },
    {
      key: 'actions',
      header: '',
      width: '96px',
      align: 'right',
      render: (r) => (
        <span className={css.rowActs} onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()}>
          {/* 「编辑」直接露在行末（2026-11-10 第 3 批），菜单里不再重复它 */}
          <button type="button" className={css.rowLink} onClick={() => onMenu(r, 'edit')}>
            编辑
          </button>
          <Menu
            label={`${r.name}的操作`}
            triggerLabel={`${r.name}的操作`}
            triggerClassName={css.menuTrigger}
            trigger={<span aria-hidden="true">⋯</span>}
            align="end"
            entries={[
              ...rowMenu()
                .filter((m) => m.key !== 'edit')
                .flatMap((m) => [
                  ...(m.separator ? [{ kind: 'separator' as const, key: `sep-${m.key}` }] : []),
                  { kind: 'item' as const, key: m.key, label: m.label, onSelect: () => onMenu(r, m.key) },
                ]),
              { kind: 'separator' as const, key: 'sep-order' },
              { kind: 'item' as const, key: 'up', label: '上移', disabled: !canMove(rows, r.id, 'up') || ordering, onSelect: () => onMove(r, 'up') },
              { kind: 'item' as const, key: 'down', label: '下移', disabled: !canMove(rows, r.id, 'down') || ordering, onSelect: () => onMove(r, 'down') },
            ]}
          />
        </span>
      ),
    },
  ]

  if (rows.length === 0) {
    return hasAny ? <Empty bare title="没有匹配的套餐" description="换个筛选条件，或点「新建」" /> : null
  }
  const canDrop = (target: string | null) => dragId !== null && target !== null && droppedOrder(ids, rows, dragId, target) !== null
  const hover = (e: DragEvent) => {
    const target = rowUnder(e)
    if (!canDrop(target)) return setOverId(null)
    e.preventDefault()
    e.dataTransfer.dropEffect = 'move'
    setOverId(target)
  }
  return (
    <div
      onDragEnter={hover}
      onDragOver={hover}
      onDrop={(e) => {
        const target = rowUnder(e)
        if (!dragId || !target || !canDrop(target)) return
        e.preventDefault()
        onDrop(dragId, target)
        endDrag()
      }}
    >
      <Table
        label="套餐列表"
        columns={columns}
        rows={rows}
        rowKey={(r) => r.id}
        onRowClick={(r) => onOpen(r.id)}
        rowClassName={(r) => {
          if (r.id === dragId) return css.dragging
          if (r.id !== overId || !dragId) return undefined
          return ids.indexOf(r.id) < ids.indexOf(dragId) ? css.dropBefore : css.dropAfter
        }}
        boxed
        overflowVisible
        fixedLayout
      />
    </div>
  )
}
