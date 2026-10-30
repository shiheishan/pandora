import type { TagTone } from '../../../ui'
import { DEFENSE_MODES, type DefenseHour, type DefenseMode, type DefenseServer, type DefenseSettings } from './schemas'

// ---------------------------------------------------------------------------
// 开关
// ---------------------------------------------------------------------------
export const MODE_LABEL: Readonly<Record<DefenseMode, string>> = { off: '关闭', monitor: '仅观察', enforce: '强制执行' }

export const MODE_OPTIONS = DEFENSE_MODES.map((value) => ({ value, label: MODE_LABEL[value] }))

const RANK: Readonly<Record<DefenseMode, number>> = { off: 0, monitor: 1, enforce: 2 }

export type LevelKey = 'level2' | 'level3' | 'level4' | 'level5'

export interface LevelDef {
  key: LevelKey
  /** 节点上报里的级别名 */
  code: 'L2' | 'L3' | 'L4' | 'L5'
  name: string
  desc: string
  /** 节点引擎还没实现这一级：设置会存下并下发，但现在没有动作可执行 */
  planned?: true
}

export const LEVELS: readonly LevelDef[] = [
  { key: 'level2', code: 'L2', name: 'L2 降级', desc: '给可疑来源的握手限速、拒绝回落转发；不断开连接，真用户偶发误伤也只是慢一点。' },
  { key: 'level3', code: 'L3', name: 'L3 拖延', desc: '把高分来源拖进慢速应答，耗掉扫描器的时间和连接；有每来源与全局上限。' },
  { key: 'level4', code: 'L4', name: 'L4 临时封禁', desc: '在防火墙层丢弃来源的包，数分钟到数小时后自动解除。', planned: true },
  { key: 'level5', code: 'L5', name: 'L5 长期封禁', desc: '确认的恶意来源封禁，最长 30 天，必须能被人工解除。', planned: true },
]

export interface SettingsForm {
  mode: DefenseMode
  level2: DefenseMode
  level3: DefenseMode
  level4: DefenseMode
  level5: DefenseMode
}

export const formOf = (s: DefenseSettings): SettingsForm => ({ mode: s.mode, level2: s.level2, level3: s.level3, level4: s.level4, level5: s.level5 })

export const sameForm = (a: SettingsForm, b: SettingsForm): boolean =>
  a.mode === b.mode && a.level2 === b.level2 && a.level3 === b.level3 && a.level4 === b.level4 && a.level5 === b.level5

/** PUT 整份替换，五项都带 */
export const settingsBody = (f: SettingsForm): SettingsForm => ({ mode: f.mode, level2: f.level2, level3: f.level3, level4: f.level4, level5: f.level5 })

const min = (a: DefenseMode, b: DefenseMode): DefenseMode => (RANK[a] <= RANK[b] ? a : b)

/** 总开关是各级的上限：总开关关闭则各级都不动作，总开关仅观察则各级最多观察 */
export const effectiveMode = (f: SettingsForm, level: LevelKey): DefenseMode => min(f.mode, f[level])

/** 把改动写成一句话列表，给确认框用 */
export function changeLines(from: SettingsForm, to: SettingsForm): string[] {
  const lines: string[] = []
  if (from.mode !== to.mode) lines.push(`总开关：${MODE_LABEL[from.mode]} → ${MODE_LABEL[to.mode]}`)
  for (const l of LEVELS) if (from[l.key] !== to[l.key]) lines.push(`${l.name}：${MODE_LABEL[from[l.key]]} → ${MODE_LABEL[to[l.key]]}`)
  return lines
}

/** 把「会让防御变弱」的改动挑出来：总开关或某级降档（enforce→monitor→off） */
export function weakens(from: SettingsForm, to: SettingsForm): boolean {
  if (RANK[to.mode] < RANK[from.mode]) return true
  return LEVELS.some((l) => RANK[to[l.key]] < RANK[from[l.key]])
}

// ---------------------------------------------------------------------------
// 节点同步状态：面板期望 vs 节点回报
// ---------------------------------------------------------------------------
export type SyncKind = 'synced' | 'pending' | 'capped' | 'unknown' | 'stale'

export interface SyncView {
  kind: SyncKind
  label: string
  tone: TagTone
  /** 悬停 / 展开时的补充说明 */
  detail: string
}

/** 节点空闲时每 5 分钟报一次，超过三倍间隔没报视为失联 */
export const STALE_MS = 15 * 60_000

export function parseEffective(raw: string): Partial<Record<LevelDef['code'], DefenseMode>> {
  const out: Partial<Record<LevelDef['code'], DefenseMode>> = {}
  for (const part of raw.split(',')) {
    const [k, v] = part.trim().split('=')
    const level = LEVELS.find((l) => l.code === k)
    if (level && (DEFENSE_MODES as readonly string[]).includes(v ?? '')) out[level.code] = v as DefenseMode
  }
  return out
}

export function serverSync(server: DefenseServer, desired: DefenseSettings, now: Date): SyncView {
  const age = now.getTime() - new Date(server.reported_at).getTime()
  if (age > STALE_MS) return { kind: 'stale', label: '失联', tone: 'warn', detail: '节点超过 15 分钟没有上报，显示的是它最后一次的状态。' }
  if (server.applied_revision === 0) {
    return { kind: 'unknown', label: '未应用', tone: 'neutral', detail: '节点还没有应用过面板下发的开关（节点版本较旧，或刚连上）；按它本地的 defense.json 运行。' }
  }
  if (server.applied_revision < desired.revision) {
    return { kind: 'pending', label: '待应用', tone: 'info', detail: `面板开关是第 ${desired.revision} 版，节点停在第 ${server.applied_revision} 版；它在线时会很快跟上。` }
  }
  const eff = parseEffective(server.effective_levels)
  const form = formOf(desired)
  const diff = LEVELS.filter((l) => eff[l.code] !== undefined && eff[l.code] !== effectiveMode(form, l.key))
  if (diff.length > 0) {
    return {
      kind: 'capped',
      label: '本地压低',
      tone: 'warn',
      detail: `节点本地配置限制了这几级：${diff.map((l) => `${l.name}（实际${MODE_LABEL[eff[l.code]!]}）`).join('、')}。本地总开关关闭永远优先于面板。`,
    }
  }
  return { kind: 'synced', label: '已同步', tone: 'ok', detail: `节点已应用第 ${server.applied_revision} 版开关。` }
}

// ---------------------------------------------------------------------------
// 总览
// ---------------------------------------------------------------------------
export const WINDOWS: ReadonlyArray<readonly [number, string]> = [
  [24, '24 小时'],
  [72, '3 天'],
  [168, '7 天'],
  [720, '30 天'],
]

const SCENARIO_LABEL: Readonly<Record<string, string>> = {
  reality_reject: 'Reality 校验失败',
  tls_garbage: 'TLS 乱码',
  handshake_reset: '握手被重置',
  slow_handshake: '慢握手',
  protocol_garbage: '协议乱码',
  auth_fail: '认证失败',
  replay_hit: '重放命中',
  fallback_abuse: '回落滥用',
  multi_port: '多端口探测',
  handshake_throttled: '握手被限速',
}

export const scenarioLabel = (name: string): string => SCENARIO_LABEL[name] ?? name

export function levelLabel(level: number): string {
  switch (level) {
    case 0:
      return '观察'
    case 1:
      return 'L1 关注'
    case 2:
      return 'L2 降级'
    case 3:
      return 'L3 拖延'
    default:
      return `L${level}`
  }
}

export function levelTone(level: number): TagTone {
  if (level >= 3) return 'danger'
  if (level === 2) return 'warn'
  if (level === 1) return 'info'
  return 'neutral'
}

export interface Bar {
  /** 这根柱覆盖的第一个整点（ISO，UTC） */
  start: string
  /** 这根柱覆盖几个小时 */
  span: number
  events: number
  /** 0–100，最高的一根满格；有事件的至少 4，免得看不见 */
  pct: number
}

const HOUR_MS = 3_600_000

/** 柱子别太密：3 天内每小时一根，7 天内每 6 小时一根，更长每天一根 */
export const barSpanHours = (windowHours: number): number => (windowHours <= 72 ? 1 : windowHours <= 168 ? 6 : 24)

/**
 * 把库里「有事件才有行」的小时数据铺成连续的柱子：安静的小时补零，时间轴才是均匀的。
 * 柱子对齐到窗口末尾（当前整点）往回数，最后一根含当前这个小时。
 */
export function hourBars(hours: readonly DefenseHour[], windowHours: number, generatedAt: string): Bar[] {
  const span = barSpanHours(windowHours)
  const count = Math.ceil(windowHours / span)
  const lastHour = Math.floor(new Date(generatedAt).getTime() / HOUR_MS) * HOUR_MS
  const events = new Array<number>(count).fill(0)
  for (const h of hours) {
    const back = Math.floor((lastHour - new Date(h.hour).getTime()) / HOUR_MS / span)
    if (back >= 0 && back < count) events[count - 1 - back]! += h.events
  }
  const top = events.reduce((m, n) => Math.max(m, n), 0)
  return events.map((n, i) => ({
    start: new Date(lastHour - ((count - 1 - i) * span + (span - 1)) * HOUR_MS).toISOString(),
    span,
    events: n,
    pct: top === 0 || n === 0 ? 0 : Math.max(4, Math.round((n / top) * 100)),
  }))
}

export const nodeModeLabel = (mode: string): string => (DEFENSE_MODES as readonly string[]).includes(mode) ? MODE_LABEL[mode as DefenseMode] : mode || '—'
