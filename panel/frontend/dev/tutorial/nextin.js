// 星拓 Nextin iPhone 版教程的脚本：我的套餐里一键添加 → 选线路 → 连接。
// App 不开源，也不能在 orb 里跑，界面照官方文档（wiki.nextinnet.com，1.4 的模拟器截图）和第三方教程的真机截图还原。
// 点「打开」之后 App 会不会再问一次来源，官方文档只说「核对 App 展示的来源再导入」，没有画面，所以这里不画、写在步骤文字里。
// 每一章的 id 要和 src/customer/screens/help/tutorials.ts 里这一篇的步骤一一对应。
import { createScene } from './scene.js'

const scene = createScene()
const { to, text, seekTracks, $, end, chapter, wait, tap, hideFinger, show, hide, publish } = scene

const NODES = [
  ['香港 01', 86],
  ['香港 02', 92],
  ['日本 01', 58],
  ['新加坡 01', 141],
  ['美国 01', 196],
  ['台湾 01', 108],
]
$('#nodes').innerHTML = NODES.map(
  ([name, ms], i) => `<div id="n${i}" class="node" style="top: ${i * 72.5}px"><span class="radio"></span><svg class="tick" id="n${i}-tick"><use href="#i-tick"/></svg>
    <b>${name}</b><small>Vless</small><svg class="spin" id="n${i}-spin"><use href="#i-spin"/></svg><span class="delay" id="n${i}-ms">${ms} ms</span></div>`,
).join('')

// ---------------------------------------------------------------------------
// 起始状态
// ---------------------------------------------------------------------------
for (const id of ['app', 'p-home', 'web-dim', 'ask-dim', 'ask', 'dim', 'privacy', 'vpn', 'power-on', 'place-jp', 'speed', 'st-vpn', 'nodes', 'finger', 'ripple']) to(`#${id}`, { o: 0 }, 0)
for (const id of ['web', 'p-hello', 'place-cn']) to(`#${id}`, { o: 1 }, 0)
NODES.forEach((_, i) => {
  to(`#n${i}-tick`, { o: i === 0 ? 1 : 0, s: 1 }, 0)
  to(`#n${i}-spin`, { o: 0, r: 0 }, 0)
  to(`#n${i}-ms`, { o: 0 }, 0)
})
to('#web', { s: 1 }, 0)
to('#web-sheet', { y: 760 }, 0)
to('#app', { s: 1 }, 0)
to('#p-home', { x: 0 }, 0)
to('#p-nodes', { x: 402 }, 0)
to('#nodes', { y: -14 }, 0)
to('#g-open', { r: -90 }, 0)
to('#power', { s: 1 }, 0)
for (const id of ['ask', 'privacy', 'vpn']) to(`#${id}`, { s: 1.08 }, 0)
to('#finger', { x: 201, y: 920, s: 1 }, 0)
to('#ripple', { x: 0, y: 0, s: 1 }, 0)

const alert = (sel) => to(sel, { o: 1, s: 1 }, scene.t, 220)

// ---------------------------------------------------------------------------
// 1 我的套餐：添加到 App，点星拓的「添加」，Safari 问就点打开
// ---------------------------------------------------------------------------
chapter('import')
wait(1000)
tap('#web-add')
show('#web-dim', 260)
to('#web-sheet', { y: 0 }, scene.t, 380)
wait(1300)
tap('#web-nextin')
wait(120)
show('#ask-dim')
alert('#ask')
wait(900)
tap('#ask-ok')
hide('#ask')
hide('#ask-dim')
hideFinger()
wait(150)
to('#web', { s: 0.86, o: 0 }, scene.t, 300, 'inOut')
wait(220)
to('#app', { s: 1.08 }, scene.t)
to('#app', { s: 1, o: 1 }, scene.t, 300)
wait(1300)
hide('#p-hello', 320)
show('#p-home', 320)
wait(1700)

// ---------------------------------------------------------------------------
// 2 选择节点：展开、测速、选一条
// ---------------------------------------------------------------------------
chapter('node')
tap('#pick')
to('#p-nodes', { x: 0 }, scene.t, 380)
to('#p-home', { x: -120 }, scene.t, 380)
wait(800)
tap('#group > b')
to('#g-open', { r: 0 }, scene.t, 220)
to('#nodes', { o: 1, y: 0 }, scene.t, 260)
wait(800)
tap('#test')
NODES.forEach((_, i) => {
  show(`#n${i}-spin`, 80)
  const done = 700 + [260, 420, 0, 640, 900, 520][i]
  to(`#n${i}-spin`, { r: (done / 1000) * 360 }, scene.t, done, 'linear')
  to(`#n${i}-spin`, { o: 0 }, scene.t + done)
  to(`#n${i}-ms`, { o: 1 }, scene.t + done, 160)
})
wait(2300)
tap('#n2 > b')
to('#n0-tick', { o: 0 }, scene.t, 120)
to('#n2-tick', { s: 0.4 }, scene.t)
to('#n2-tick', { o: 1, s: 1 }, scene.t, 300, 'back')
text('#g-now', '日本 01', scene.t)
text('#pick-now', '日本 01', scene.t)
wait(1100)
tap('#back')
to('#p-nodes', { x: 402 }, scene.t, 360)
to('#p-home', { x: 0 }, scene.t, 360)
wait(700)

// ---------------------------------------------------------------------------
// 3 点中间的圆钮：隐私说明点继续，系统授权点允许
// ---------------------------------------------------------------------------
chapter('start')
tap('#power')
show('#dim')
alert('#privacy')
wait(1500)
tap('#privacy-ok')
hide('#privacy')
// 手指挪开：授权框弹出来时「继续」原来的位置正好是「不允许」
to('#finger', { y: 650 }, scene.t, 300, 'inOut')
wait(300)
alert('#vpn')
wait(1300)
tap('#vpn-ok')
hide('#vpn')
hide('#dim', 220)
hideFinger()
wait(350)
to('#power', { s: 0.96 }, scene.t, 160)
to('#power', { s: 1 }, scene.t + 200, 360, 'back')
to('#power-on', { o: 1 }, scene.t + 200, 420)
text('#power-text', '已连接', scene.t + 300)
to('#st-vpn', { o: 1 }, scene.t + 300, 160)
to('#speed', { o: 1 }, scene.t + 400, 240)
to('#place-cn', { o: 0 }, scene.t + 800, 180)
to('#place-jp', { o: 1 }, scene.t + 980, 180)
const runningAt = scene.t + 400
wait(4400)
const duration = Math.max(end(), scene.t)

const DOWN = [0, 1.8, 5.2, 6.1, 6.4]
function seek(ms) {
  seekTracks(ms)
  // 数字一秒跳一次
  const v = DOWN[Math.max(0, Math.min(DOWN.length - 1, Math.floor((ms - runningAt) / 1000)))]
  $('#dn').textContent = v ? `${v.toFixed(1)} MB/s` : '0 B/s'
  $('#up').textContent = v ? `${Math.round(v * 21)} KB/s` : '0 B/s'
}

publish({ duration, seek, size: { width: 402, height: 874 } })
