import { describe, expect, it } from 'vitest'
import { rowToggle } from './logic'

describe('行内启用开关', () => {
  it('在役是开、已停用是关；草稿与退役没有开关', () => {
    expect(rowToggle({ serving_status: 'active', server_id: 's1' })).toEqual({ on: true, reason: null })
    expect(rowToggle({ serving_status: 'disabled', server_id: 's1' })).toEqual({ on: false, reason: null })
    expect(rowToggle({ serving_status: 'draft', server_id: 's1' })).toBeNull()
    expect(rowToggle({ serving_status: 'retired', server_id: 's1' })).toBeNull()
  })

  it('没绑服务器的停用节点不能启用，说原因；在役的随时能停用', () => {
    expect(rowToggle({ serving_status: 'disabled', server_id: null })?.reason).toContain('绑')
    expect(rowToggle({ serving_status: 'active', server_id: null })?.reason).toBeNull()
  })
})

describe('行末菜单', () => {
  it('三项：详情、复制、身份与操作；没配协议的草稿复制灰着并写原因', async () => {
    const { nodeRowEntries } = await import('./logic')
    expect(nodeRowEntries({ node_type: 'vless' }).map((e) => [e.key, e.reason])).toEqual([
      ['detail', null],
      ['copy', null],
      ['ops', null],
    ])
    expect(nodeRowEntries({ node_type: '' }).find((e) => e.key === 'copy')?.reason).toContain('协议')
  })
})
