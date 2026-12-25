/** 菜单与触发按钮之间的缝（同 Menu.module.css 的 6px）加离可视边缘留的 8px */
const GAP = 6 + 8

export interface MenuPlacement {
  side: 'bottom' | 'top'
  /** 两边都放不下时给的高度上限，菜单在这个高度里自己滚动；放得下时为 undefined */
  maxHeight?: number
}

/**
 * 决定菜单向下还是向上弹：优先 prefer 那一边；放不下而另一边放得下就翻过去；
 * 两边都放不下时放在空间大的一边，并把高度限制在那一边的空间里（菜单内滚动，页面不用滚）。
 * trigger 是触发按钮的矩形，area 是能看见的区域（视口与会裁切的祖先的交集），height 是菜单自然高度。
 */
export function menuPlacement(
  trigger: { top: number; bottom: number },
  area: { top: number; bottom: number },
  height: number,
  prefer: 'bottom' | 'top',
): MenuPlacement {
  const below = area.bottom - trigger.bottom - GAP
  const above = trigger.top - area.top - GAP
  const room = { bottom: below, top: above }
  const other = prefer === 'bottom' ? 'top' : 'bottom'
  if (height <= room[prefer]) return { side: prefer }
  if (height <= room[other]) return { side: other }
  const side = room[other] > room[prefer] ? other : prefer
  // 极端矮的窗口也至少留三四项的高度，宁可超出一点也不缩成一条缝
  return { side, maxHeight: Math.max(room[side], 120) }
}

/** 离视口左右边缘留的空 */
const EDGE = 8

/**
 * 决定菜单和按钮哪一边对齐：end 是右边对齐、往左展开，start 相反。照 prefer 放会伸出视口、换一边放得下才换；
 * 两边都放不下时照 prefer（不来回翻）。trigger 是触发按钮的矩形，width 是菜单宽度，viewport 是视口宽度。
 */
export function menuAlign(trigger: { left: number; right: number }, width: number, viewport: number, prefer: 'start' | 'end'): 'start' | 'end' {
  const fits = { end: trigger.right - width >= EDGE, start: trigger.left + width <= viewport - EDGE }
  const other = prefer === 'end' ? 'start' : 'end'
  return !fits[prefer] && fits[other] ? other : prefer
}

/**
 * 按视口定位的浮层（浮起来的菜单、下拉列表）在外面滚动时要不要收：只看触发按钮真挪了没有。
 * 滚动事件比滚动本身晚一帧，页面刚滚完就点开时，那条迟到的事件到的时候按钮已经在打开时的位置上，不该把刚打开的浮层关掉；
 * 别处的滚动（旁边另一个列表自己在滚）也不让按钮挪位。from 是打开时量的矩形。
 */
export function anchorMoved(from: { top: number; left: number }, anchor: Element | null): boolean {
  if (!anchor) return true
  const now = anchor.getBoundingClientRect()
  return Math.abs(now.top - from.top) >= 1 || Math.abs(now.left - from.left) >= 1
}

/** 能看见菜单的区域：视口，再与每个会裁切内容的祖先（overflow 不是 visible）取交集 */
export function visibleArea(el: Element): { top: number; bottom: number } {
  let top = 0
  let bottom = window.innerHeight
  for (let node = el.parentElement; node && node !== document.body; node = node.parentElement) {
    const style = getComputedStyle(node)
    if (style.overflowY === 'visible' && style.overflowX === 'visible') continue
    const rect = node.getBoundingClientRect()
    top = Math.max(top, rect.top)
    bottom = Math.min(bottom, rect.bottom)
  }
  return { top, bottom }
}
