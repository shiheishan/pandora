import { NO_POOL_HINT } from './basic-form'
import type { NodeRow } from './schemas'
import {
  dedupeTags,
  draftsFromRanges,
  limitToGiBText,
  parseLimitGiB,
  parseResetDay,
  parseSpeedMbps,
  rangesFromDrafts,
  scheduleError,
  speedKbpsToMbpsText,
  splitTags,
  tagsError,
  type RateRangeDraft,
} from './xb'

// 节点「设置」里走 PATCH v1/nodes/:id 的那些项。值都存成字符串或布尔，保存条才能逐项比出改了几处。

export interface NodeSettingsForm {
  /** 权限组 id，排好序用逗号连着 */
  pools: string
  allow_standalone_sale: boolean
  relay_only: boolean
  speed: string
  limit: string
  resetDay: string
  /** 时段倍率编辑稿的 JSON */
  schedule: string
  tags: string
}

export const joinIds = (ids: readonly string[]): string => [...ids].sort().join(',')
export const splitIds = (joined: string): string[] => (joined === '' ? [] : joined.split(','))
export const scheduleDrafts = (f: Pick<NodeSettingsForm, 'schedule'>): RateRangeDraft[] => JSON.parse(f.schedule) as RateRangeDraft[]

type SettingsNode = Pick<NodeRow, 'pools' | 'allow_standalone_sale' | 'relay_only' | 'speed_limit_kbps' | 'traffic' | 'traffic_rate_schedule' | 'tags'>

export const settingsFormFrom = (n: SettingsNode): NodeSettingsForm => ({
  pools: joinIds(n.pools.map((p) => p.id)),
  allow_standalone_sale: n.allow_standalone_sale,
  relay_only: n.relay_only,
  speed: speedKbpsToMbpsText(n.speed_limit_kbps),
  limit: limitToGiBText(n.traffic.limit_bytes),
  resetDay: n.traffic.reset_day === null ? '' : String(n.traffic.reset_day),
  schedule: JSON.stringify(draftsFromRanges(n.traffic_rate_schedule)),
  tags: n.tags.join('，'),
})

/**
 * 只带改过的项，错误的键与后端 422 的字段名相同。没动过的项不解析：
 * 上限的输入框只显示两位小数，拿它转回字节会把没人改的上限写成另一个数
 */
export function settingsBody(f: NodeSettingsForm, saved: NodeSettingsForm, active: boolean): { body: Record<string, unknown> } | { errors: Record<string, string> } | null {
  const body: Record<string, unknown> = {}
  const errors: Record<string, string> = {}
  const parsed = (key: string, value: unknown, invalid: string) => {
    if (value === 'invalid') errors[key] = invalid
    else body[key] = value
  }
  if (f.pools !== saved.pools) {
    if (f.pools === '' && active) errors.pool_ids = NO_POOL_HINT
    else body.pool_ids = splitIds(f.pools)
  }
  if (f.allow_standalone_sale !== saved.allow_standalone_sale) body.allow_standalone_sale = f.allow_standalone_sale
  if (f.relay_only !== saved.relay_only) body.relay_only = f.relay_only
  if (f.speed !== saved.speed) parsed('speed_limit_kbps', parseSpeedMbps(f.speed), '填 0.001 到 10000 之间的数，最多三位小数；不限请留空')
  if (f.limit !== saved.limit) parsed('traffic_limit_bytes', parseLimitGiB(f.limit), '填正数；不限请留空')
  if (f.resetDay !== saved.resetDay) parsed('traffic_reset_day', parseResetDay(f.resetDay), '填 1 到 31 的整数；不自动重置请留空')
  if (f.schedule !== saved.schedule) {
    const ranges = rangesFromDrafts(scheduleDrafts(f))
    const error = scheduleError(ranges)
    if (error) errors.traffic_rate_schedule = error
    else body.traffic_rate_schedule = ranges
  }
  if (f.tags !== saved.tags) {
    const tags = dedupeTags(splitTags(f.tags))
    const error = tagsError(tags)
    if (error) errors.tags = error
    else body.tags = tags
  }
  if (Object.keys(errors).length > 0) return { errors }
  return Object.keys(body).length > 0 ? { body } : null
}
