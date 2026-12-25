// FlClash 安卓版教程的脚本：我的套餐里一键添加 → 第一次打开过声明 → 确认添加 → 选线路 → 启动。
// 界面照 v0.9.5 真 App 走一遍的截图与源码还原（下载地址停在这一版；换版本先对着新版改这里，再跑 npm run tutorial:record）。
// 没过声明时点「添加」，链接会留到声明过完才弹确认框（真 App 上试过），所以第一次用也能从一键添加开始。
// 每一章的 id 要和 src/customer/screens/help/tutorials.ts 里这一篇的步骤一一对应。
import { createScene } from './scene.js'

const scene = createScene()
const { to, cls, text, seekTracks, $, end, chapter, wait, tap, hideFinger, show, hide, centerOf, publish } = scene

// ---------------------------------------------------------------------------
// 静态内容：线路卡片与键盘
// ---------------------------------------------------------------------------
const NODES = [
  ['香港 01', 86],
  ['香港 02', 92],
  ['日本 01', 58],
  ['新加坡 01', 141],
  ['美国 01', 196],
  ['台湾 01', 108],
]
$('#nodes').innerHTML = NODES.map(
  ([name, ms], i) => `<div id="n${i}" class="node sq" style="left: ${10 + (i % 2) * 180.5}px; top: ${61 + Math.floor(i / 2) * 94}px">
    <b>${name}</b><small>Vless</small>
    <span class="check" id="n${i}-check"><svg><use href="#i-check"/></svg></span>
    <svg class="bolt" id="n${i}-bolt"><use href="#i-bolt"/></svg><span class="spin" id="n${i}-spin"></span><span class="delay" id="n${i}-ms">${ms} ms</span></div>`,
).join('')
$('#kbd').innerHTML = ['qwertyuiop', 'asdfghjkl', '⇧zxcvbnm⌫']
  .map((r) => `<div>${[...r].map((k) => `<i class="${/[⇧⌫]/.test(k) ? 'w' : ''}">${k}</i>`).join('')}</div>`)
  .concat('<div><i class="w">123</i><i style="width: 190px"></i><i class="w">↵</i></div>')
  .join('')

// ---------------------------------------------------------------------------
// 起始状态
// ---------------------------------------------------------------------------
for (const id of ['app', 'scrim', 'dlg', 'dlg-add', 'ed-copy1', 'ed-copy2', 'ed-paste1', 'restate-val', 'prof-tools', 'prof-card', 'load', 'sys-scrim', 'notif', 'vpn', 'st-key', 'exit-cc', 'dash-prof', 'web-dim', 'web-toast', 'g1-tools', 'g1-down', 't-prox', 'finger', 'ripple']) to(`#${id}`, { o: 0 }, 0)
for (const id of ['web', 'disc', 'empty', 'dash-add', 'exit-flag', 'restate-hint', 'g1-type', 'g1-right']) to(`#${id}`, { o: 1 }, 0)
NODES.forEach((_, i) => {
  to(`#n${i}-check`, { o: i === 0 ? 1 : 0, s: 1 }, 0)
  to(`#n${i}-bolt`, { o: 1 }, 0)
  to(`#n${i}-spin`, { o: 0, r: 0 }, 0)
  to(`#n${i}-ms`, { o: 0 }, 0)
})
to('#p-dash', { x: 0 }, 0)
to('#p-prox', { x: 412 }, 0)
to('#p-prof', { x: 412 }, 0)
to('#dock', { '--n': 3 }, 0)
to('#t-prof', { '--i': 1 }, 0)
to('#t-tool', { '--i': 2 }, 0)
to('#pill', { x: 0 }, 0)
cls('#t-dash', 'on', 0)
to('#disc', { y: 0 }, 0)
to('#dlg', { s: 0.92, y: 0 }, 0)
to('#dlg-add', { s: 0.92 }, 0)
to('#load-bar', { w: 0 }, 0)
to('#org', { x: -15 }, 0)
to('#web-sheet', { y: 728 }, 0)
to('#kbd', { y: 0 }, 0)
to('#web', { x: 0, s: 1 }, 0)
to('#app', { s: 1 }, 0)
to('#g1', { h: 61 }, 0)
to('#g2', { y: 69 }, 0)
to('#prof-card', { y: 14 }, 0)
to('#prof-check', { s: 1 }, 0)
to('#notif', { s: 0.94 }, 0)
to('#vpn', { s: 0.94 }, 0)
to('#finger', { x: 206, y: 940, s: 1 }, 0)
to('#ripple', { x: 0, y: 0, s: 1 }, 0)
to('#start', { '--run': 0 }, 0)

/** 把编辑菜单放到目标上方正中 */
function placeEdit(sel, target, dy = -52) {
  const c = centerOf(target)
  const el = $(sel)
  el.style.left = `${Math.round(c.x - el.offsetWidth / 2)}px`
  el.style.top = `${Math.round(c.y - $(target).getBoundingClientRect().height / 2 + dy)}px`
}

const PAGES = ['dash', 'prox', 'prof']
let page = 'dash'
let tabs = 3
const PILL = { dash: 0, prox: 1, prof: 2 }
/** 换页：横向滑过去 */
function slideTo(name) {
  const dir = PAGES.indexOf(name) > PAGES.indexOf(page) ? 1 : -1
  to(`#p-${name}`, { x: dir * 412 }, scene.t)
  to(`#p-${name}`, { x: 0 }, scene.t, 300)
  to(`#p-${page}`, { x: -dir * 412 }, scene.t, 300)
  cls(`#t-${page}`, 'on', scene.t, false)
  cls(`#t-${name}`, 'on', scene.t)
  to('#pill', { x: 85 * (tabs === 3 && name === 'prof' ? 1 : PILL[name]) }, scene.t, 300)
  page = name
  wait(420)
}
const openTab = (name) => {
  tap(`#t-${name}`)
  slideTo(name)
}

// ---------------------------------------------------------------------------
// 1 我的套餐：添加到 App，点 FlClash 的「添加」
// ---------------------------------------------------------------------------
chapter('import')
wait(1000)
tap('#web-add')
show('#web-dim', 260)
to('#web-sheet', { y: 0 }, scene.t, 380)
wait(1300)
tap('#web-flclash')
show('#web-toast')
hide('#web-dim', 240)
to('#web-sheet', { y: 728 }, scene.t, 280, 'inOut')
wait(900)

// ---------------------------------------------------------------------------
// 2 第一次打开：同意声明，把那段话复制、粘贴一遍
// ---------------------------------------------------------------------------
chapter('agree')
hideFinger()
to('#web', { s: 0.86, o: 0 }, scene.t, 300, 'inOut')
wait(220)
to('#app', { s: 1.08 }, scene.t)
to('#app', { s: 1, o: 1 }, scene.t, 300)
wait(1300)
tap('#agree')
show('#scrim')
to('#dlg', { o: 1, s: 1 }, scene.t, 240)
wait(1300)
tap('#st-word', { hold: 620 })
cls('#st-word', 'sel', scene.t - 200)
placeEdit('#ed-copy1', '#st-word', -50)
show('#ed-copy1')
wait(550)
tap('#ed-all')
hide('#ed-copy1')
cls('#st-rest', 'sel', scene.t)
wait(260)
placeEdit('#ed-copy2', '#statement', -50)
show('#ed-copy2')
wait(400)
tap('#ed-copy')
hide('#ed-copy2')
wait(120)
cls('#st-word', 'sel', scene.t, false)
cls('#st-rest', 'sel', scene.t, false)
wait(250)
tap('#restate-in', { hold: 620, dy: -20 })
cls('#restate-in', 'focus', scene.t)
to('#kbd', { y: -278 }, scene.t, 280)
to('#dlg', { y: -130 }, scene.t, 280)
wait(320)
placeEdit('#ed-paste1', '#restate-in', -30)
show('#ed-paste1')
wait(400)
tap('#ed-paste1')
hide('#ed-paste1')
hide('#restate-hint', 0)
show('#restate-val', 0)
cls('#restate-ok', 'ready', scene.t + 80)
wait(900)
tap('#restate-ok')
hide('#dlg', 180)
hide('#scrim', 180)
to('#kbd', { y: 0 }, scene.t, 240)
to('#disc', { o: 0, y: 24 }, scene.t + 160, 260)
wait(500)

// ---------------------------------------------------------------------------
// 3 过完声明，刚才的链接接着弹出来：确定
// ---------------------------------------------------------------------------
chapter('confirm')
hideFinger()
wait(300)
show('#scrim', 220)
to('#dlg-add', { o: 1, s: 1 }, scene.t, 240)
wait(1700)
tap('#add-ok')
hideFinger()
hide('#scrim', 180)
hide('#dlg-add', 160)
wait(200)
to('#load', { o: 1 }, scene.t)
to('#load-bar', { w: 412 }, scene.t, 1500)
slideTo('prof')
wait(1000)
hide('#load')
to('#empty', { o: 0 }, scene.t, 220)
show('#prof-tools', 240)
to('#prof-card', { o: 1, y: 0 }, scene.t + 120, 320)
to('#prof-check', { s: 0 }, scene.t + 120)
to('#prof-check', { s: 1 }, scene.t + 320, 380, 'back')
// 有了配置，底栏才多出「代理」，启动按钮才能点
to('#dock', { '--n': 4 }, scene.t + 120, 320)
to('#t-prof', { '--i': 2 }, scene.t + 120, 320)
to('#t-tool', { '--i': 3 }, scene.t + 120, 320)
to('#pill', { x: 170 }, scene.t + 120, 320)
to('#t-prox', { o: 1 }, scene.t + 200, 240)
to('#dash-add', { o: 0 }, scene.t)
to('#dash-prof', { o: 1 }, scene.t)
cls('#start', 'off', scene.t, false)
tabs = 4
wait(2100)

// ---------------------------------------------------------------------------
// 4 代理：展开、测速、选一条
// ---------------------------------------------------------------------------
chapter('node')
openTab('prox')
wait(350)
tap('#g1 > b', { dx: 40, dy: 8 })
to('#g1', { h: 353 }, scene.t, 320)
to('#g2', { y: 361 }, scene.t, 320)
hide('#g1-type')
show('#g1-tools', 240)
hide('#g1-right')
show('#g1-down')
wait(700)
tap('#test')
NODES.forEach((_, i) => {
  hide(`#n${i}-bolt`, 80)
  show(`#n${i}-spin`, 80)
  const done = 700 + [260, 420, 0, 640, 900, 520][i]
  to(`#n${i}-spin`, { r: (done / 800) * 360 }, scene.t, done, 'linear')
  to(`#n${i}-spin`, { o: 0 }, scene.t + done)
  to(`#n${i}-ms`, { o: 1 }, scene.t + done, 160)
})
wait(2300)
tap('#n2', { dx: -20 })
to('#n0-check', { o: 0, s: 0.4 }, scene.t, 160)
to('#n2-check', { s: 0.3 }, scene.t)
to('#n2-check', { o: 1, s: 1 }, scene.t, 320, 'back')
text('#g1-now', '日本 01', scene.t)
wait(1300)

// ---------------------------------------------------------------------------
// 5 启动，两个系统授权都放行
// ---------------------------------------------------------------------------
chapter('start')
openTab('dash')
wait(450)
tap('#start')
wait(150)
show('#sys-scrim')
to('#notif', { o: 1, s: 1 }, scene.t, 220)
wait(900)
tap('#notif-ok')
hide('#notif')
wait(260)
to('#vpn', { o: 1, s: 1 }, scene.t, 220)
wait(1300)
tap('#vpn-ok')
hide('#vpn')
hide('#sys-scrim', 220)
hideFinger()
wait(250)
to('#start', { '--run': 1 }, scene.t, 700)
to('#st-key', { o: 1 }, scene.t + 200, 200)
cls('#run-chip', 'on', scene.t + 150)
text('#run-chip', '运行中', scene.t + 150)
to('#org', { x: 0 }, scene.t + 150, 200)
to('#exit-flag', { o: 0 }, scene.t + 700, 200)
to('#exit-cc', { o: 1 }, scene.t + 700, 200)
text('#exit-ip', '198.51.100.24', scene.t + 700)
text('#run-org', 'Example Net', scene.t + 700)
const runningAt = scene.t + 150
wait(4600)
const duration = Math.max(end(), scene.t)

// ---------------------------------------------------------------------------
// 逐帧算的形状：启动按钮从圆变成花边、背后的光、网速曲线
// ---------------------------------------------------------------------------
/** lobes 瓣的花边圆，正上方是一瓣的尖；amp 为 0 就是圆 */
function cookie(cx, cy, radius, lobes, amp, turn = 0) {
  let d = ''
  for (let i = 0; i <= 180; i++) {
    const a = (i / 180) * 2 * Math.PI
    const r = radius * (1 - amp + amp * Math.cos(lobes * a))
    const at = a + turn - Math.PI / 2
    d += `${i ? 'L' : 'M'}${(cx + r * Math.cos(at)).toFixed(2)} ${(cy + r * Math.sin(at)).toFixed(2)}`
  }
  return `${d}Z`
}
$('#empty-shape').setAttribute('d', cookie(0, 0, 56, 12, 0.03))
/** 两个颜色之间第 p 处 */
const mix = (a, b, p) => `rgb(${a.map((v, i) => Math.round(v + (b[i] - v) * p)).join(' ')})`
const SPEED = [0, 0.4, 1.8, 3.6, 5.2, 4.7, 6.1, 5.6, 6.4]
const speedAt = (s) => {
  const i = Math.min(SPEED.length - 2, Math.floor(Math.max(0, s) * 2))
  const p = Math.min(1, Math.max(0, s) * 2 - i)
  return SPEED[i] + (SPEED[i + 1] - SPEED[i]) * p
}
function spark(el, sec, peak) {
  if (sec <= 0) return el.setAttribute('d', '')
  const pts = []
  for (let x = 165; x >= 0; x -= 5) {
    const s = sec - (165 - x) / 40
    if (s < 0) break
    pts.push(`${x} ${(38 - (speedAt(s) / 6.4) * peak).toFixed(1)}`)
  }
  el.setAttribute('d', `M${pts.join('L')}`)
}

function seek(ms) {
  seekTracks(ms)
  const run = Number($('#start').style.getPropertyValue('--run') || 0)
  $('#start-shape').setAttribute('d', cookie(0, 0, 44 - run, 9, 0.047 * run))
  $('#start-play').style.opacity = String(run > 0.5 ? 0 : 1)
  $('#start-pause').style.opacity = String(run > 0.5 ? 1 : 0)
  $('#glow-path').setAttribute('d', cookie(320, 53, 117 + 14 * run, 12, 0.04))
  $('#glow-path').setAttribute('fill', mix([239, 237, 240], [227, 235, 250], run))

  const sec = (ms - runningAt) / 1000
  const [up, dn] = document.querySelectorAll('.spark')
  spark(up, sec, 12)
  spark(dn, sec, 21)
  // 数字半秒跳一次，和真 App 一样不逐帧滚
  const tick = Math.max(0, Math.floor(sec * 2) / 2)
  if (tick > 0) {
    $('#run-time').textContent = `00:00:0${Math.floor(sec)}`
    $('#dn').textContent = speedAt(tick).toFixed(1)
    $('#dn-u').textContent = 'MB/s'
    $('#dn-t').textContent = `累计 ${(tick * 3.1).toFixed(1)} MB`
    $('#up').textContent = (speedAt(tick) * 21).toFixed(0)
    $('#up-u').textContent = 'KB/s'
    $('#up-t').textContent = `累计 ${(tick * 64).toFixed(0)} KB`
  } else {
    $('#run-time').textContent = '—'
    for (const id of ['dn', 'up']) {
      $(`#${id}`).textContent = '0'
      $(`#${id}-u`).textContent = 'B/s'
      $(`#${id}-t`).textContent = '累计 0 B'
    }
  }
}

publish({ duration, seek, size: { width: 412, height: 892 } })
