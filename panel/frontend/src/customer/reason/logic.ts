import { z } from 'zod'

// 过期召回邮件里「没续原因」那三个链接落到这里：#/reason?t=<签名令牌>&r=<原因>。不用登录，打开就记下（服务端只记一次，先点的为准）。

export const REASON_PATH = '/reason'

export type ChurnReason = 'cant_connect' | 'not_needed' | 'switched'

const REASONS: Readonly<Record<ChurnReason, string>> = {
  cant_connect: '连不上',
  not_needed: '暂时用不着',
  switched: '换了别家',
}

export const reasonLabel = (r: ChurnReason) => REASONS[r]

/** 地址里的令牌与原因；缺一个或原因不认识时为 null（不发请求，直接提示链接不完整） */
export function reasonQuery(query: URLSearchParams): { token: string; reason: ChurnReason } | null {
  const token = query.get('t') ?? ''
  const reason = query.get('r') ?? ''
  // 不用 in：原型上的键（toString 等）也算 in；不用 Object.hasOwn：老内核没有
  if (!token || !Object.prototype.hasOwnProperty.call(REASONS, reason)) return null
  return { token, reason: reason as ChurnReason }
}

export const churnAnswerSchema = z.object({
  subscription_id: z.string(),
  reason: z.enum(['cant_connect', 'not_needed', 'switched']),
  recorded: z.boolean(),
})
export type ChurnAnswer = z.output<typeof churnAnswerSchema>

/** 答完给的入口：回到这一份的续费页；选「连不上」的另给工单与帮助中心（都要登录，没登录先登录再回来） */
export function answerLinks(a: Pick<ChurnAnswer, 'subscription_id' | 'reason'>): { renew: string; help: { tickets: string; guide: string } | null } {
  return {
    renew: `#/checkout?renew=${encodeURIComponent(a.subscription_id)}`,
    help: a.reason === 'cant_connect' ? { tickets: '#/tickets', guide: '#/help' } : null,
  }
}
