import { describe, expect, it } from 'vitest'
import { appLink, CLIENTS, type Device } from '../screens/common/clients'
import { downloadUrl } from './downloads'
import { appKey, expiryText, iconKey, linkHost, linkTail, missHint, readData, usageRatio } from './logic'

const allApps = (d: Device) => [...CLIENTS[d].top, ...CLIENTS[d].rest]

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

  it('每个设备的每个 App 都有官方图标和下载地址，安装包和设备对得上', () => {
    const OFFICIAL = ['apps.apple.com', 'github.com', 'releases.stash.ws']
    const PACKAGE: Record<Device, RegExp> = { ios: /^https:\/\/apps\.apple\.com\/app\/id\d+$/, android: /\.apk$/, mac: /\.(dmg|pkg)$|apps\.apple\.com/, windows: /\.(exe|zip)$/ }
    const icons = Object.keys(import.meta.glob('./icons/*.webp'))
    for (const d of ['ios', 'android', 'mac', 'windows'] as const) {
      for (const { name } of allApps(d)) {
        expect(icons, `${name} 的图标`).toContain(`./icons/${iconKey(name)}.webp`)
        const url = downloadUrl(d, name)
        expect(url, `${d} ${name} 的下载地址`).toMatch(PACKAGE[d])
        expect(OFFICIAL).toContain(new URL(url!).hostname)
      }
    }
  })

  it('统计代号与 Go 的 ImportApps 对得上，各设备推荐的第一个都能直接添加', () => {
    const goApps = ['clash-verge', 'clash-meta-android', 'clash-mi', 'shadowrocket', 'stash', 'nextin', 'hiddify', 'sing-box']
    const keys = (['ios', 'android', 'mac', 'windows'] as const).flatMap((d) => allApps(d).map((a) => appKey(a.name)))
    expect([...new Set(keys.filter(Boolean))].sort()).toEqual([...goApps].sort())
    for (const d of ['ios', 'android', 'mac', 'windows'] as const) expect(appLink(allApps(d)[0]!.name, 'https://s.example.test/a/b', 'n', d)).not.toBeNull()
  })

  it('链接只露域名和最后 4 位，令牌不出现', () => {
    const link = 'https://sub.example.test:8443/0123456789ab/AbCdEfGhIjKlMnOpQrSt?flag=clash'
    expect(linkHost(link)).toBe('sub.example.test:8443')
    expect(linkHost(link)).not.toContain('0123456789ab')
    expect(linkTail('https://sub.example.test/0123456789ab/AbCdEfGhIjKlMnOpQrSt')).toBe('QrSt')
    expect(linkTail('https://sub.example.test/0123456789ab/AbCdEfGhIjKlMnOpWxYz?flag=clash')).toBe('WxYz')
  })
})
