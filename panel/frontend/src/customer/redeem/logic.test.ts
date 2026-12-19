import { describe, expect, it } from 'vitest'
import { NETWORK_LOST, normalize, post, RedeemError, shopDestination, shopRequest } from './logic'

describe('redeem logic', () => {
  it('新卡只提交卡密和随机凭证，兑换允许服务端写同源 Cookie', async () => {
    const request = shopRequest('TEST')
    expect(request).toEqual({
      code: 'TEST',
      retry_token: expect.stringMatching(/^[a-f0-9]{64}$/),
    })
    expect(shopRequest('TEST').retry_token).not.toBe(request.retry_token)
    let options: RequestInit | undefined
    await expect(
      post('/v1/redeem', request, async (_, init) => {
        options = init
        return new Response('{')
      }),
    ).rejects.toMatchObject({ message: NETWORK_LOST })
    expect(options).toMatchObject({
      credentials: 'same-origin',
      body: JSON.stringify(request),
    })
  })

  it('只跳同源短地址，否则直接打开平台订阅，复制用的链接不加标记', () => {
    const link = 'https://sub.example.test/p/test'
    expect(shopDestination({ link, import_url: '/import?t=A_bc-2' })).toEqual({
      link,
      href: '/import?t=A_bc-2#redeemed',
    })
    for (const import_url of ['', undefined, '//other.test/import?t=x', '/import?t=x&next=y']) {
      expect(shopDestination({ link, import_url })).toEqual({
        link,
        href: `${link}#redeemed`,
      })
    }
    expect(() => shopDestination({ link: 'javascript:void(0)' })).toThrow(NETWORK_LOST)
  })

  it('断网、5xx 都说再点一次；4xx 原样带服务端的话与字段', async () => {
    await expect(post('/x', {}, () => Promise.reject(new TypeError('net')))).rejects.toMatchObject({ status: 0, message: NETWORK_LOST })
    await expect(post('/x', {}, async () => new Response('bad gateway', { status: 502 }))).rejects.toMatchObject({ status: 502, message: NETWORK_LOST })
    const r = post('/x', {}, async () => new Response(JSON.stringify({ error: { message: '请刷新页面后重新兑换', fields: { retry_token: '格式不对' } } }), { status: 422 }))
    await expect(r).rejects.toBeInstanceOf(RedeemError)
    await expect(r).rejects.toMatchObject({ status: 422, message: '请刷新页面后重新兑换', fields: { retry_token: '格式不对' } })
  })

  it('规整卡密', () => {
    expect(normalize(' pd-7k3m q9xa ')).toBe('PD7K3MQ9XA')
  })
})
