// 录教程视频：npm run tutorial:record -- flclash
// 打开同目录的 <名字>.html，按 30 帧逐帧 seek、截图、交给 ffmpeg 编成 H.264，连同封面、画面尺寸和各步起点写进
// src/customer/screens/help/videos/。画面只由时间决定，同一份源码每次录出来一样。要 ffmpeg 和
// playwright 的 chromium（orb 里都有；第一次用先 npx playwright install chromium）。
import { spawn } from 'node:child_process'
import { mkdirSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { chromium } from '@playwright/test'
import { createServer } from 'vite'

const FPS = 30

interface Scene {
  /** 画面尺寸：手机竖着，电脑横着 */
  size: { width: number; height: number }
  duration: number
  chapters: { id: string; start: number }[]
  seek: (ms: number) => void
}
declare global {
  interface Window {
    tutorial: Scene
  }
}

const name = process.argv[2]
if (!name) throw new Error('用法：npm run tutorial:record -- <名字>，如 flclash')
const out = fileURLToPath(new URL('../../src/customer/screens/help/videos/', import.meta.url))
mkdirSync(out, { recursive: true })

const server = await createServer({ configFile: false, root: fileURLToPath(new URL('.', import.meta.url)), server: { port: 0, hmr: false }, logLevel: 'error' })
await server.listen()
const browser = await chromium.launch()
const page = await browser.newPage({ deviceScaleFactor: 2, locale: 'zh-CN' })
await page.goto(`${server.resolvedUrls!.local[0]}${name}.html`, { waitUntil: 'networkidle' })
await page.waitForFunction(() => 'tutorial' in window)
const scene = await page.evaluate(() => ({ size: window.tutorial.size, duration: window.tutorial.duration, chapters: window.tutorial.chapters }))
await page.setViewportSize(scene.size)

/** 跑一个 ffmpeg，stdin 留给调用方写 */
function ffmpeg(args: string[]) {
  const p = spawn('ffmpeg', ['-v', 'error', '-y', ...args], { stdio: ['pipe', 'inherit', 'inherit'] })
  const done = new Promise<void>((ok, fail) => {
    p.on('error', fail)
    p.on('exit', (code) => (code === 0 ? ok() : fail(new Error(`ffmpeg 退出码 ${code}`))))
  })
  return { stdin: p.stdin, done }
}
const frame = async (ms: number) => {
  await page.evaluate((at) => window.tutorial.seek(at), ms)
  return page.screenshot({ type: 'jpeg', quality: 96 })
}

// 看教程的人多半还没连上代理，体积要小：关键帧最多隔 5 秒，另在每一步的起点强制一个，点哪步就能立刻跳到。
// faststart 把索引放到文件头，边下边播
const keyframes = scene.chapters.map((c) => c.start / 1000).join(',')
const video = ffmpeg(['-f', 'image2pipe', '-c:v', 'mjpeg', '-r', String(FPS), '-i', '-', '-vf', 'scale=out_color_matrix=bt709:out_range=tv,format=yuv420p', '-c:v', 'libx264', '-preset', 'veryslow', '-tune', 'animation', '-crf', '30', '-g', String(FPS * 5), '-force_key_frames', keyframes, '-colorspace', 'bt709', '-color_primaries', 'bt709', '-color_trc', 'bt709', '-movflags', '+faststart', `${out}${name}.mp4`])
const frames = Math.ceil((scene.duration / 1000) * FPS)
for (let i = 0; i < frames; i++) {
  if (!video.stdin.write(await frame((i * 1000) / FPS))) await new Promise((ok) => video.stdin.once('drain', ok))
  if (i % 300 === 0) console.log(`${i} / ${frames} 帧`)
}
video.stdin.end()
await video.done

// 封面取第一帧：还没播时看到的就是用户打开 App 的第一眼
const poster = ffmpeg(['-f', 'mjpeg', '-i', '-', '-c:v', 'libwebp', '-quality', '80', `${out}${name}.webp`])
poster.stdin.end(await frame(0))
await poster.done

// 起点往后取到关键帧那一帧里（两位小数）：早一点点，浏览器就要从上一个关键帧解码
const onFrame = (ms: number) => Math.ceil((Math.ceil((ms * FPS) / 1000) / FPS) * 100) / 100
const steps = Object.fromEntries(scene.chapters.map((c) => [c.id, onFrame(c.start)]))
writeFileSync(`${out}${name}.json`, `${JSON.stringify({ ...scene.size, duration: frames / FPS, steps }, null, 2)}\n`)
await browser.close()
await server.close()
console.log(`写好 ${out}${name}.{mp4,webp,json}`)
