import type { Device } from './clients'

// ---------------------------------------------------------------------------
// App 资料表：一个 App 一条，所有页面（添加到 App、订阅导入页、帮助中心教程）都从这里取。
// 键是页面上显示的名字，后台「客户端下载」填的也按它对上（downloads.ts 的 downloadFor）。
// - code：图标文件名（import/icons/<code>.webp）；能一键添加的（有 link）也是导入统计的代号，
//   与 Go subscription/service/import_stats.go 的 ImportApps、后台 import-stats-model.ts 的 IMPORT_APP_LABEL 由 apps.test.ts 对齐。
// - link：唤起链接，只带原链接与配置名（服务端 client_name）；没有可靠 scheme 的不写，页面上就是「复制」。
// - download：官方下载（2026-12-25 逐条请求核过），只收 App Store、官网、官方 GitHub 发布页的文件，点了就下对应系统的安装包。
//   安卓给通用包：浏览器认不出手机的芯片，分架构的包装错了只会报「解析失败」。FlClash 没有通用包，给 arm64（近几年的手机都是），另给发布页；32 位老手机装不上，CLIENTS 里在它名字下写明、指到下一个通用包的 App。
//   有「最新版」固定地址的用固定地址；其余文件名带版本号，只能写死，升级做法见 deps-upgrade skill 第 7 节。
//   Clash Mi 不用它官网的下载页：那一页会转到一批第三方 GitHub 代理，安装包没法保证没被换过。
// 哪台设备推荐哪几个、什么顺序在 clients.ts 的 CLIENTS；「在 App 里点一次更新」怎么点在 app-update.ts 的 APP_UPDATE。
// ---------------------------------------------------------------------------
type LinkMaker = (url: string, name: string, device: Device | undefined) => string

interface AppInfo {
  code: string
  link?: LinkMaker
  download: Partial<Record<Device, string>>
  /** Mac 版按芯片分两个包时 Intel 的那个（download.mac 给 M 系列）。浏览器认不出 Mac 的芯片，只能让人自己选 */
  intelMac?: string
  /** 官方发布页：默认的包装不上时自己挑 */
  releases?: string
}

const enc = encodeURIComponent
const clash: LinkMaker = (u, n) => `clash://install-config?url=${enc(u)}&name=${enc(n)}`
const store = (id: string) => `https://apps.apple.com/app/id${id}`
const github = (path: string) => `https://github.com/${path}`

const NEXTIN = store('6754002454')
const HIDDIFY = github('hiddify/hiddify-app/releases/latest/download')
const CLASH_MI = github('KaringX/clashmi/releases/download/v1.0.35.3002/clashmi_1.0.35.3002')
const CLASH_VERGE = github('clash-verge-rev/clash-verge-rev/releases/download/v2.6.0/Clash.Verge_2.6.0')
const SING_BOX = github('SagerNet/sing-box/releases/download/v1.14.11')
const FLCLASH = github('concord-net/FlClash/releases/download/v0.9.5')

export const APPS = {
  'Clash Verge': {
    code: 'clash-verge',
    link: clash,
    download: { mac: `${CLASH_VERGE}_aarch64.dmg`, windows: `${CLASH_VERGE}_x64-setup.exe` },
    intelMac: `${CLASH_VERGE}_x64.dmg`,
  },
  'Clash Meta for Android': {
    code: 'clash-meta-android',
    link: clash,
    download: { android: github('MetaCubeX/ClashMetaForAndroid/releases/download/v2.11.39/cmfa-2.11.39-meta-universal-release.apk') },
  },
  'Clash Mi': {
    code: 'clash-mi',
    // iOS 上星拓、Stash 等也登记了 clash://，装了的人点 Clash Mi 会被它们抢走；Clash Mi 另登记了 clashmi://，只有它认
    link: (u, n, d) => (d === 'ios' ? `clashmi://install-config?url=${enc(u)}&name=${enc(n)}` : clash(u, n, d)),
    download: {
      ios: store('6744321968'),
      android: `${CLASH_MI}_android_arm.apk`,
      mac: `${CLASH_MI}_macos_universal.dmg`,
      windows: `${CLASH_MI}_windows_x64.exe`,
    },
  },
  Shadowrocket: {
    code: 'shadowrocket',
    link: (u, n) => `shadowrocket://add/sub://${btoa(u)}?remark=${enc(n)}`,
    download: { ios: store('932747118') },
  },
  Stash: {
    code: 'stash',
    link: (u, n) => `stash://install-config?url=${enc(u)}&name=${enc(n)}`,
    download: { ios: store('1596063349'), mac: 'https://releases.stash.ws/Stash-latest.dmg' },
  },
  '星拓 Nextin': {
    code: 'nextin',
    // nextin.wiki「Deep Link」：只认 url（编码后的 http(s) 链接），没有名字参数，配置名由 App 自己取
    link: (u) => `nextin://install-config?url=${enc(u)}`,
    download: { ios: NEXTIN, mac: NEXTIN },
  },
  Hiddify: {
    code: 'hiddify',
    link: (u, n) => `hiddify://import/${u}#${enc(n)}`,
    download: { android: `${HIDDIFY}/Hiddify-Android-universal.apk`, mac: `${HIDDIFY}/Hiddify-MacOS.dmg`, windows: `${HIDDIFY}/Hiddify-Windows-Setup-x64.exe` },
  },
  'sing-box': {
    code: 'sing-box',
    link: (u, n) => `sing-box://import-remote-profile?url=${enc(u)}#${enc(n)}`,
    download: {
      // 官方文档给的就是这个（sing-box.sagernet.org 的 Apple 客户端页），商店里叫 sing-box MT
      ios: store('6785326793'),
      android: `${SING_BOX}/SFA-1.14.11-universal.apk`,
      mac: `${SING_BOX}/SFM-1.14.11-Universal.pkg`,
      windows: `${SING_BOX}/SFW-1.14.11-x64.exe`,
    },
  },
  'Quantumult X': { code: 'quantumult-x', download: { ios: store('1443988620') } },
  Loon: { code: 'loon', download: { ios: store('1373567447') } },
  v2rayNG: { code: 'v2rayng', download: { android: github('2dust/v2rayNG/releases/download/2.3.15/v2rayNG_2.3.15_universal.apk') } },
  v2rayN: { code: 'v2rayn', download: { windows: github('2dust/v2rayN/releases/latest/download/v2rayN-windows-64.zip') } },
  FlClash: {
    code: 'flclash',
    // FlClash v0.9.5 lib/common/link.dart：clash、clashmeta、flclash 都认，只用 flclash（不和 Clash Meta for Android 抢）；
    // 只读 url，没有名字参数。打开后先弹「添加配置」确认框，点「确定」才添加
    link: (u) => `flclash://install-config?url=${enc(u)}`,
    // 停在 0.9.5（xiaobai 12-25 定）：0.9.6 起换了新内核，社区反馈不稳，没有他点头不升（deps-upgrade skill 第 7 节）。
    // 官方仓库已从 chen08209/FlClash 改名到 concord-net/FlClash；发布页里有 32 位老手机用的 armv7 包
    download: { android: `${FLCLASH}/FlClash-0.9.5-android-arm64.apk` },
    releases: FLCLASH.replace('/download/', '/tag/'),
  },
} as const satisfies Record<string, AppInfo>

export type AppName = keyof typeof APPS

/** 名字查表：后台自己加的 App（不在表里）返回 null */
export const appInfo = (name: string): AppInfo | null => (Object.prototype.hasOwnProperty.call(APPS, name) ? APPS[name as AppName] : null)

/** 唤起链接；null = 这个 App 不支持唤起，页面上给「复制」 */
export const appLink = (name: string, url: string, profileName: string, device?: Device): string | null => appInfo(name)?.link?.(url, profileName, device) ?? null

/** 导入统计里的代号：只有能一键添加的才有（导入页点「导入」时报 open:<代号>） */
export const importCode = (name: string): string | null => {
  const a = appInfo(name)
  return a?.link ? a.code : null
}

/** 这台设备上的官方下载地址 */
export const officialDownload = (device: Device, name: string): string | null => appInfo(name)?.download[device] ?? null

/** Mac 上 Intel 芯片的包 */
export const intelMacUrl = (device: Device, name: string): string | null => (device === 'mac' ? (appInfo(name)?.intelMac ?? null) : null)
