// Clash Verge Rev 教程的脚本：我的套餐里一键添加 → 自动导入 → 选线路 → 打开系统代理。
// 界面照 v2.6.0 真 App（官方 Linux 包）走一遍的截图还原，标题栏照 Windows。点「添加」后 App 不弹确认框，
// 在「首 页」导入并提示「导入订阅成功」，约 3 秒内自己跳到「订 阅」页；原来一份都没有时自动选中，有别的时要自己点新卡片（它的 scheme.rs）。
// 每一章的 id 要和 src/customer/screens/help/tutorials.ts 里这一篇的步骤一一对应。
import { createScene } from './scene.js'

const scene = createScene()
const { to, cls, text, seekTracks, $, end, chapter, wait, tap, show, hide, centerOf, publish } = scene

const NAV = [
  ['home', '首 页'],
  ['wifi', '代 理'],
  ['dns', '订 阅'],
  ['globe', '连 接'],
  ['fork', '规 则'],
  ['lines', '日 志'],
  ['lock', '测 试'],
  ['gear', '设 置'],
]
$('#navs').innerHTML = NAV.map(([icon, name], i) => `<div id="nav-${icon}" class="nav" style="top: ${72 + i * 54.5}px"><svg><use href="#i-${icon}"/></svg><span>${name}</span></div>`).join('')
const NODES = [
  ['香港 01', 86],
  ['香港 02', 92],
  ['日本 01', 58],
  ['新加坡 01', 141],
  ['美国 01', 196],
  ['台湾 01', 108],
]
$('#nodes').innerHTML = NODES.map(
  ([name, ms], i) => `<div id="n${i}" class="node" style="left: ${13 + (i % 2) * 369}px; top: ${Math.floor(i / 2) * 64}px">
    <span class="pick" id="n${i}-pick"></span><b>${name}</b><em>Vless</em>
    <span class="dots" id="n${i}-dots"><i></i><i style="opacity: 0.35"></i><i></i></span><span class="delay" id="n${i}-ms">${ms}</span></div>`,
).join('')

// ---------------------------------------------------------------------------
// 起始状态
// ---------------------------------------------------------------------------
for (const id of ['app', 'p-prof', 'p-prox', 'prof-card', 'sub-has', 'now-has', 'now-tile', 'notice', 'tip', 'nodes', 'web-dim', 'web-sheet', 'ask', 'sys-dot', 'sys-on', 'sys-tint', 'ripple']) to(`#${id}`, { o: 0 }, 0)
for (const id of ['web', 'p-home', 'sub-none', 'now-none', 'sys-off', 'finger']) to(`#${id}`, { o: 1 }, 0)
NODES.forEach((_, i) => {
  to(`#n${i}-pick`, { o: i === 0 ? 1 : 0 }, 0)
  to(`#n${i}-dots`, { o: 0 }, 0)
  to(`#n${i}-ms`, { o: 0 }, 0)
})
to('#web', { s: 1 }, 0)
to('#web-sheet', { s: 0.96 }, 0)
to('#ask', { y: -14 }, 0)
to('#app', { s: 1 }, 0)
to('#prof-rest', { y: 126 }, 0)
to('#notice', { x: 40 }, 0)
to('#g2', { y: 0 }, 0)
to('#nodes', { y: -10 }, 0)
to('#g1-open', { r: 0 }, 0)
to('#sys-switch', { '--on': 0 }, 0)
to('#finger', { x: 690, y: 330, s: 1 }, 0)
to('#ripple', { x: 0, y: 0, s: 1 }, 0)
cls('#nav-home', 'on', 0)

let page = 'home'
let nav = 'home'
/** 换页：真 App 是一下子换掉的 */
function go(name, item) {
  hide(`#p-${page}`, 0)
  show(`#p-${name}`, 0)
  cls(`#nav-${nav}`, 'on', scene.t, false)
  cls(`#nav-${item}`, 'on', scene.t)
  page = name
  nav = item
}

// ---------------------------------------------------------------------------
// 1 我的套餐：添加到 App，点 Clash Verge 的「添加」，浏览器问就点打开
// ---------------------------------------------------------------------------
chapter('import')
wait(1000)
tap('#web-add')
show('#web-dim', 200)
to('#web-sheet', { o: 1, s: 1 }, scene.t, 220)
wait(1200)
tap('#web-verge')
wait(150)
to('#ask', { o: 1, y: 0 }, scene.t, 200)
wait(1000)
tap('#ask-ok')
hide('#ask')
wait(250)

// ---------------------------------------------------------------------------
// 2 App 先在首页导入好、弹提示，过一会儿自己跳到「订 阅」页
// ---------------------------------------------------------------------------
chapter('confirm')
to('#web', { s: 0.94, o: 0 }, scene.t, 260, 'inOut')
wait(180)
to('#app', { s: 1.03 }, scene.t)
to('#app', { s: 1, o: 1 }, scene.t, 260)
wait(600)
to('#notice', { x: 0, o: 1 }, scene.t, 260)
to('#sub-none', { o: 0 }, scene.t)
to('#sub-has', { o: 1 }, scene.t)
to('#now-none', { o: 0 }, scene.t)
to('#now-has', { o: 1 }, scene.t)
to('#now-tile', { o: 1 }, scene.t)
to('#prof-card', { o: 1 }, scene.t)
to('#prof-rest', { y: 224 }, scene.t)
wait(2600)
go('prof', 'dns')
wait(1400)
to('#notice', { x: 40, o: 0 }, scene.t, 220)
wait(400)

// ---------------------------------------------------------------------------
// 3 代理：展开、测速、选一条
// ---------------------------------------------------------------------------
chapter('node')
tap('#nav-wifi')
go('prox', 'wifi')
wait(600)
tap('#g1-open')
to('#g1-open', { r: 180 }, scene.t, 200)
to('#nodes', { o: 1, y: 0 }, scene.t, 220)
to('#g2', { y: 192 }, scene.t, 220)
wait(700)
$('#tip').style.left = `${Math.round(centerOf('#test').x - 200 - 39)}px`
to('#tip', { o: 1 }, scene.t + 640, 140)
tap('#test')
NODES.forEach((_, i) => {
  show(`#n${i}-dots`, 80)
  const done = 500 + [260, 420, 0, 640, 900, 520][i]
  to(`#n${i}-dots`, { o: 0 }, scene.t + done)
  to(`#n${i}-ms`, { o: 1 }, scene.t + done, 120)
})
wait(2200)
hide('#tip')
tap('#n2')
to('#n0-pick', { o: 0 }, scene.t, 120)
to('#n2-pick', { o: 1 }, scene.t, 120)
text('#g1-now', '日本 01', scene.t)
wait(1300)

// ---------------------------------------------------------------------------
// 4 首页：打开系统代理
// ---------------------------------------------------------------------------
chapter('start')
tap('#nav-home')
go('home', 'home')
wait(900)
tap('#sys-switch')
to('#sys-switch', { '--on': 1 }, scene.t, 180)
text('#sys-tell', '系统代理已启用，您的应用将通过代理访问网络', scene.t + 120)
hide('#sys-off', 120)
show('#sys-on', 120)
show('#sys-tint', 180)
show('#sys-dot', 120)
const runningAt = scene.t + 500
wait(4600)
const duration = Math.max(end(), scene.t)

// ---------------------------------------------------------------------------
// 逐帧算的：左下角网速
// ---------------------------------------------------------------------------
const SPEED = [0, 0.4, 1.8, 3.6, 5.2, 4.7, 6.1, 5.6, 6.4, 6]
const speedAt = (s) => {
  const i = Math.min(SPEED.length - 2, Math.floor(Math.max(0, s) * 2))
  const p = Math.min(1, Math.max(0, s) * 2 - i)
  return SPEED[i] + (SPEED[i + 1] - SPEED[i]) * p
}
function spark(el, sec, peak) {
  const pts = []
  for (let x = 159; x >= 0; x -= 3) pts.push(`${x} ${(43 - (speedAt(sec - (159 - x) / 36) / 6.4) * peak).toFixed(1)}`)
  el.setAttribute('d', `M${pts.join('L')}`)
}

function seek(ms) {
  seekTracks(ms)
  const sec = (ms - runningAt) / 1000
  spark($('#spark-up'), sec, 13)
  spark($('#spark-dn'), sec, 36)
  $('#sys-switch').style.background = Number($('#sys-switch').style.getPropertyValue('--on')) > 0.5 ? 'var(--primary)' : ''
  // 数字一秒跳一次，和真 App 一样
  const tick = Math.floor(sec)
  $('#dn').textContent = tick > 0 ? speedAt(tick).toFixed(2) : '0.00'
  $('#dn-u').textContent = tick > 0 ? 'MB/s' : 'B/s'
  $('#up').textContent = tick > 0 ? (speedAt(tick) * 21).toFixed(1) : '0.00'
  $('#up-u').textContent = tick > 0 ? 'KB/s' : 'B/s'
}

publish({ duration, seek, size: { width: 960, height: 700 } })
