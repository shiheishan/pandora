import { describe, expect, it } from 'vitest'
import { expiryText, linkHost, linkTail, missHint, readData, usageRatio } from './logic'

describe('订阅导入页', () => {
  it('读服务端数据：页面上会变成链接的地址只收 http(s)', () => {
    const d = readData({ title: 'x', renew_url: 'javascript:alert(1)', telegram_url: 'https://t.me/g', shortlink_url: 'data:text/html,x', used: -1, total: 'big' })
    expect(d).toMatchObject({ title: 'x', renew_url: '', telegram_url: 'https://t.me/g', shortlink_url: '', used: 0, total: 0, expired: false })
    expect(readData(null).link).toBe('')
  })

  it('用量与到期的说法', () => {
    expect(usageRatio({ used: 150, total: 100 })).toBe(1)
    expect(usageRatio({ used: 5, total: 0 })).toBeNull()
    expect(expiryText({ expire_text: '2027-01-02', pending: false })).toBe('2027-01-02 到期')
    expect(expiryText({ expire_text: '长期有效', pending: false })).toBe('长期有效')
    expect(expiryText({ expire_text: '第一次在 App 里更新后开始计时', pending: true })).toBe('第一次在 App 里更新后开始计时')
  })

  it('没拉起 App：先指到「下载」，也告诉已装的人怎么手动添加；只有 iOS 提「网址无效」', () => {
    expect(missHint('Shadowrocket', 'ios')).toContain('网址无效')
    expect(missHint('Hiddify', 'android')).not.toContain('网址无效')
    for (const hint of [missHint('Shadowrocket', 'ios'), missHint('Hiddify', 'android')]) {
      expect(hint).toContain('「下载」')
      expect(hint).toContain('手动添加')
    }
  })

  it('链接只露域名和最后 4 位，令牌不出现', () => {
    const link = 'https://sub.example.test:8443/0123456789ab/AbCdEfGhIjKlMnOpQrSt?flag=clash'
    expect(linkHost(link)).toBe('sub.example.test:8443')
    expect(linkHost(link)).not.toContain('0123456789ab')
    expect(linkTail('https://sub.example.test/0123456789ab/AbCdEfGhIjKlMnOpQrSt')).toBe('QrSt')
    expect(linkTail('https://sub.example.test/0123456789ab/AbCdEfGhIjKlMnOpWxYz?flag=clash')).toBe('WxYz')
  })
})
