// 教程视频的时间线：画面是时间的纯函数，seek(t) 摆出第 t 毫秒的样子，录制脚本（record.ts）据此逐帧截图，
// 不靠真实时钟，录出来不掉帧、每次都一样。
//
// 数值属性：x、y（px）、s（缩放）、r（角度）、o（透明度，0 时整块隐藏）、w、h（px）、以及 --css 变量；
// 离散变化：cls（加减类名）、text（换文字）。

const EASE = {
  out: (p) => 1 - (1 - p) ** 3,
  inOut: (p) => (p < 0.5 ? 4 * p ** 3 : 1 - (-2 * p + 2) ** 3 / 2),
  back: (p) => 1 + 2.4 * (p - 1) ** 3 + 1.4 * (p - 1) ** 2,
  linear: (p) => p,
}

const $ = (sel) => {
  const el = document.querySelector(sel)
  if (!el) throw new Error(`时间线里的 ${sel} 在画面上找不到`)
  return el
}

export function createTimeline() {
  /** el → 属性 → [{ at, dur, to, ease }]，按时间先后 */
  const tracks = new Map()
  /** el → [{ at, run, undo }]：离散变化，每次 seek 先全部还原再按时间重放 */
  const steps = []
  let end = 0

  const track = (el, prop) => {
    if (!tracks.has(el)) tracks.set(el, new Map())
    const props = tracks.get(el)
    if (!props.has(prop)) props.set(prop, [])
    return props.get(prop)
  }

  const to = (sel, props, at, dur = 0, ease = 'out') => {
    for (const [prop, value] of Object.entries(props)) {
      const keys = track($(sel), prop)
      if (keys.length && keys.at(-1).at > at) throw new Error(`${sel} 的 ${prop} 没有按时间先后写`)
      keys.push({ at, dur, to: value, ease })
    }
    end = Math.max(end, at + dur)
  }

  const cls = (sel, name, at, on = true) => {
    const el = $(sel)
    const had = el.classList.contains(name)
    steps.push({ at, run: () => el.classList.toggle(name, on), undo: () => el.classList.toggle(name, had) })
  }

  const text = (sel, value, at) => {
    const el = $(sel)
    const was = el.textContent
    steps.push({ at, run: () => (el.textContent = value), undo: () => (el.textContent = was) })
  }

  /** 动画没开始时停在第一帧的值：第一个关键帧必须是 dur 0 的起点 */
  const valueAt = (keys, t) => {
    let value = keys[0].to
    for (const k of keys) {
      if (k.at > t) break
      const p = k.dur === 0 ? 1 : Math.min(1, (t - k.at) / k.dur)
      value += (k.to - value) * EASE[k.ease](p)
    }
    return value
  }

  const seek = (t) => {
    for (const s of steps.toReversed()) s.undo()
    for (const s of steps.toSorted((a, b) => a.at - b.at)) if (s.at <= t) s.run()
    for (const [el, props] of tracks) {
      const v = (name, fallback) => (props.has(name) ? valueAt(props.get(name), t) : fallback)
      if (['x', 'y', 's', 'r'].some((p) => props.has(p))) {
        el.style.transform = `translate(${v('x', 0)}px, ${v('y', 0)}px) rotate(${v('r', 0)}deg) scale(${v('s', 1)})`
      }
      if (props.has('o')) {
        const o = Math.max(0, Math.min(1, v('o', 1)))
        el.style.opacity = String(o)
        el.style.visibility = o === 0 ? 'hidden' : ''
      }
      if (props.has('w')) el.style.width = `${v('w', 0)}px`
      if (props.has('h')) el.style.height = `${v('h', 0)}px`
      for (const name of props.keys()) if (name.startsWith('--')) el.style.setProperty(name, String(v(name, 0)))
    }
  }

  return { to, cls, text, seek, $, end: () => end }
}
