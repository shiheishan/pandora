// 站内行为事件的清单（后端 behavior 模块，POST v1/behavior）。种类与页面代号以 Go 的
// panel/internal/module/behavior/service/events.go 为准，这里同名同值，守卫是 Go 的 TestEventsMatchFrontend。
// 加一种事件或一个页面：两边一起加，规则 .agents/rules/module-behavior.md 的事件表补一行。

/** 事件种类：landing 是打开用户端的那一下（每加载一次页面一个，刷新也算，读数时按人并），page_view 是看了一个页面 */
export const KINDS = ['landing', 'page_view'] as const

export type Kind = (typeof KINDS)[number]

/** 页面代号的全集：登录前的四个，登录后的各页；确认页按操作分成 checkout.* */
export const PAGES = [
  'home',
  'login',
  'register',
  'reason',
  'subs',
  'plans',
  'checkout.new',
  'checkout.plan',
  'checkout.renew',
  'checkout.change',
  'checkout.stack',
  'checkout.reset',
  'checkout.boost',
  'checkout.node',
  'checkout.none',
  'checkout.pay',
  'checkout.done',
  'orders',
  'wallet',
  'referral',
  'reseller',
  'tickets',
  'messages',
  'help',
  'account',
  'me',
] as const

export type PageCode = (typeof PAGES)[number]

/** 报给后端的一个事件，与 Go behavior/handler 的 eventRequest 一致；ago 是事件发生到这次上报隔了多少毫秒 */
export interface WireEvent {
  kind: Kind
  code?: string
  plan?: string
  sub?: string
  order?: string
  value?: number
  ago: number
}

/** 一次上报的请求体，与 Go 的 recordRequest 一致 */
export interface WireBatch {
  visitor: string
  events: WireEvent[]
}

/** 一批最多几个事件，与 Go recordRequest 的 events 上限一致 */
export const MAX_BATCH = 40
