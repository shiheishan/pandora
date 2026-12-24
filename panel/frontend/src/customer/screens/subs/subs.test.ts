import { describe, expect, it } from 'vitest'
import { ApiError } from '../../../core/api-error'
import { sub } from '../common/testing'
import { deviceTipSub, movedTo, orderBy, pausedNote, renameError, rotateWaitText } from './logic'

describe('我的套餐 · 弹层', () => {
  it('换新链接超限：按份限频的剩余冷却写成「刚换过，N 分钟后才能再换」', () => {
    expect(rotateWaitText(new ApiError({ status: 429, code: 'rate_limited', message: '操作太频繁，请 9 分钟后再试' }))).toBe('刚换过，9 分钟后才能再换')
    expect(rotateWaitText(new ApiError({ status: 429, code: 'rate_limited', message: 'slow down' }))).toBe('刚换过，稍后才能再换')
    expect(rotateWaitText(new ApiError({ status: 409, code: 'conflict', message: 'x' }))).toBeNull()
  })

  it('改名失败：校验错误落到输入框（fields.label），撞名用服务端那句', () => {
    expect(renameError(new ApiError({ status: 422, code: 'validation_failed', message: '参数不合法', fields: { label: '名字最多 16 个字' } }))).toBe('名字最多 16 个字')
    expect(renameError(new ApiError({ status: 409, code: 'conflict', message: '这个名字已经用在「我的 · 标准版」上了', fields: { label: '换一个名字' } }))).toBe('这个名字已经用在「我的 · 标准版」上了')
  })
})

describe('再买一份 · 多一台设备的提示', () => {
  const a = sub({ id: 'a' })
  const b = sub({ id: 'b', plan_name: '进阶版' })
  const gone = sub({ id: 'x', status: 'expired' })

  it('说的是入口带来的 ?c=（当前选中的那份），不是第一份在用的', () => {
    expect(deviceTipSub([a, b], 'b')?.id).toBe('b')
  })

  it('没带 c、c 对不上或那份已过期时退回第一份在用的', () => {
    expect(deviceTipSub([a, b], null)?.id).toBe('a')
    expect(deviceTipSub([a, b], 'nope')?.id).toBe('a')
    expect(deviceTipSub([gone, b], 'x')?.id).toBe('b')
    expect(deviceTipSub([gone], 'x')).toBeUndefined()
  })
})

describe('我的套餐 · 链接暂停（12-08）', () => {
  it('只有长期未用的能自己恢复', () => {
    expect(pausedNote({ paused_by: null })).toBeNull()
    expect(pausedNote({ paused_by: 'system' })?.selfResume).toBe(true)
    expect(pausedNote({ paused_by: 'reseller' })).toMatchObject({ selfResume: false })
    expect(pausedNote({ paused_by: 'admin' })?.text).toContain('客服')
  })
})

describe('我的套餐 · 页签顺序', () => {
  it('按排好的顺序画；顺序里没有的（刚买的）按原来的先后跟在后面', () => {
    const list = ['new2', 'a', 'new1', 'b'].map((id) => ({ id }))
    expect(orderBy(list, ['b', 'gone', 'a']).map((s) => s.id)).toEqual(['b', 'a', 'new2', 'new1'])
  })

  it('挪到第几个，按挪完之后的位置算；挪不动为 null', () => {
    expect(movedTo(['a', 'b', 'c', 'd'], 'a', 2)).toEqual(['b', 'c', 'a', 'd'])
    expect(movedTo(['a', 'b', 'c', 'd'], 'd', 1)).toEqual(['a', 'd', 'b', 'c'])
    expect(movedTo(['a', 'b'], 'a', 0)).toBeNull()
    expect(movedTo(['a', 'b'], 'b', 2)).toBeNull()
    expect(movedTo(['a', 'b'], 'x', 0)).toBeNull()
  })
})
