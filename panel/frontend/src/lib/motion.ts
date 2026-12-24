// motion（JS 动效）用的时长、曲线与位移。值与 styles/design-tokens.ts 舒适密度的动效令牌相同（motion.test.ts 逐值核对）；
// 单独写一份常量而不直接引 design-tokens.ts：那张表连同全部颜色令牌有好几 KB，页面分包不该为几个数字带上它。
// motion 的时长单位是秒，曲线是四个数的贝塞尔。

/** 时长（秒）：fast 悬停与页签、base 列表增删与状态变化、slow 页面与弹层、exit 退出 */
export const DUR = { fast: 0.14, base: 0.22, slow: 0.3, exit: 0.18 } as const

/** 曲线：out 出现（减速）、in 消失（加速）、standard 状态之间的变化 */
export const EASE = {
  out: [0.22, 1, 0.36, 1],
  in: [0.4, 0, 1, 1],
  standard: [0.2, 0, 0, 1],
} as const satisfies Record<string, readonly [number, number, number, number]>

/** 进场位移（px） */
export const SHIFT = 8

/** 一组元素错峰进场时相邻两个的间隔（秒）；一组的总时长控制在 DUR.slow 左右，超过 6 个不再往后排 */
export const STAGGER = 0.04
