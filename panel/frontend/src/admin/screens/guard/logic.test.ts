import { describe, expect, it } from 'vitest'
import { addBody, addProblems, addResultText, emptyAddForm, modeBanner, rateText, rates, reasonLabel, reasonRows, ruleValueText, settingsProblems, splitValues, trendBars } from './logic'
import type { ScopeStats } from './schemas'

const stats = (over: Partial<ScopeStats> = {}): ScopeStats => ({
  totals: { pass: 90, would_block: 8, blocked: 2 },
  trend: [
    { hour: '2026-11-03T08:00:00Z', pass: 10, would_block: 0, blocked: 0 },
    { hour: '2026-11-03T09:00:00Z', pass: 30, would_block: 5, blocked: 5 },
    { hour: '2026-11-03T10:00:00Z', pass: 0, would_block: 0, blocked: 0 },
  ],
  reasons: { ua_deny: 3, ip_deny: 7 },
  ...over,
})

describe('统计', () => {
  it('命中占比包含本应拦与已拦，没有请求写「—」', () => {
    expect(rates(stats())).toEqual({ total: 100, hitPct: 10 })
    expect(rateText(rates(stats()))).toBe('10%')
    expect(rateText(rates(stats({ totals: { pass: 0, would_block: 0, blocked: 0 } })))).toBe('—')
  })

  it('趋势柱以最高的一根为 100%，有数据至少 4%，命中占柱的比例', () => {
    const bars = trendBars(stats())
    expect(bars.map((b) => b.pct)).toEqual([25, 100, 0])
    expect(bars[1]).toMatchObject({ total: 40, hit: 10, hitPct: 25 })
  })

  it('原因按次数从多到少，认不出的代号原样显示', () => {
    expect(reasonRows(stats({ reasons: { ua_deny: 3, ip_deny: 7, new_code: 1 } })).map((r) => [r.reason, r.n])).toEqual([['ip_deny', 7], ['ua_deny', 3], ['new_code', 1]])
    expect(reasonRows(stats({ reasons: { new_code: 1 } }))[0]?.label).toBe('new_code')
  })

  it('监控模式的横幅讲清「现在不拦」，有本应拦的写出数量', () => {
    expect(modeBanner('monitor', 0).tone).toBe('warn')
    expect(modeBanner('monitor', 1234).body).toContain('1,234')
    expect(modeBanner('enforce', 0).tone).toBe('ok')
  })
})

describe('名单表单', () => {
  it('多行输入按换行、逗号拆开，去空行', () => {
    expect(splitValues('1.1.1.1\n\n 2.2.2.2 ,3.3.3.3；4.4.4.4')).toEqual(['1.1.1.1', '2.2.2.2', '3.3.3.3', '4.4.4.4'])
  })

  it('校验：至少一条、最多 1000 条、备注最多 200 字', () => {
    const f = emptyAddForm()
    expect(addProblems(f)).toEqual({ values: '至少填一条' })
    expect(addProblems({ ...f, values: Array.from({ length: 1001 }, (_, i) => `10.0.${Math.floor(i / 250)}.${i % 250}`).join('\n') })).toEqual({ values: '一次最多 1000 条' })
    expect(addProblems({ ...f, values: '1.1.1.1', note: 'x'.repeat(201) })).toEqual({ note: '备注最多 200 个字' })
  })

  it('请求体带拆好的值与去空白的备注', () => {
    expect(addBody({ kind: 'ua', action: 'deny', scope: 'subscription', values: 'curl\npython', note: ' 脚本 ' })).toEqual({ kind: 'ua', action: 'deny', scope: 'subscription', values: ['curl', 'python'], note: '脚本' })
  })

  it('结果一句话：新增、已存在、看不懂的（写出前两条）', () => {
    expect(addResultText({ added: 3, existing: 0, invalid: [] })).toEqual({ text: '新增 3 条', tone: 'ok' })
    expect(addResultText({ added: 1, existing: 2, invalid: ['a', 'b', 'c'] })).toEqual({ text: '新增 1 条，已存在 2 条，3 条看不懂（a、b…）', tone: 'danger' })
  })

  it('令牌只显示哈希前 12 位', () => {
    expect(ruleValueText({ kind: 'token', value: 'a'.repeat(64) })).toBe(`${'a'.repeat(12)}…`)
    expect(ruleValueText({ kind: 'ip', value: '1.2.3.4' })).toBe('1.2.3.4')
  })
})

describe('设置表单', () => {
  it('每分钟上限填 0 到 100000 的整数', () => {
    expect(settingsProblems({ mode: 'monitor', perMinute: '0', blockDatacenter: false, blockScanner: false })).toEqual({})
    expect(settingsProblems({ mode: 'monitor', perMinute: '100000', blockDatacenter: false, blockScanner: false })).toEqual({})
    expect(Object.keys(settingsProblems({ mode: 'monitor', perMinute: '-1', blockDatacenter: false, blockScanner: false }))).toEqual(['sub_ip_per_minute'])
    expect(Object.keys(settingsProblems({ mode: 'monitor', perMinute: '1.5', blockDatacenter: false, blockScanner: false }))).toEqual(['sub_ip_per_minute'])
    expect(Object.keys(settingsProblems({ mode: 'monitor', perMinute: '', blockDatacenter: false, blockScanner: false }))).toEqual(['sub_ip_per_minute'])
  })
})

describe('原因文案', () => {
  it('按来源网络判的原因有中文说明', () => {
    expect(reasonLabel('datacenter_ip')).toBe('来源是机房或云厂商')
    expect(reasonLabel('scanner_ip')).toBe('来源是公开的扫描器')
  })
})
