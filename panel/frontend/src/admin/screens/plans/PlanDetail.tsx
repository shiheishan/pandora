import { useState } from 'react'
import { ProductsTab } from '../nodes/ProductsTab'
import { formatMoney } from '../../../core/format'
import { Button, ConfirmModal, Input, QueryView, Select, Tag, useToast } from '../../../ui'
import { Callout, DetailPage, KvList, KvRow, Row, RowList, SectionTitle, SideFact, SideFacts, StatusBanner } from '../../kit'
import { usePlan, usePlanPools, type PlanDetail } from './api'
import css from './Detail.module.css'
import { PlanPreview } from './PlanPreview'
import { previewFromPlan } from './previewModel'
import { BoostModal } from './BoostModal'
import { BasicModal, OnceModal, ResetModal, SalesModal, UsageModal, usePlanWrite } from './EditModals'
import {
  activeTierPrice,
  basicFacts,
  detailTabs,
  draftVersion,
  overviewGroups,
  overviewNotes,
  parseAmount,
  planBanner,
  PLAN_STATUS_VIEW,
  planSubtitle,
  poolBindingWarning,
  poolsBody,
  priceListRows,
  publishCopy,
  rowVersionBody,
  tierPriceBody,
  TIERS,
  pickPool,
  versionListRows,
  type DetailTab,
  type OverviewGroupKey,
  type PriceListRow,
  type TierKey,
} from './model'

/** 按 mono / muted 标志拼值文本的类；两个都没有时回 undefined，避免空 className */
function valClass(row: { mono?: boolean; muted?: boolean }): string | undefined {
  return [row.mono ? css.mono : undefined, row.muted ? css.muted : undefined].filter(Boolean).join(' ') || undefined
}

/** 套餐详情整页（样稿 .dpage）：地址 /plans/<id>[/<tab>]，返回链接与页签由外层的 index.tsx 给 */
export function PlanDetailPage({
  id,
  tab,
  back,
  onTab,
}: {
  id: string
  tab: DetailTab
  back: { href: string; label: string }
  onTab: (t: DetailTab) => void
}) {
  const detail = usePlan(id)
  const plan = detail.data
  const draft = plan ? draftVersion(plan) : undefined
  const { busy, run } = usePlanWrite()
  const toast = useToast()

  const [editGroup, setEditGroup] = useState<OverviewGroupKey | null>(null)
  const [publishN, setPublishN] = useState<number | null>(null)

  const handlePublish = async () => {
    if (!plan || publishN === null) return
    const d = draftVersion(plan)
    if (!d) return
    const res = await run(
      'post',
      `v1/plans/${encodeURIComponent(plan.id)}/versions/${d.id}/publish`,
      rowVersionBody(plan.row_version),
    )
    if (res) {
      toast(`v${publishN} 已发布`)
      setPublishN(null)
    }
  }

  // 数据没回来（加载中 / 出错 / 404）：只画骨架，「不存在或已删除」与重试交给 QueryView
  if (!plan) {
    return (
      <DetailPage back={back} title="套餐">
        <QueryView query={detail} rows={6} empty={null}>
          {() => null}
        </QueryView>
      </DetailPage>
    )
  }

  const tabs = detailTabs(plan)
  const activeTab = tabs.some((t) => t.value === tab) ? tab : 'overview'
  const statusView = PLAN_STATUS_VIEW[plan.status]
  const publishConfirm = publishN !== null ? publishCopy(plan, publishN) : null
  const banner = planBanner(plan)
  const step = banner.action
  // 横幅右边的下一步：发布走确认框，跳页签就跳
  const bannerAction =
    step
      ? 'publish' in step
        ? { label: step.label, onClick: () => draft && setPublishN(draft.version), disabled: busy }
        : { label: step.label, onClick: () => onTab(step.tab) }
      : null

  return (
    <>
      <DetailPage
        back={back}
        title={plan.name}
        meta={
          <>
            <Tag tone={statusView.tone}>{statusView.label}</Tag>
            {plan.recommended && <Tag tone="info">推荐</Tag>}
            <span>{planSubtitle(plan)}</span>
          </>
        }
        tabs={{
          label: '套餐详情',
          items: tabs.map((t) => ({ value: t.value, label: t.label, badge: t.count })),
          value: activeTab,
          onChange: onTab,
        }}
        side={
          <div className={css.stack}>
            <SectionTitle>用户端预览</SectionTitle>
            <PlanPreview data={previewFromPlan(plan)} />
            <SectionTitle
              action={
                <Button variant="link" size="xs" onClick={() => setEditGroup('basic')}>
                  编辑
                </Button>
              }
            >
              基本资料
            </SectionTitle>
            <SideFacts label="基本资料">
              {basicFacts(plan).map((f) => (
                <SideFact key={f.k} label={f.k}>
                  <span className={valClass(f)}>{f.v}</span>
                  {f.hint && <span className={css.muted}> · {f.hint}</span>}
                </SideFact>
              ))}
            </SideFacts>
          </div>
        }
      >
        <StatusBanner
          tone={banner.tone}
          title={banner.title}
          body={banner.body}
          action={bannerAction}
        />
        {activeTab === 'overview' && (
          <OverviewTab plan={plan} onEdit={setEditGroup} onTab={onTab} />
        )}
        {activeTab === 'prices' && <PricesTab plan={plan} busy={busy} run={run} />}
        {activeTab === 'nodes' && <ProductsTab planId={plan.id} />}
        {activeTab === 'pools' && <PoolsTab plan={plan} busy={busy} run={run} />}
        {activeTab === 'versions' && (
          <VersionsTab
            plan={plan}
            busy={busy}
            onPublish={(n) => setPublishN(n)}
            onNewVersion={() => setEditGroup('usage')}
          />
        )}
      </DetailPage>

      {editGroup === 'basic' && <BasicModal open plan={plan} onClose={() => setEditGroup(null)} />}
      {editGroup === 'usage' && <UsageModal open plan={plan} onClose={() => setEditGroup(null)} />}
      {editGroup === 'sales' && <SalesModal open plan={plan} onClose={() => setEditGroup(null)} />}
      {editGroup === 'reset' && <ResetModal open plan={plan} onClose={() => setEditGroup(null)} />}
      {editGroup === 'boost' && <BoostModal open plan={plan} onClose={() => setEditGroup(null)} />}
      {editGroup === 'once' && <OnceModal open plan={plan} onClose={() => setEditGroup(null)} />}

      {publishConfirm && (
        <ConfirmModal
          open
          title={publishConfirm.title}
          body={publishConfirm.body}
          confirmLabel="发布"
          onCancel={() => setPublishN(null)}
          onConfirm={handlePublish}
        />
      )}
    </>
  )
}

/** 概览：提示条 + 各组只读键值 */
function OverviewTab({
  plan,
  onEdit,
  onTab,
}: {
  plan: PlanDetail
  onEdit: (key: OverviewGroupKey) => void
  onTab: (t: DetailTab) => void
}) {
  return (
    <>
      {/* 第一条已经在页面顶部的横幅里，这里只列其余的 */}
      {overviewNotes(plan).slice(1).map((n) => {
        const action = n.action
        return (
          <Callout
            key={n.text}
            action={action && 'tab' in action ? <Button size="sm" onClick={() => onTab(action.tab)}>{action.label}</Button> : undefined}
          >
            {n.text}
          </Callout>
        )
      })}

      {overviewGroups(plan).map((group) => (
        <section key={group.key}>
          <SectionTitle
            action={
              <Button variant="link" size="xs" onClick={() => onEdit(group.key)}>
                编辑
              </Button>
            }
          >
            {group.title}
          </SectionTitle>
          <KvList>
            {group.rows.map((row) => (
              <KvRow key={row.k} label={row.k}>
                <span className={valClass(row)}>{row.v}</span>
              </KvRow>
            ))}
          </KvList>
        </section>
      ))}
    </>
  )
}

/** 价格（只有订阅套餐有这个页签）：在售与已停售的各档，底部添加价格 */
function PricesTab({
  plan,
  busy,
  run,
}: {
  plan: PlanDetail
  busy: boolean
  run: ReturnType<typeof usePlanWrite>['run']
}) {
  const toast = useToast()
  const rows = priceListRows(plan)
  const [newTier, setNewTier] = useState<TierKey>('month:1')
  const [newAmount, setNewAmount] = useState('')
  const [addError, setAddError] = useState<string | undefined>()

  const existing = activeTierPrice(plan, newTier)
  const hint = existing ? `这一档在售 ${formatMoney(existing.unit_amount)}，添加后替换` : undefined

  const handleStop = async (tier: TierKey | null) => {
    if (!tier) return
    const res = await run(
      'put',
      `v1/plans/${encodeURIComponent(plan.id)}/prices`,
      tierPriceBody(plan.row_version, tier, null),
    )
    if (res) {
      toast('这一档已停售')
    }
  }

  const handleRestore = async (row: PriceListRow) => {
    if (!row.tier) return
    const res = await run(
      'put',
      `v1/plans/${encodeURIComponent(plan.id)}/prices`,
      tierPriceBody(plan.row_version, row.tier, row.unitAmount),
    )
    if (res) {
      toast('已恢复售卖')
    }
  }

  const handleAdd = async () => {
    const cents = parseAmount(newAmount)
    if (cents === null) {
      setAddError('填价格，最多两位小数')
      return
    }
    const res = await run(
      'put',
      `v1/plans/${encodeURIComponent(plan.id)}/prices`,
      tierPriceBody(plan.row_version, newTier, cents),
      {
        onFields: (fields) => {
          setAddError(Object.values(fields).join('；'))
        },
      },
    )
    if (res) {
      setNewAmount('')
      setAddError(undefined)
      toast('价格已保存')
    }
  }

  const tierOptions = TIERS.map((t) => ({ value: t.key, label: t.label }))

  return (
    <>
      <section>
        <SectionTitle>价格</SectionTitle>
        <KvList>
          {rows.map((row) => (
            <KvRow
              key={row.id}
              label={row.label}
              muted={!row.active}
              action={
                row.active ? (
                  <Button
                    size="xs"
                    variant="secondary"
                    disabled={busy}
                    aria-label={`停售${row.label}价格`}
                    onClick={() => void handleStop(row.tier)}
                  >
                    停售
                  </Button>
                ) : row.restorable ? (
                  <Button
                    size="xs"
                    variant="secondary"
                    disabled={busy}
                    aria-label={`恢复售卖${row.label}价格`}
                    onClick={() => void handleRestore(row)}
                  >
                    恢复售卖
                  </Button>
                ) : undefined
              }
            >
              <Tag tone={row.status.tone} className={css.priceTag}>
                {row.status.label}
              </Tag>
              <span className={css.mono}>{row.amount}</span>
              {row.note !== '' && <span className={css.muted}> · {row.note}</span>}
            </KvRow>
          ))}
        </KvList>
      </section>
      <section>
        <div className={css.addRow}>
          <Select
            aria-label="计费周期"
            fieldClassName={css.addTier}
            options={tierOptions}
            value={newTier}
            onChange={(e) => {
              setNewTier(e.target.value as TierKey)
              setAddError(undefined)
            }}
          />
          <Input
            mono
            fieldClassName={css.addAmount}
            inputMode="decimal"
            aria-label="价格（元）"
            placeholder="价格（元）"
            value={newAmount}
            onChange={(e) => {
              setNewAmount(e.target.value)
              setAddError(undefined)
            }}
            hint={hint}
            error={addError}
          />
          <Button size="sm" disabled={busy} onClick={() => void handleAdd()}>
            添加价格
          </Button>
        </div>
      </section>
    </>
  )
}

/** 服务器分组：照 Xboard 一个下拉选一个，改动立即生效 */
function PoolsTab({
  plan,
  busy,
  run,
}: {
  plan: PlanDetail
  busy: boolean
  run: ReturnType<typeof usePlanWrite>['run']
}) {
  const toast = useToast()
  const poolsQuery = usePlanPools(plan.id)

  const handlePick = async (poolId: string, poolName: string) => {
    const res = await run('put', `v1/plans/${encodeURIComponent(plan.id)}/pools`, poolsBody(plan.row_version, pickPool(poolId)))
    if (res) toast(`已改为「${poolName}」`)
  }

  return (
    <section>
      <SectionTitle hint="改动立即生效">服务器分组</SectionTitle>
      <QueryView query={poolsQuery} rows={2} empty={null} isEmpty={() => false}>
        {(pools) => {
          const warning = poolBindingWarning(pools, plan.pool_ids)
          const many = plan.pool_ids.length > 1
          return (
            <>
              {warning && <Callout>{warning}</Callout>}
              {many && <Callout>这个套餐现在绑了 {plan.pool_ids.length} 个分组（旧数据）。在下面选一个，就改成只绑它。</Callout>}
              {pools.length === 0 ? (
                <p className={css.mutedSmall}>还没有可用的服务器分组，先到「节点与服务器 › 权限组」建一个。</p>
              ) : (
                <Select
                  label="服务器分组"
                  placeholder="请选择"
                  disabled={busy}
                  options={pools.map((pool) => ({ value: pool.id, label: pool.name }))}
                  value={plan.pool_ids.length === 1 ? plan.pool_ids[0] : ''}
                  onChange={(e) => {
                    const pool = pools.find((x) => x.id === e.target.value)
                    if (pool) void handlePick(pool.id, pool.name)
                  }}
                />
              )}
            </>
          )
        }}
      </QueryView>
    </section>
  )
}

/** 发布记录：待发布的版本可发布，可改用量（打开用量弹窗，保存时可以勾立即发布） */
function VersionsTab({
  plan,
  busy,
  onPublish,
  onNewVersion,
}: {
  plan: PlanDetail
  busy: boolean
  onPublish: (n: number) => void
  onNewVersion: () => void
}) {
  const rows = versionListRows(plan)
  const draft = draftVersion(plan)

  return (
    <section>
      <SectionTitle
        action={
          <Button
            size="sm"
            disabled={draft !== undefined}
            title={draft ? `已有待发布的 v${draft.version}，先发布它` : undefined}
            onClick={onNewVersion}
          >
            改用量
          </Button>
        }
      >
        发布记录
      </SectionTitle>
      <RowList label="发布记录">
        {rows.map((row) => (
          <Row
            key={row.id}
            lead={
              <span className={css.versionLead}>
                <b className={css.versionN}>{`v${row.n}`}</b>
                <Tag tone={row.tone}>{row.label}</Tag>
              </span>
            }
            title={row.summary}
            meta={`${row.at}${row.by ? ` · ${row.by}` : ''}`}
            actions={
              row.isDraft ? (
                <Button variant="primary" size="sm" disabled={busy} onClick={() => onPublish(row.n)}>
                  发布
                </Button>
              ) : undefined
            }
          />
        ))}
      </RowList>
    </section>
  )
}
