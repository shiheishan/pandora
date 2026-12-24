import { describe, expect, it } from 'vitest'
import { emailSupport, suggestEmails } from './email-suffix'

const SUFFIXES = ['green.test', 'qq.test', 'one.test', 'Ocean.test', 'fox.test', 'yes.test', 'blue.test.test']

describe('注册邮箱的后缀提示', () => {
  it('输入 @ 之后才补全，按已输入的部分筛，最多五条', () => {
    expect(suggestEmails('zhang', SUFFIXES)).toEqual([])
    expect(suggestEmails('@', SUFFIXES)).toEqual([])
    expect(suggestEmails('zhang@', SUFFIXES)).toHaveLength(5)
    expect(suggestEmails('Zhang@OC', SUFFIXES)).toEqual(['Zhang@ocean.test'])
    expect(suggestEmails('zhang@qq.test', SUFFIXES)).toEqual([])
  })

  it('同后端：取最后一个 @ 之后、整段相等、不分大小写', () => {
    expect(emailSupport('zhang@OCEAN.test', SUFFIXES)).toEqual({ state: 'ok' })
    expect(emailSupport('zhang@mail.qq.test', SUFFIXES)).toEqual({ state: 'unsupported', domain: 'mail.qq.test' })
    expect(emailSupport('zhang@qq.test@cloud.test', SUFFIXES)).toEqual({ state: 'unsupported', domain: 'cloud.test' })
  })

  it('还没输完不说不支持；离开输入框后才算', () => {
    for (const email of ['zhang', 'zhang@', 'zhang@clo', 'zhang@cloud.t', 'zhang@blue.test']) {
      expect(emailSupport(email, SUFFIXES), email).toEqual({ state: 'unknown' })
    }
    expect(emailSupport('zhang@blue.test', SUFFIXES, true)).toEqual({ state: 'unsupported', domain: 'blue.test' })
    expect(emailSupport('zhang@', SUFFIXES, true)).toEqual({ state: 'unknown' })
  })

  it('没设白名单时什么都不说', () => {
    expect(emailSupport('zhang@cloud.test', [], true)).toEqual({ state: 'unknown' })
  })
})
