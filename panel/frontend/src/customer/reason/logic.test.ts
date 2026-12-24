import { describe, expect, it } from 'vitest'
import { answerLinks, reasonQuery } from './logic'

describe('没续原因落地页', () => {
  it('只认三种原因，缺令牌或原因不认识不发请求', () => {
    expect(reasonQuery(new URLSearchParams('t=abc&r=switched'))).toEqual({ token: 'abc', reason: 'switched' })
    expect(reasonQuery(new URLSearchParams('t=abc&r=toString'))).toBeNull()
    expect(reasonQuery(new URLSearchParams('r=switched'))).toBeNull()
    expect(reasonQuery(new URLSearchParams('t=abc'))).toBeNull()
  })

  it('答完回到这一份的续费页；只有「连不上」另给求助入口', () => {
    expect(answerLinks({ subscription_id: 's1', reason: 'cant_connect' })).toEqual({ renew: '#/checkout?renew=s1', help: { tickets: '#/tickets', guide: '#/help' } })
    expect(answerLinks({ subscription_id: 's1', reason: 'not_needed' }).help).toBeNull()
  })
})
