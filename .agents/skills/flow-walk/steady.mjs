#!/usr/bin/env node
// 操作后页面挪没挪（.agents/rules/design-spec.md 第 16 节）：照人的操作用真鼠标点一串，每一步从点下去起逐帧量，
// 报「被点的那个」和「页面上其余东西」的最大位移，可录屏。用户报了跳动、点不准，修完自己用它重放，拿数字和录屏回话。
//
// 用法（仓库根）：
//   node .agents/skills/flow-walk/steady.mjs <admin|customer> <#后面的路径> [选项] -- <步骤>…
// 选项：
//   --real            量真面板（先跑 dev-server 的 ensure-dev-server.sh；端口读 .amp/dev-ports.json，经 /__dev/login 登录）。缺省量假后端
//   --base <地址>     量别的假后端，如改前那个提交的 worktree 里另起的 vite（对照改前改后，见 flow-walk skill）
//   --width 1280  --height 900  --ms 700（每步逐帧量多久）
//   --video <目录>    录屏（webm，带一个跟着鼠标的圆点），路径在最后一行
// 步骤：
//   <角色>=<名字>[#n]   按角色与可见名字点，名字写成 /正则/ 也行，#n 取第 n 个。例：button=新建  tab=/^已过期/  checkbox=/^选择 /#2
//   css=<选择器>[#n]    没有名字的控件按选择器点（勾选框、单选框点它外面那层）
//   wheel=<像素>  key=<键名>  wait=<毫秒>  shot=<png 路径>（截当前这一屏，自己用 view_media 看）
//   selfcheck           往内容顶上塞 30px 再量：先证明这把尺子量得出挪位，报出来应是 30
// 换页：点完地址变了，旧页的元素都换了，逐帧量不到；另比新旧两页的页标题 h1（左缘、上缘）和它所在的内容列（左缘、右缘），
//   哪一条挪了 1px 以上算这一步有问题（xiaobai 12-25 定：换页时左右边缘不动）。例：依次点侧栏
//   'css=nav[aria-label="主导航"] >> text=选购' 'css=nav[aria-label="主导航"] >> text=钱包'
// 浏览器显示滚动条（无头 Chromium 缺省藏起来，量不到长短页之间滚动条占宽的跳动）
// 退出码：被点的元素挪了 1px 以上、或换页时边缘挪了，回 1；其余元素的挪位只列出来（点一下展开一段是允许的，要不要紧自己判）
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from '../../../panel/frontend/node_modules/@playwright/test/index.mjs'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..')
const argv = process.argv.slice(2)
const split = argv.indexOf('--')
const head = split < 0 ? argv : argv.slice(0, split)
const steps = split < 0 ? [] : argv.slice(split + 1)
const opt = (name, fallback) => (head.includes(`--${name}`) ? head[head.indexOf(`--${name}`) + 1] : fallback)
const [app, route] = head.filter((a, i) => !a.startsWith('--') && !head[i - 1]?.match(/^--(width|height|ms|video|base)$/))
if (!['admin', 'customer'].includes(app) || !route || !steps.length) {
  console.error('用法：node .agents/skills/flow-walk/steady.mjs <admin|customer> <路径> [--real | --base 地址] [--width n] [--height n] [--ms n] [--video 目录] -- <步骤>…')
  process.exit(2)
}
const real = head.includes('--real')
const width = +opt('width', 1280)
const height = +opt('height', 900)
const ms = +opt('ms', 700)
const video = opt('video', null)

let base = opt('base', null)
if (base) base = base.replace(/\/$/, '')
else if (real) {
  const ports = JSON.parse(fs.readFileSync(path.join(root, '.amp/dev-ports.json'), 'utf8'))
  base = `http://127.0.0.1:${ports[`${app}_web`]}`
} else base = `http://127.0.0.1:${app === 'customer' ? 5181 : 5182}`

const browser = await chromium.launch({ ignoreDefaultArgs: ['--hide-scrollbars'] })
const context = await browser.newContext({ baseURL: base, viewport: { width, height }, locale: 'zh-CN', ...(video ? { recordVideo: { dir: video, size: { width, height } } } : {}) })
if (video) {
  // 无头浏览器的录屏里没有鼠标：画一个跟着鼠标的圆点（fixed、不占版面、不接事件）
  await context.addInitScript(() => {
    addEventListener('DOMContentLoaded', () => {
      const dot = document.createElement('div')
      dot.style.cssText = 'position:fixed;z-index:2147483647;width:18px;height:18px;margin:-9px 0 0 -9px;border-radius:50%;background:rgba(255,80,0,.55);border:2px solid #fff;pointer-events:none;left:-50px;top:-50px'
      document.documentElement.append(dot)
      addEventListener('mousemove', (e) => { dot.style.left = `${e.clientX}px`; dot.style.top = `${e.clientY}px` }, true)
    })
  })
}
const page = await context.newPage()
if (!(await page.goto('/').then(() => true, () => false))) {
  console.error(`连不上 ${base}：${real ? '先跑 bash .agents/skills/dev-server/ensure-dev-server.sh' : '先跑 amp orb services ensure'}`)
  await browser.close()
  process.exit(2)
}

if (real) await page.goto('/__dev/login?to=/')
else {
  // 假账号是仓库里的夹具值，从 dev/mock-api.ts 读，不在这里再抄一份
  const src = fs.readFileSync(path.join(root, 'panel/frontend/dev/mock-api.ts'), 'utf8')
  const m = new RegExp(`${app}: \\{ email: '([^']+)', password: '([^']+)' \\}`).exec(src)
  if (!m) throw new Error('dev/mock-api.ts 里没找到 MOCK_ACCOUNTS')
  await page.goto('/#/login')
  const ok = await page.evaluate(
    async ([email, password, key]) => {
      const r = await fetch('v1/auth/login', { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ email, password }) })
      if (r.ok) localStorage.setItem(key, '1')
      return r.ok
    },
    [m[1], m[2], `pandora-${app}-session`],
  )
  if (!ok) throw new Error(`假后端登录失败：先跑 amp orb services ensure（${base}）`)
}
await page.goto(`/#${route}`)
await page.reload()

/** 步骤里的目标：角色加名字，或选择器 */
function locate(step) {
  const [, kind, rest] = /^([a-z]+)=(.*)$/s.exec(step) ?? []
  const [, body, nth] = /^(.*?)(?:#(\d+))?$/s.exec(rest ?? '') ?? []
  if (kind === 'css') return page.locator(body).nth((+nth || 1) - 1)
  const re = /^\/(.*)\/$/s.exec(body)
  return page.getByRole(kind, re ? { name: new RegExp(re[1]) } : { name: body, exact: true }).nth((+nth || 1) - 1)
}

/** 在页面里装逐帧记录：视口里看得见的控件、标题、行，各自相对「现在」挪了多少；target 是被点的那个（可以没有） */
const record = (target, duration) =>
  page.evaluate(
    ([el, duration]) => {
      const label = (e) => (e.getAttribute('aria-label') || e.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 24) || e.tagName.toLowerCase()
      const seen = [...document.querySelectorAll('button, a[href], input, select, textarea, [role], h1, h2, h3, tr, li, label')].filter((e) => {
        const r = e.getBoundingClientRect()
        return r.width > 0 && r.height > 0 && r.bottom > 0 && r.top < innerHeight && !e.closest('[data-steady-probe]')
      })
      const watch = el && !seen.includes(el) ? [el, ...seen] : seen
      const at = (e) => { const r = e.getBoundingClientRect(); return r.width || r.height ? [r.left, r.top] : null }
      const from = watch.map(at)
      const max = watch.map(() => 0)
      const state = { done: false, frames: 0 }
      const t0 = performance.now()
      const tick = () => {
        state.frames += 1
        watch.forEach((e, i) => {
          const now = e.isConnected ? at(e) : null
          if (now && from[i]) max[i] = Math.max(max[i], Math.abs(now[0] - from[i][0]), Math.abs(now[1] - from[i][1]))
        })
        if (performance.now() - t0 < duration) requestAnimationFrame(tick)
        else {
          const others = watch.map((e, i) => ({ e, d: Math.round(max[i] * 10) / 10 })).filter((x) => x.e !== el)
          const moved = others.filter((x) => x.d >= 1).sort((a, b) => b.d - a.d)
          Object.assign(state, {
            done: true,
            target: el ? Math.round(max[watch.indexOf(el)] * 10) / 10 : null,
            watched: others.length,
            moved: moved.length,
            worst: moved[0]?.d ?? 0,
            movers: moved.slice(0, 4).map((x) => `${label(x.e)} ${x.d}px`),
          })
        }
      }
      window.__steady = state
      requestAnimationFrame(tick)
    },
    [target, duration],
  )
const result = async () => {
  await page.waitForFunction(() => window.__steady?.done)
  return page.evaluate(() => window.__steady)
}

/** 页面的边缘：地址、看得见的页标题（读屏专用的 1px 标题不算）的左缘与上缘、标题所在内容列（main 的那个子元素）的左右缘 */
const edges = () =>
  page.evaluate(() => {
    const main = document.querySelector('main')
    const h1 = [...(main?.querySelectorAll('h1') ?? [])].find((e) => { const r = e.getBoundingClientRect(); return r.width > 1 && r.height > 1 })
    const col = main && [...main.children].find((c) => (h1 ? c.contains(h1) : true))
    const t = h1?.getBoundingClientRect()
    const c = col?.getBoundingClientRect()
    return { hash: location.hash, title: t ? { text: h1.textContent.trim().slice(0, 12), left: t.left, top: t.top } : null, col: c ? { left: c.left, right: c.right } : null }
  })
/** 新旧两页的边缘差：[名字, 像素]，量不到的那条不比 */
const edgeShift = (a, b) =>
  [
    ['标题左缘', a.title && b.title && b.title.left - a.title.left],
    ['标题上缘', a.title && b.title && b.title.top - a.title.top],
    ['内容列左缘', a.col && b.col && b.col.left - a.col.left],
    ['内容列右缘', a.col && b.col && b.col.right - a.col.right],
  ].filter(([, d]) => typeof d === 'number').map(([name, d]) => [name, Math.round(d * 10) / 10])

let failed = 0
let ready = false
for (const [i, step] of steps.entries()) {
  const [, kind, value] = /^([a-z]+)(?:=(.*))?$/s.exec(step) ?? []
  const n = `步骤 ${i + 1} ${step}`
  if (kind === 'wait') { await page.waitForTimeout(+value); continue }
  if (kind === 'shot') { fs.mkdirSync(path.dirname(path.resolve(value)), { recursive: true }); await page.screenshot({ path: path.resolve(value) }); console.log(`${n}：截了`); continue }
  if (kind === 'wheel') { await page.mouse.move(width / 2, height / 2); await page.mouse.wheel(0, +value); await page.waitForTimeout(500); console.log(`${n}：滚了`); continue }
  if (kind === 'key') { await page.keyboard.press(value); await page.waitForTimeout(300); console.log(`${n}：按了`); continue }
  if (kind === 'selfcheck') {
    if (!ready) { await page.waitForTimeout(2500); ready = true }
    await record(null, ms)
    await page.evaluate(() => {
      const pad = Object.assign(document.createElement('div'), { style: 'height:30px' })
      pad.dataset.steadyProbe = ''
      ;(document.querySelector('main') ?? document.body).prepend(pad)
      setTimeout(() => pad.remove(), 300)
    })
    const r = await result()
    console.log(`${n}：往内容顶上塞了 30px，量到最大 ${r.worst}px（${r.moved}/${r.watched} 个挪了）${r.worst >= 29 ? '，尺子没问题' : '，尺子量不出来，下面的 0 不能信'}`)
    if (r.worst < 29) failed += 1
    await page.waitForTimeout(400)
    continue
  }
  const target = locate(step)
  // 不等 network idle：页面开着实时事件流；等目标出现，第一步多等一会儿让数据到齐
  if (!(await target.waitFor({ state: 'attached', timeout: 10_000 }).then(() => true, () => false))) { console.log(`${n}：页面上没有这个目标，没点 ✗`); failed += 1; continue }
  if (!ready) { await page.waitForTimeout(1500); ready = true }
  const handle = await target.elementHandle()
  // 勾选框、单选框的 input 多半是藏起来的，点和量都用它外面那层
  const hit = await handle.evaluateHandle((e) => (e instanceof HTMLInputElement && /checkbox|radio/.test(e.type) ? (e.closest('label') ?? e.parentElement) : e))
  const box = await hit.asElement().boundingBox()
  if (!box) { console.log(`${n}：目标看不见，没点`); failed += 1; continue }
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2, { steps: video ? 12 : 1 })
  const before = await edges()
  await record(hit, ms)
  // 真鼠标点在量好的位置上：locator.click 会先把元素滚进视野，位移里就混进它的滚动
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2)
  const r = await result()
  if (r.target >= 1) failed += 1
  console.log(`${n}：被点的挪了 ${r.target}px${r.target >= 1 ? ' ✗' : ''}｜其余 ${r.watched} 个里挪了 ${r.moved} 个${r.moved ? `，最大 ${r.worst}px：${r.movers.join('，')}` : ''}（${r.frames} 帧）`)
  const after = await edges()
  if (after.hash !== before.hash) {
    const shift = edgeShift(before, after)
    const bad = shift.filter(([, d]) => Math.abs(d) >= 1)
    if (bad.length || !shift.length) failed += 1
    const from = `${before.hash}${before.title ? `「${before.title.text}」` : ''}`
    const to = `${after.hash}${after.title ? `「${after.title.text}」` : ''}`
    console.log(`  换页 ${from} → ${to}：${shift.length ? shift.map(([name, d]) => `${name} ${d}px`).join('，') : '两页都没量到标题和内容列 ✗'}${bad.length ? ' ✗' : ''}`)
  }
}
console.log(`\n${real ? '真面板' : '假后端'} ${app} #${route} ${width}×${height}：${failed ? `${failed} 步有问题` : '被点的元素每一步都没挪位，换页时边缘没动'}`)
const clip = video ? await page.video().path() : null
await context.close()
if (clip) console.log(`录屏：${clip}`)
await browser.close()
process.exit(failed ? 1 : 0)
