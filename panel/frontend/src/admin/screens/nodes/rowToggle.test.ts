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
