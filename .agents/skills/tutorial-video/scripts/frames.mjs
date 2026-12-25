#!/usr/bin/env node
// 教程还原页抽帧：录整段要一两分钟，先抽几个时刻拼成一张图看。画面由时间决定，和录出来的一样。
//
// 用法（仓库根）：
//   node .agents/skills/tutorial-video/scripts/frames.mjs <代号> <输出.png> <毫秒,…|every:毫秒> [列数，缺省 4]
//   node .agents/skills/tutorial-video/scripts/frames.mjs <代号> hash every:500 >/tmp/before.txt
// 第一行打印总时长、各章起点与画面尺寸。hash 逐帧打印 sha1：改了三篇共用的 scene.js、timeline.js、base.css，
// 前后各跑一遍 diff，没差的那篇不用重录。
import crypto from 'node:crypto'
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import http from 'node:http'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from '../../../../panel/frontend/node_modules/@playwright/test/index.mjs'

const [name, out, when, cols = '4'] = process.argv.slice(2)
if (!name || !out || !when) {
  console.error('用法：frames.mjs <代号> <输出.png|hash> <毫秒,…|every:毫秒> [列数]')
  process.exit(2)
}
const dir = fileURLToPath(new URL('../../../../panel/frontend/dev/tutorial/', import.meta.url))
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.webp': 'image/webp' }
const server = http.createServer((req, res) => {
  const file = path.join(dir, new URL(req.url, 'http://x').pathname)
  if (!fs.existsSync(file)) {
    if (!file.endsWith('favicon.ico')) console.error(`404 ${req.url}`)
    return res.writeHead(404).end()
  }
  res.writeHead(200, { 'content-type': types[path.extname(file)] ?? 'application/octet-stream' }).end(fs.readFileSync(file))
})
await new Promise((ok) => server.listen(0, '127.0.0.1', ok))
const browser = await chromium.launch()
const page = await browser.newPage({ deviceScaleFactor: 2, locale: 'zh-CN' })
page.on('pageerror', (e) => console.error(`页面报错：${e.message}`))
await page.goto(`http://127.0.0.1:${server.address().port}/${name}.html`)
await page.waitForFunction(() => window.tutorial, null, { timeout: 10000 })
const { duration, chapters, size } = await page.evaluate(() => ({ duration: window.tutorial.duration, chapters: window.tutorial.chapters, size: window.tutorial.size }))
console.log(JSON.stringify({ duration, size, chapters }))
await page.setViewportSize(size)
await page.evaluate(() => document.fonts.ready)

const step = when.startsWith('every:') ? Number(when.slice(6)) : 0
const times = step ? Array.from({ length: Math.ceil(duration / step) }, (_, i) => i * step) : when.split(',').map(Number)
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'frames-'))
const files = []
for (const t of times) {
  await page.evaluate((at) => window.tutorial.seek(at), t)
  const shot = await page.screenshot()
  if (out === 'hash') console.log(t, crypto.createHash('sha1').update(shot).digest('hex'))
  else {
    const file = path.join(tmp, `${t}.png`)
    fs.writeFileSync(file, shot)
    files.push('-label', `${t}`, file)
  }
}
if (out !== 'hash') execFileSync('montage', ['-pointsize', '36', ...files, '-geometry', '+8+8', '-tile', `${cols}x`, '-background', '#bbb', '-depth', '8', out])
fs.rmSync(tmp, { recursive: true })
await browser.close()
server.close()
