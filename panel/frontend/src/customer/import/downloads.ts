import type { Device } from '../screens/common/clients'

// ---------------------------------------------------------------------------
// 导入页每个 App 的官方下载地址（2026-12-25 逐条请求核过）。只收 App Store、官网、官方 GitHub 发布页的文件，点了就下对应系统的安装包。
// 安卓给通用包：浏览器认不出手机的芯片，分架构的包装错了只会报「解析失败」。FlClash 没有通用包，给 arm64（近几年的手机都是），帮助中心教程里另给发布页链接。
// 有「最新版」固定地址的用固定地址；其余文件名带版本号，只能写死，升级做法见 deps-upgrade skill 第 7 节。
// Clash Mi 不用它官网的下载页：那一页会转到一批第三方 GitHub 代理，安装包没法保证没被换过。
// ---------------------------------------------------------------------------
const store = (id: string) => `https://apps.apple.com/app/id${id}`
const github = (path: string) => `https://github.com/${path}`

const NEXTIN = store('6754002454')
const HIDDIFY = github('hiddify/hiddify-app/releases/latest/download')
const CLASH_MI = github('KaringX/clashmi/releases/download/v1.0.35.3002/clashmi_1.0.35.3002')
const CLASH_VERGE = github('clash-verge-rev/clash-verge-rev/releases/download/v2.6.0/Clash.Verge_2.6.0')
const SING_BOX = github('SagerNet/sing-box/releases/download/v1.14.11')

const DOWNLOADS: Readonly<Record<Device, Readonly<Record<string, string>>>> = {
  ios: {
    Shadowrocket: store('932747118'),
    Stash: store('1596063349'),
    'Clash Mi': store('6744321968'),
    '星拓 Nextin': NEXTIN,
    'Quantumult X': store('1443988620'),
    Loon: store('1373567447'),
    // 官方文档给的就是这个（sing-box.sagernet.org 的 Apple 客户端页），商店里叫 sing-box MT
    'sing-box': store('6785326793'),
  },
  android: {
    'Clash Meta for Android': github('MetaCubeX/ClashMetaForAndroid/releases/download/v2.11.39/cmfa-2.11.39-meta-universal-release.apk'),
    Hiddify: `${HIDDIFY}/Hiddify-Android-universal.apk`,
    'Clash Mi': `${CLASH_MI}_android_arm.apk`,
    v2rayNG: github('2dust/v2rayNG/releases/download/2.3.15/v2rayNG_2.3.15_universal.apk'),
    'sing-box': `${SING_BOX}/SFA-1.14.11-universal.apk`,
    // 帮助中心的安卓教程用，导入页不列它
    FlClash: github('chen08209/FlClash/releases/download/v0.9.7/FlClash-0.9.7-android-arm64.apk'),
  },
  mac: {
    'Clash Verge': `${CLASH_VERGE}_aarch64.dmg`,
    'Clash Mi': `${CLASH_MI}_macos_universal.dmg`,
    Hiddify: `${HIDDIFY}/Hiddify-MacOS.dmg`,
    Stash: 'https://releases.stash.ws/Stash-latest.dmg',
    '星拓 Nextin': NEXTIN,
    'sing-box': `${SING_BOX}/SFM-1.14.11-Universal.pkg`,
  },
  windows: {
    'Clash Verge': `${CLASH_VERGE}_x64-setup.exe`,
    'Clash Mi': `${CLASH_MI}_windows_x64.exe`,
    Hiddify: `${HIDDIFY}/Hiddify-Windows-Setup-x64.exe`,
    v2rayN: github('2dust/v2rayN/releases/latest/download/v2rayN-windows-64.zip'),
    'sing-box': `${SING_BOX}/SFW-1.14.11-x64.exe`,
  },
}

export const downloadUrl = (device: Device, app: string): string | null => DOWNLOADS[device][app] ?? null

/** Mac 版按芯片分两个包的 App：主链接给 M 系列，这里是 Intel 的。浏览器认不出 Mac 的芯片，只能让人自己选 */
const INTEL_MAC: Readonly<Record<string, string>> = { 'Clash Verge': `${CLASH_VERGE}_x64.dmg` }

export const intelMacUrl = (device: Device, app: string): string | null => (device === 'mac' ? (INTEL_MAC[app] ?? null) : null)
