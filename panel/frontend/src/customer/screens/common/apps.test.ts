import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import { APPS, appLink, importCode, officialDownload, type AppName } from './apps'
import { CLIENTS, DEVICES, type Device } from './clients'
import { appDownload } from './downloads'

// apps.ts 是 App 资料的唯一一张表：图标文件、各页面的「下载」、导入统计的代号都从它来，这里对齐表外那几处
const listed = (d: Device) => [...CLIENTS[d].top, ...CLIENTS[d].rest].map((a) => a.name)
const goList = (file: string, name: string) => {
  const src = readFileSync(new URL(`../../../../../internal/module/subscription/${file}`, import.meta.url), 'utf8')
  const line = new RegExp(`${name}\\s*=\\s*\\[\\]string\\{([^}]*)\\}`).exec(src)
  expect(line, `${file} 里的 ${name}`).not.toBeNull()
  return [...line![1]!.matchAll(/"([^"]+)"/g)].map((m) => m[1]!)
}

describe('App 资料表', () => {
  it('每个 App 都有官方图标；每台设备推荐的 App 在这台设备上都有官方下载，安装包和设备对得上', () => {
    const icons = Object.keys(import.meta.glob('../../import/icons/*.webp'))
    for (const [name, a] of Object.entries(APPS)) expect(icons, `${name} 的图标`).toContain(`../../import/icons/${a.code}.webp`)
    expect(icons.length, '没有表里不用的图标').toBe(Object.keys(APPS).length)
    const OFFICIAL = ['apps.apple.com', 'github.com', 'releases.stash.ws']
    const PACKAGE: Record<Device, RegExp> = { ios: /^https:\/\/apps\.apple\.com\/app\/id\d+$/, android: /\.apk$/, mac: /\.(dmg|pkg)$|apps\.apple\.com/, windows: /\.(exe|zip)$/ }
    for (const d of DEVICES) {
      for (const name of listed(d)) {
        const url = officialDownload(d, name)
        expect(url, `${d} ${name} 的下载地址`).toMatch(PACKAGE[d])
        expect(OFFICIAL).toContain(new URL(url!).hostname)
      }
    }
  })

  it('能一键添加的 App 的代号就是 Go 导入统计认的那几个；各设备推荐的第一个都能一键添加', () => {
    const codes = Object.keys(APPS).map((n) => importCode(n)).filter(Boolean)
    expect([...codes].sort()).toEqual(goList('service/import_stats.go', 'ImportApps').sort())
    for (const d of DEVICES) expect(appLink(listed(d)[0]!, 'https://s.example.test/a/b', 'n', d), d).not.toBeNull()
    // 只能复制的不进统计
    expect(importCode('Loon')).toBeNull()
  })

  it('下载：后台填了用后台的，没填用官方的，名字不分大小写；表外的 App 只有后台填的', () => {
    const configured = [{ platform: 'android' as const, name: 'hiddify', url: 'https://mirror.example.test/h.apk' }]
    expect(appDownload(configured, 'android', 'Hiddify')).toBe('https://mirror.example.test/h.apk')
    expect(appDownload(configured, 'windows', 'Hiddify')).toBe(officialDownload('windows', 'Hiddify'))
    expect(appDownload([], 'ios', 'Hiddify' satisfies AppName)).toBeNull()
    expect(appDownload([], 'android', '自家打包版')).toBeNull()
  })

  it('Clash Mi 在 iOS 上用自己的 scheme，别的系统用 clash://', () => {
    expect(appLink('Clash Mi', 'https://s.example.test/a', 'n', 'ios')).toMatch(/^clashmi:\/\//)
    expect(appLink('Clash Mi', 'https://s.example.test/a', 'n', 'android')).toMatch(/^clash:\/\//)
  })

  it('FlClash 用自己的 flclash://，只带 url：clash:// 会被 Clash Meta for Android 抢走', () => {
    const url = 'https://s.example.test/a?b=c'
    expect(appLink('FlClash', url, 'n', 'android')).toBe(`flclash://install-config?url=${encodeURIComponent(url)}`)
  })
})
