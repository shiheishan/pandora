import { formatMoney } from '../../../core/format'
import type { PlanDetail, PlanRow } from './api'
import {
  activePrices,
  bytesToGb,
  emptyCreate,
  periodLabel,
  salesBody,
  salesForm,
  strOrNull,
  tierOf,
  yuanText,
  type CreateForm,
  type TierKey,
} from './model'

// ---------------------------------------------------------------------------
// 套餐列表的行内操作：价格标签、权限组名、新购 / 续费开关、待发布提示、行菜单、复制成新套餐。
// 全是纯函数，配单测；调接口与弹窗在 PlanList.tsx。
// ---------------------------------------------------------------------------

/** 订阅套餐各档的叫法：照 Xboard 列表的「月付 / 季付 / 半年付 / 年付」 */
const TIER_LABEL: Readonly<Record<TierKey, string>> = {
  'month:1': '月付',
  'month:3': '季付',
  'month:6': '半年付',
  'year:1': '年付',
  'year:2': '两年付',
  'year:3': '三年付',
}

/** 价格列的小标签：每个在售周期一枚，最后是重置包；没定价写「未定价」 */
export function priceChips(row: Pick<PlanRow, 'kind' | 'prices' | 'reset'>): string[] {
  const live = activePrices(row.prices)
  const chips: string[] = []
  for (const p of live) {
    if (p.billing_interval === 'one_time') {
      chips.push(`一次性 ${formatMoney(p.unit_amount)}`)
      continue
    }
    const key = tierOf(p.billing_interval, p.interval_count)
    chips.push(`${key ? TIER_LABEL[key] : periodLabel(p.billing_interval, p.interval_count)} ${formatMoney(p.unit_amount)}`)
  }
  if (chips.length === 0) return ['未定价']
  if (row.reset) chips.push(`重置包 ${formatMoney(row.reset.price)}`)
  return chips
}

/** 权限组列：写权限组名字（最多两个，多的写「等 N 个」）；没绑写「未绑定」并标警示；names 里查不到的是已停用的池 */
export function lineLabel(
  row: Pick<PlanRow, 'status' | 'pool_ids' | 'node_count'>,
  names: ReadonlyMap<string, string>,
): { text: string; warn: boolean } {
  if (row.pool_ids.length === 0) return { text: '未绑定', warn: row.status !== 'archived' }
  // 绑着全部（未停用的）权限组：写「全部权限组」，不把名字一个个列出来
  if (names.size > 0 && row.pool_ids.length === names.size && row.pool_ids.every((id) => names.has(id))) return { text: '全部权限组', warn: row.status !== 'archived' && row.node_count === 0 }
  const known = row.pool_ids.map((id) => names.get(id)).filter((n): n is string => n !== undefined)
  // 池名可以是「低级 + 企业」这样的组合：套餐的实际可用范围是各池成员的并集，按成员去重后列出，不让人去猜「组合 1·2·4·6」是什么
  const members = [...new Set(known.flatMap((n) => n.split(POOL_NAME_JOINER).map((m) => m.trim()).filter((m) => m !== '')))]
  const text = members.length === 0 ? `${row.pool_ids.length} 个权限组` : members.length > LINE_SHOWN ? `${members.slice(0, LINE_SHOWN).join('、')} 等 ${members.length} 项` : members.join('、')
  return { text, warn: row.status !== 'archived' && row.node_count === 0 }
}

/** 权限组池名里分隔成员的符号（节点池按组合划分时，名字写成「低级 + 企业 + 高级」） */
export const POOL_NAME_JOINER = ' + '
const LINE_SHOWN = 4

export type SwitchKey = 'new' | 'renewal'

export interface SwitchView {
  checked: boolean
  disabled: boolean
  /** 灰着时的原因，悬停显示；能点为 null */
  reason: string | null
}

/** 行内「新购」「续费」开关：已归档、还没发布、一次性套餐的续费都灰着并说原因 */
export function switchView(row: Pick<PlanRow, 'status' | 'kind' | 'allow_new_purchase' | 'allow_renewal'>, key: SwitchKey): SwitchView {
  const checked = key === 'new' ? row.allow_new_purchase : row.allow_renewal
  if (row.status === 'archived') return { checked, disabled: true, reason: '已归档的套餐不能再改销售设置' }
  if (key === 'renewal' && row.kind === 'one_time') return { checked: false, disabled: true, reason: '一次性套餐不能续费' }
  if (row.status === 'draft') return { checked, disabled: true, reason: '还没发布：发布后才会上架，再来开' }
  return { checked, disabled: false, reason: null }
}

/**
 * 点开关要提交的销售设置：以最新取到的详情为底（可见范围、变更、推荐都原样带回），只翻转点的那一个。
 * 销售接口是整体替换，所以不能只发一个字段；带的是详情里的 row_version，别人刚改过会 409，由调用方提示刷新。
 */
export function flippedSalesBody(detail: PlanDetail, key: SwitchKey) {
  const form = salesForm(detail)
  if (key === 'new') form.allowNew = !form.allowNew
  else form.allowRenewal = !form.allowRenewal
  return salesBody(form, detail.kind, detail.row_version)
}

/** 待发布提示：有未发布的草稿版本时给一句话，没有为 null */
export function pendingNote(row: Pick<PlanRow, 'status' | 'draft_version'>): string | null {
  if (row.draft_version === null) return null
  return row.status === 'draft' ? `还没上架，v${row.draft_version} 待发布` : `有改动待发布 v${row.draft_version}`
}

export type RowMenuKey = 'edit' | 'prices' | 'pools' | 'copy' | 'archive'

export interface RowMenuItem {
  key: RowMenuKey
  label: string
  /** 灰着的原因；null 能点 */
  reason: string | null
  danger?: boolean
  separator?: boolean
}

/** 行末「⋯」菜单：编辑、改价格、改权限组、复制成新套餐，最后是归档（红字，已归档的灰着） */
export function rowMenu(row: Pick<PlanRow, 'status'>): RowMenuItem[] {
  const archived = row.status === 'archived'
  const frozen = archived ? '已归档的套餐不能改' : null
  return [
    { key: 'edit', label: '查看与编辑', reason: null },
    { key: 'prices', label: '改价格', reason: frozen },
    { key: 'pools', label: '改权限组', reason: frozen },
    { key: 'copy', label: '复制成新套餐', reason: null, separator: true },
    { key: 'archive', label: '归档', reason: archived ? '已经归档' : null, danger: true, separator: true },
  ]
}

/** 复制成新套餐：用现有套餐的类型、说明、在售价格、额度、权限组和重置包预填新建表单，名字加「副本」。限速新建表单没有，不带。 */
export function copyForm(detail: PlanDetail): CreateForm {
  const f = emptyCreate(detail.kind)
  f.trafficReset = detail.kind === 'subscription' ? detail.traffic_reset : 'cycle'
  f.name = [...`${detail.name} 副本`].slice(0, 120).join('')
  f.description = detail.description ?? ''
  for (const p of activePrices(detail.prices)) {
    if (p.billing_interval === 'one_time') {
      f.amount = yuanText(p.unit_amount)
      f.days = p.validity_days === null ? '' : String(p.validity_days)
      continue
    }
    const key = tierOf(p.billing_interval, p.interval_count)
    if (key) f.tiers[key] = yuanText(p.unit_amount)
  }
  f.gb = bytesToGb(detail.traffic_bytes)
  f.devices = strOrNull(detail.max_devices)
  f.poolIds = [...detail.pool_ids]
  if (detail.reset) {
    f.resetOn = true
    f.resetPrice = yuanText(detail.reset.price)
    f.resetLimit = strOrNull(detail.reset.limit)
  }
  return f
}
