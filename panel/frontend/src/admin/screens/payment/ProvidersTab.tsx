import { copyText } from '../../../core/clipboard'
import { noContent } from '../../../core/api'
import { useMutation } from '@tanstack/react-query'
import { PlusSignIcon } from '@hugeicons-pro/core-stroke-rounded'
import { useState, type ReactNode } from 'react'
import { useApi } from '../../../shell/runtime'
import { Button, ConfirmModal, Empty, Menu, QueryView, Segmented, Switch, Table, Tag, useToast, type TableColumn } from '../../../ui'
import { HelpTip } from '@/components/ui/help-tip'
import { EmptyArt, PageActions } from '../../kit'
import { useFailure } from '../../actions'
import { toggledSchema, useInvalidateBilling, useProviders, useTestProvider, type Provider } from '../billing/queries'
import css from '../billing/Billing.module.css'
import {
  commonMinAmount,
  providerMode,
  providerNote,
  providerRowEntries,
  providerTag,
  providerTestText,
  rateLabel,
  supportsRoutingRole,
  todayLabel,
  moveCode,
  toggleBody,
  type ProviderMode,
  type ProviderRowKey,
} from './providers'
import { isEditableProvider } from './provider-form'
import { isOffline } from '../billing/logic'
import { CallbackBaseDialog } from './CallbackBaseDialog'
import { ProviderDialog } from './ProviderDialog'
import { RouteStatus } from './RouteStatus'

interface Pending {
  p: Provider
  target: ProviderMode
}

export function ProvidersTab({ now }: { now: Date }) {
  const providers = useProviders()
  const move = useMoveProvider()
  const test = useTestRow()
  const copyUrl = useCopyUrl()
  const toggle = useToggleProvider()
  const [callbackOpen, setCallbackOpen] = useState(false)
  const [pending, setPending] = useState<Pending | null>(null)
  // null = 关；'new' = 新建；Provider = 编辑这一条
  const [form, setForm] = useState<Provider | 'new' | null>(null)

  return (
    <div className={css.page}>
      <PageActions>
        <Button onClick={() => setCallbackOpen(true)}>回调地址</Button>
        <Button variant="primary" icon={PlusSignIcon} onClick={() => setForm('new')}>
          新建渠道
        </Button>
      </PageActions>
      <QueryView query={providers} shape="table" isEmpty={(d) => d.length === 0} empty={<Empty icon={<EmptyArt module="payment" />} title="还没有支付渠道" description="点「新建渠道」接入易支付、BTCPay Server 或 CoinPayments。" />}>
        {(rows) => (
          <ProviderTable
            rows={rows}
            now={now}
            onToggle={(target, p) => setPending({ p, target })}
            onEdit={setForm}
            onMove={(p, dir) => void move(rows, p, dir)}
            onTest={(p) => void test(p)}
            onCopyUrl={(p) => void copyUrl(p)}
          />
        )}
      </QueryView>
      <CallbackBaseDialog open={callbackOpen} onClose={() => setCallbackOpen(false)} />
      <ToggleDialog pending={pending} onClose={() => setPending(null)} />
      <ProviderDialog open={form !== null} editing={form === 'new' ? null : form} onStart={(p) => toggle(p, 'on')} onClose={() => setForm(null)} />
    </div>
  )
}

const roles = [
  { value: 'primary', label: '优先' },
  { value: 'normal', label: '自动' },
  { value: 'backup', label: '备用' },
] as const

function ProviderTable({
  rows,
  now,
  onToggle,
  onEdit,
  onMove,
  onTest,
  onCopyUrl,
}: {
  rows: Provider[]
  now: Date
  onToggle: (target: ProviderMode, p: Provider) => void
  onEdit: (p: Provider) => void
  onMove: (p: Provider, dir: -1 | 1) => void
  onTest: (p: Provider) => void
  onCopyUrl: (p: Provider) => void
}) {
  const api = useApi()
  const fail = useFailure()
  const invalidate = useInvalidateBilling()
  const role = useMutation({
    mutationFn: ({ code, routing_role }: Pick<Provider, 'code' | 'routing_role'>) =>
      api.put(`v1/payment-providers/${encodeURIComponent(code)}/routing-role`, noContent, { body: { routing_role } }),
    onError: (error) => fail(error),
    // 更换优先渠道时，原渠道会转为自动，等整表刷新完再允许下一次切换。
    onSettled: () => invalidate(),
  })
  const run = (p: Provider, key: ProviderRowKey) => {
    if (key === 'up') onMove(p, -1)
    else if (key === 'down') onMove(p, 1)
    else if (key === 'test') onTest(p)
    else if (key === 'copyUrl') onCopyUrl(p)
    else onToggle('off', p)
  }
  const commonMin = commonMinAmount(rows)
  const roleControl = (p: Provider) => (
    <Segmented
      label={`${p.display_name} 收款角色`}
      size="sm"
      options={roles}
      value={p.routing_role}
      onChange={(routing_role) => {
        if (!role.isPending && routing_role !== p.routing_role) role.mutate({ code: p.code, routing_role })
      }}
    />
  )
  const columns: TableColumn<Provider>[] = [
    {
      key: 'name',
      header: '渠道',
      render: (p) => {
        const note = providerNote(p, now, commonMin)
        const tag = providerTag(p)
        return (
          <div data-slot="provider" className="flex min-w-0 flex-col gap-0.5">
            <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <b className="font-semibold" title={isOffline(p) ? '线下收款与「标记已支付」记在这里，结账页不显示' : undefined}>
                {p.display_name}
              </b>
              {tag && <Tag tone={tag.tone}>{tag.label}</Tag>}
            </span>
            <span className={note.tone === 'danger' ? 'text-label text-destructive' : 'text-label text-muted-foreground'}>{note.text}</span>
            {/* 手机上只剩这一格和开关：方式、成交、角色都收到名称下面 */}
            <div className="m-only">
              <div className="flex flex-col items-start gap-2 pt-1">
                <span className="text-label text-muted-foreground tabular-nums">
                  今日 {todayLabel(p.today)} · 成功率 {rateLabel(p.success_rate_24h)}
                </span>
                <InRow>
                  <RouteStatus provider={p} />
                </InRow>
                {supportsRoutingRole(p) && (
                  <InRow busy={role.isPending} className="flex items-center gap-1">
                    {roleControl(p)}
                    <RoleHelp />
                  </InRow>
                )}
              </div>
            </div>
          </div>
        )
      },
    },
    {
      key: 'routes',
      header: '收款方式',
      width: '160px',
      hideOnMobile: true,
      render: (p) => (
        <InRow>
          <RouteStatus provider={p} />
        </InRow>
      ),
    },
    { key: 'today', header: '今日成交', width: '100px', align: 'right', hideOnMobile: true, render: (p) => <span className="num">{todayLabel(p.today)}</span> },
    {
      key: 'rate',
      header: <span title="近 24 小时进入终态的支付尝试里成功的比例">成功率</span>,
      width: '80px',
      align: 'right',
      hideOnMobile: true,
      render: (p) => <span className="num">{rateLabel(p.success_rate_24h)}</span>,
    },
    {
      key: 'routing_role',
      header: (
        <span className="inline-flex items-center gap-1">
          收款角色
          <RoleHelp />
        </span>
      ),
      width: '180px',
      hideOnMobile: true,
      render: (p) => supportsRoutingRole(p) && <InRow busy={role.isPending}>{roleControl(p)}</InRow>,
    },
    {
      key: 'accepting',
      header: '收新单',
      width: '76px',
      render: (p) =>
        !isOffline(p) && (
          <InRow className="flex items-center">
            <Switch aria-label={`${p.display_name} 收新单`} checked={providerMode(p) === 'on'} onChange={(e) => onToggle(e.target.checked ? 'on' : 'paused', p)} />
          </InRow>
        ),
    },
    {
      key: 'act',
      header: <span className="sr-only">操作</span>,
      width: '96px',
      align: 'right',
      render: (p) =>
        !isOffline(p) && (
          <InRow className="flex items-center justify-end gap-1">
            {isEditableProvider(p) && (
              <span className="max-sm:hidden">
                <Button variant="text" size="xs" onClick={() => onEdit(p)}>
                  编辑
                </Button>
              </span>
            )}
            <Menu
              label={`${p.display_name} 的操作`}
              triggerLabel={`${p.display_name} 的操作`}
              triggerClassName={css.menuTrigger}
              trigger={<span aria-hidden="true">⋯</span>}
              align="end"
              entries={providerRowEntries(p, rows).map((e) => ({ kind: 'item' as const, key: e.key, label: e.label, danger: e.danger, disabled: e.reason !== null, hint: e.reason ?? undefined, onSelect: () => run(p, e.key) }))}
            />
          </InRow>
        ),
    },
  ]
  return <Table label="支付渠道列表" columns={columns} rows={rows} rowKey={(p) => p.id} onRowClick={(p) => isEditableProvider(p) && onEdit(p)} />
}

function RoleHelp() {
  return (
    <HelpTip title="收款角色">
      <p>决定微信支付和支付宝的单子先走哪个渠道。</p>
      <ul className="flex flex-col gap-1">
        <li>
          <b className="font-semibold">优先</b>：先走它，全站至多一个
        </li>
        <li>
          <b className="font-semibold">自动</b>：由系统按收款表现分配
        </li>
        <li>
          <b className="font-semibold">备用</b>：别的渠道都不可用时才用
        </li>
      </ul>
    </HelpTip>
  )
}

/** 行内控件：点它、按它都不触发整行的「打开编辑」（浮层里的事件也照组件树冒泡到这里） */
function InRow({ busy, className, children }: { busy?: boolean; className?: string; children: ReactNode }) {
  return (
    <div className={className} aria-busy={busy || undefined} onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()}>
      {children}
    </div>
  )
}

/** ⋯ 里「复制回调地址」：回调地址原来每行常驻一行长网址，只有去渠道后台填的那一刻才要用 */
function useCopyUrl() {
  const toast = useToast()
  return async (p: Provider) => {
    if (await copyText(p.notify_url)) toast(`已复制 ${p.display_name} 的回调地址`)
    else toast(`复制失败，回调地址：${p.notify_url}`, 'danger')
  }
}

/** 行上「测试连通」：用已保存的配置测一次，结果用提示条说 */
function useTestRow() {
  const test = useTestProvider()
  const toast = useToast()
  const fail = useFailure()
  return async (p: Provider) => {
    try {
      const r = providerTestText(await test(p.code))
      toast(`${p.display_name}：${r.text}`, r.tone === 'ok' ? 'ok' : 'danger')
    } catch (e) {
      fail(e)
    }
  }
}

/** 上移 / 下移一位：POST v1/payment-providers/order，按新顺序传全部渠道代码；顺序同时决定用户端结账页的先后 */
function useMoveProvider() {
  const api = useApi()
  const fail = useFailure()
  const invalidate = useInvalidateBilling()
  return async (rows: Provider[], p: Provider, dir: -1 | 1) => {
    const codes = moveCode(rows, p.code, dir)
    if (!codes) return
    try {
      await api.post('v1/payment-providers/order', toggledSchema, { body: { codes } })
    } catch (e) {
      fail(e)
    } finally {
      void invalidate()
    }
  }
}

const COPY: Record<ProviderMode, { title: (n: string) => string; body: string; confirm: string; danger: boolean }> = {
  on: { title: (n) => `启用 ${n}？`, body: '用户端结账页最多 5 分钟内出现这个渠道。', confirm: '启用', danger: false },
  paused: { title: (n) => `${n} 暂停收新单？`, body: '用户端结账页最多 5 分钟内不再显示这个渠道，进行中的支付仍会回调。', confirm: '暂停收新单', danger: true },
  off: {
    title: (n) => `完全停用 ${n}？`,
    body: '结账页不再显示，渠道回调也不再处理：进行中的支付即使到账也不会自动入账，需要人工核对后「标记已支付」。一般暂停收新单就够了。',
    confirm: '完全停用',
    danger: true,
  },
}

/** POST v1/payment-providers/{code}/toggle：两个布尔都要传（漏传按 false）。成功返回 true，失败已提示过 */
function useToggleProvider() {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateBilling()
  return async (p: Provider, target: ProviderMode): Promise<boolean> => {
    try {
      await api.post(`v1/payment-providers/${encodeURIComponent(p.code)}/toggle`, toggledSchema, { body: toggleBody(target) })
      toast(target === 'on' ? `${p.display_name} 已启用，结账页最多 5 分钟内出现` : target === 'paused' ? `${p.display_name} 已停止收新单` : `${p.display_name} 已完全停用`)
      return true
    } catch (e) {
      fail(e)
      return false
    } finally {
      void invalidate()
    }
  }
}

function ToggleDialog({ pending, onClose }: { pending: Pending | null; onClose: () => void }) {
  const toggle = useToggleProvider()
  const copy = pending ? COPY[pending.target] : COPY.on
  const confirm = async () => {
    if (pending && (await toggle(pending.p, pending.target))) onClose()
  }
  const noCreds = pending?.target === 'on' && !pending.p.has_credentials
  return (
    <ConfirmModal
      open={pending !== null}
      title={copy.title(pending?.p.display_name ?? '')}
      body={noCreds ? `${copy.body}注意：这个渠道还没有配置凭据，用户选了也付不了款。` : copy.body}
      confirmLabel={copy.confirm}
      tone={copy.danger ? 'danger' : 'primary'}
      onCancel={onClose}
      onConfirm={confirm}
    />
  )
}
