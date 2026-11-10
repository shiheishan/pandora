import { describe, expect, it } from 'vitest'
import { attentionLabel, guardBadges, looksMarked } from './behaviorLogic'

const att = { watch: 2, would_ban: 1, open_cases: 3, challenged_24h: 0, would_block_24h: 0 }

describe('guardBadges', () => {
  it('侧栏数字 = 页签数字之和，口径写进悬停文字', () => {
    const b = guardBadges(att)
    expect(b.nav?.count).toBe(6)
    expect(b.tabs['security:todo']?.count).toBe(6)
    expect(b.subs).toEqual({ 'todo/behavior': 3, 'todo/cases': 3 })
    expect(b.nav?.label).toBe(attentionLabel(att))
  })
  it('没有待处理或还没加载时不画', () => {
    expect(guardBadges(undefined).nav).toBeNull()
    expect(guardBadges({ ...att, watch: 0, would_ban: 0, open_cases: 0 })).toEqual({ nav: null, tabs: {}, subs: {} })
  })
})

describe('looksMarked', () => {
  it('认水印标记的形状', () => {
    expect(looksMarked('# pdwm-abcdefghijklmnop')).toBe(true)
    expect(looksMarked('# pdwm-short')).toBe(false)
  })
})
