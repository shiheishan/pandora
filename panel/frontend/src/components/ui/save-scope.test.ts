import { describe, expect, it } from 'vitest'
import { leavesPage, SaveScope, type SaveResult } from './save-scope-logic'

function section(count: number, result: SaveResult, log: string[], name: string) {
  return {
    count,
    save: async () => {
      log.push(`save ${name}`)
      return result
    },
    reset: () => void log.push(`reset ${name}`),
  }
}

describe('SaveScope', () => {
  it('一块没存成不拦后面的块，没改的块不发请求', async () => {
    const log: string[] = []
    const scope = new SaveScope()
    scope.set('a', section(2, false, log, 'a'))
    scope.set('b', section(0, true, log, 'b'))
    scope.set('c', section(1, '回调地址要同步改', log, 'c'))
    expect(scope.getSnapshot().count).toBe(3)
    expect(await scope.save()).toEqual({ ok: false, notes: ['回调地址要同步改'] })
    expect(log).toEqual(['save a', 'save c'])
  })

  it('保存中再点不重复发', async () => {
    let release!: () => void
    let calls = 0
    const scope = new SaveScope()
    scope.set('a', {
      count: 1,
      save: () => {
        calls += 1
        return new Promise((r) => (release = () => r(true)))
      },
      reset: () => {},
    })
    const first = scope.save()
    expect(await scope.save()).toBeNull()
    release()
    expect(await first).toEqual({ ok: true, notes: [] })
    expect(calls).toBe(1)
    expect(scope.getSnapshot().busy).toBe(false)
  })

  it('放弃只还原改过的块；块卸载后不再计数', () => {
    const log: string[] = []
    const scope = new SaveScope()
    scope.set('a', section(1, true, log, 'a'))
    scope.set('b', section(0, true, log, 'b'))
    scope.reset()
    expect(log).toEqual(['reset a'])
    scope.remove('a')
    expect(scope.getSnapshot().count).toBe(0)
  })
})

describe('leavesPage', () => {
  it('去掉深链锚不算离开，换页签和换查询算', () => {
    expect(leavesPage('#/system/site?focus=domains', '#/system/site')).toBe(false)
    expect(leavesPage('#/system/site', '#/system/theme')).toBe(true)
    expect(leavesPage('#/security/protect/settings?view=guard', '#/security/protect/settings?view=switches')).toBe(true)
  })
})
