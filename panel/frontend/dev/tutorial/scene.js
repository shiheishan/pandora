// 教程脚本共用的一层：按先后往下写的时钟（scene.t）、分章、点按手势、交给录制脚本的出口。
// 画面上要有 #finger（手指或鼠标箭头）和 #ripple（点下去的一圈）两个元素。
import { createTimeline } from './timeline.js'

export function createScene() {
  const { to, cls, text, seek: seekTracks, $, end } = createTimeline()
  const chapters = []

  const scene = {
    /** 写到第几毫秒 */
    t: 0,
    to,
    cls,
    text,
    seekTracks,
    $,
    end,
    /** 新的一章，id 对应 tutorials.ts 的步骤 */
    chapter: (id) => chapters.push({ id, start: Math.round(scene.t) }),
    wait: (ms) => (scene.t += ms),
    /** 目标此刻的中心（前面的动画都已登记，摆到这一刻再量） */
    centerOf(sel) {
      seekTracks(scene.t + 700)
      const r = $(sel).getBoundingClientRect()
      return { x: r.x + r.width / 2, y: r.y + r.height / 2 }
    },
    /** 移过去点一下；hold 是按住的时长（长按） */
    tap(sel, { hold = 130, dx = 0, dy = 0 } = {}) {
      const c = scene.centerOf(sel)
      const at = { x: c.x + dx, y: c.y + dy }
      to('#finger', { o: 1 }, scene.t, 180)
      to('#finger', at, scene.t, 620, 'inOut')
      scene.wait(720)
      to('#finger', { s: 0.74 }, scene.t, 110)
      to('#ripple', { ...at, s: 0.7 }, scene.t)
      to('#ripple', { o: 0.9 }, scene.t)
      to('#ripple', { s: hold > 400 ? 1.5 : 1.9, o: 0 }, scene.t + 60, Math.max(420, hold))
      scene.wait(110 + hold)
      to('#finger', { s: 1 }, scene.t, 180)
      scene.wait(60)
    },
    hideFinger: () => to('#finger', { o: 0 }, scene.t, 220),
    show: (sel, ms = 180) => to(sel, { o: 1 }, scene.t, ms),
    hide: (sel, ms = 140) => to(sel, { o: 0 }, scene.t, ms),
    /** 录制脚本从 window.tutorial 取总时长、各章起点、画面尺寸，用 seek 摆到某一刻 */
    publish({ duration, seek, size }) {
      seek(0)
      window.tutorial = { duration, chapters, seek, size }
      // 直接在浏览器里打开时循环播，便于调；?t=12000 停在某一刻
      const at = new URLSearchParams(location.search).get('t')
      if (at !== null) seek(Number(at))
      else if (!navigator.webdriver) {
        const t0 = performance.now()
        const loop = () => {
          seek((performance.now() - t0) % duration)
          requestAnimationFrame(loop)
        }
        loop()
      }
    },
  }
  return scene
}
