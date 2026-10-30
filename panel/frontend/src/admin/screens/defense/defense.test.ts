import { describe, expect, it } from 'vitest'
import { barSpanHours, changeLines, effectiveMode, formOf, hourBars, levelLabel, parseEffective, scenarioLabel, serverSync, STALE_MS, weakens, type SettingsForm } from './logic'
import type { DefenseServer, DefenseSettings } from './schemas'

const NOW = new Date('2026-10-30T12:00:00Z')
const ago = (ms: number) => new Date(NOW.getTime() - ms).toISOString()

const desired: DefenseSettings = { mode: 'enforce', level2: 'enforce', level3: 'monitor', level4: 'monitor', level5: 'monitor', revision: 5, updated_at: ago(60_000) }

const server = (over: Partial<DefenseServer> = {}): DefenseServer => ({
  server_id: 's1',
  name: 'hk-1',
  reported_at: ago(60_000),
  mode: 'enforce',
  tripped: false,
  tracked_sources: 0,
  throttled_handshakes: 0,
  refused_fallbacks: 0,
  tarpitted: 0,
  udp_observed: 0,
  would_degrade: 0,
  would_tarpit: 0,
  degraded_events: 0,
  panics: 0,
  dropped_buckets: 0,
  effective_levels: 'L2=enforce,L3=monitor,L4=monitor,L5=monitor',
  applied_revision: 5,
  ...over,
})

describe('effectiveMode', () => {
  const f = formOf(desired)
  it('is the lower of the master switch and the level', () => {
    expect(effectiveMode(f, 'level2')).toBe('enforce')
    expect(effectiveMode({ ...f, mode: 'monitor' }, 'level2')).toBe('monitor')
    expect(effectiveMode({ ...f, mode: 'off' }, 'level2')).toBe('off')
    expect(effectiveMode({ ...f, level2: 'off' }, 'level2')).toBe('off')
    expect(effectiveMode(f, 'level3')).toBe('monitor')
  })
})

describe('weakens and changeLines', () => {
  const base: SettingsForm = formOf(desired)
  it('flags only downgrades', () => {
    expect(weakens(base, { ...base, level3: 'enforce' })).toBe(false)
    expect(weakens(base, { ...base, level2: 'monitor' })).toBe(true)
    expect(weakens(base, { ...base, mode: 'off' })).toBe(true)
    expect(weakens(base, { ...base, level3: 'off' })).toBe(true)
    expect(weakens(base, base)).toBe(false)
  })
  it('lists each change once, master first', () => {
    expect(changeLines(base, { ...base, mode: 'monitor', level3: 'enforce' })).toEqual(['总开关：强制执行 → 仅观察', 'L3 拖延：仅观察 → 强制执行'])
    expect(changeLines(base, base)).toEqual([])
  })
})

describe('parseEffective', () => {
  it('reads the node report and ignores junk', () => {
    expect(parseEffective('L2=enforce,L3=monitor,L4=off,L5=monitor')).toEqual({ L2: 'enforce', L3: 'monitor', L4: 'off', L5: 'monitor' })
    expect(parseEffective('')).toEqual({})
    expect(parseEffective('L2=bogus,L9=enforce,nonsense')).toEqual({})
  })
})

describe('serverSync', () => {
  it('is synced when the node applied the current revision and nothing is capped', () => {
    expect(serverSync(server(), desired, NOW)).toMatchObject({ kind: 'synced', tone: 'ok' })
  })
  it('is pending when the node is on an older revision', () => {
    expect(serverSync(server({ applied_revision: 4 }), desired, NOW)).toMatchObject({ kind: 'pending' })
  })
  it('is unknown when the node never applied a panel revision', () => {
    expect(serverSync(server({ applied_revision: 0, effective_levels: '' }), desired, NOW)).toMatchObject({ kind: 'unknown' })
  })
  it('is capped when the local config holds a level below what the panel asks', () => {
    const v = serverSync(server({ effective_levels: 'L2=monitor,L3=monitor,L4=monitor,L5=monitor' }), desired, NOW)
    expect(v.kind).toBe('capped')
    expect(v.detail).toContain('L2 降级')
  })
  it('does not call a level capped just because the master switch already lowers it', () => {
    const off = { ...desired, mode: 'off' as const }
    expect(serverSync(server({ effective_levels: 'L2=off,L3=off,L4=off,L5=off' }), off, NOW).kind).toBe('synced')
  })
  it('is stale after 15 minutes without a report, whatever else is true', () => {
    expect(serverSync(server({ reported_at: ago(STALE_MS + 1000) }), desired, NOW).kind).toBe('stale')
    expect(serverSync(server({ reported_at: ago(STALE_MS - 1000) }), desired, NOW).kind).toBe('synced')
  })
})

describe('hourBars', () => {
  const END = '2026-10-30T12:20:00Z' // 当前整点 12:00，最后一根含它
  const h = (iso: string, events: number) => ({ hour: iso, events, sources: 1 })

  it('fills quiet hours with zero so the axis is even, ending at the current hour', () => {
    const bars = hourBars([h('2026-10-30T12:00:00Z', 200), h('2026-10-30T10:00:00Z', 100), h('2026-10-30T09:00:00Z', 1)], 24, END)
    expect(bars).toHaveLength(24)
    expect(bars[23]).toMatchObject({ start: '2026-10-30T12:00:00.000Z', span: 1, events: 200, pct: 100 })
    expect(bars[22]!.events).toBe(0)
    expect(bars[21]).toMatchObject({ events: 100, pct: 50 })
    expect(bars[20]).toMatchObject({ events: 1, pct: 4 })
    expect(bars[0]!.start).toBe('2026-10-29T13:00:00.000Z')
  })
  it('ignores rows outside the window and handles an empty window', () => {
    const bars = hourBars([h('2026-10-28T00:00:00Z', 999), h('2026-10-30T13:00:00Z', 999)], 24, END)
    expect(bars.every((b) => b.events === 0 && b.pct === 0)).toBe(true)
    expect(hourBars([], 24, END)).toHaveLength(24)
  })
  it('groups hours into wider bars for long windows', () => {
    expect(barSpanHours(24)).toBe(1)
    expect(barSpanHours(72)).toBe(1)
    expect(barSpanHours(168)).toBe(6)
    expect(barSpanHours(720)).toBe(24)
    const week = hourBars([h('2026-10-30T12:00:00Z', 5), h('2026-10-30T07:00:00Z', 7)], 168, END)
    expect(week).toHaveLength(28)
    // 最后一根是 07:00–12:00（含 12:00 这个小时），两行都落在里面
    expect(week[27]).toMatchObject({ span: 6, events: 12 })
    const month = hourBars([h('2026-10-30T12:00:00Z', 5), h('2026-10-29T13:00:00Z', 7)], 720, END)
    expect(month).toHaveLength(30)
    expect(month[29]!.events).toBe(12)
  })
})

describe('labels', () => {
  it('falls back to the raw name for scenarios the panel does not know yet', () => {
    expect(scenarioLabel('reality_reject')).toBe('Reality 校验失败')
    expect(scenarioLabel('scenario_42')).toBe('scenario_42')
    expect(levelLabel(2)).toBe('L2 降级')
    expect(levelLabel(7)).toBe('L7')
  })
})
