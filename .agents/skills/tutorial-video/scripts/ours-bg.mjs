#!/usr/bin/env node
// 截教程视频里「我的网站」那一段的底图：「我的套餐」页与「添加到 App」弹层，取自用户端假后端（5181，先 amp orb services ensure）。
// 打印要点的按钮位置，还原页的点按目标照它摆。
//
// 用法（仓库根）：node .agents/skills/tutorial-video/scripts/ours-bg.mjs <android|ios|pc> <输出目录>
// 出 subs.webp（整屏）与 sheet.webp（手机整屏，电脑只裁弹层）。看过没问题再覆盖 dev/tutorial/ 里的
// ours-subs[-ios|-pc].webp、ours-sheet[-ios|-pc].webp（安卓的没有后缀）。
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { chromium } from '../../../../panel/frontend/node_modules/@playwright/test/index.mjs'

const KINDS = {
  android: { size: [412, 808], ua: 'Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Mobile Safari/537.36' },
  ios: { size: [402, 750], ua: 'Mozilla/5.0 (iPhone; CPU iPhone OS 26_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.2 Mobile/15E148 Safari/604.1' },
  pc: { size: [960, 640], ua: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36' },
}
const [kind, out] = process.argv.slice(2)
if (!KINDS[kind] || !out) {
  console.error('用法：ours-bg.mjs <android|ios|pc> <输出目录>')
  process.exit(2)
}
const { size, ua } = KINDS[kind]
const mobile = kind !== 'pc'
fs.mkdirSync(out, { recursive: true })
const webp = (png, name, quality) => execFileSync('convert', ['png:-', '-quality', String(quality), '-define', 'webp:method=6', path.join(out, name)], { input: png })

const browser = await chromium.launch()
const context = await browser.newContext({ viewport: { width: size[0], height: size[1] }, deviceScaleFactor: 2, isMobile: mobile, hasTouch: mobile, locale: 'zh-CN', reducedMotion: 'reduce', userAgent: ua })
await context.addInitScript(() => localStorage.setItem('pandora-theme', 'light'))
const page = await context.newPage()
await page.goto('http://localhost:5181/__mock/login?to=%2Fsubs', { waitUntil: 'commit' })
const open = page.getByText('添加到 App', { exact: true }).first()
await open.waitFor({ timeout: 60000 })
await page.waitForTimeout(2500)
// 待支付与公告提醒（customer/Notices.tsx）会挡住画面
await page.addStyleTag({ content: '[data-notices] { display: none !important }' })
webp(await page.screenshot(), 'subs.webp', 82)
const box = (l) => l.evaluate((e) => { const r = (e.closest('a,button') ?? e).getBoundingClientRect(); return [r.x, r.y, r.width, r.height].map(Math.round) })
console.log('「添加到 App」[x,y,宽,高]', await box(open))
await open.click()
const sheet = page.locator('[data-slot="add-to-app"]').first()
await sheet.waitFor()
await page.waitForTimeout(1500)
// 弹层的外框：从内容往上找第一个有圆角的
const rect = await sheet.evaluate((e) => {
  while (e.parentElement && getComputedStyle(e).borderTopLeftRadius === '0px') e = e.parentElement
  const r = e.getBoundingClientRect()
  return { x: r.x, y: r.y, width: r.width, height: r.height }
})
console.log('弹层', rect)
webp(await page.screenshot(mobile ? {} : { clip: rect }), 'sheet.webp', 85)
// 电脑版两行都是 clash://，按 aria-label（「添加到 <App>」）分
for (const l of await sheet.locator('a', { hasText: /^添加$/ }).all()) console.log('「添加」', await box(l), (await l.getAttribute('aria-label')).replace('添加到 ', ''))
await browser.close()
