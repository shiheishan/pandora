import { browserStorage } from '../../../core/storage'
import type { PaymentMethod } from './catalog'

// ---------------------------------------------------------------------------
// 手机上点「付款」直接去支付宝或微信（xiaobai 12-24 定）：付款面板拿到收银台地址就整页跳过去，不再多点一次。
// 只认用户刚点的那一下：跳走前记号就用掉了，按「返回」退回来、刷新、从别处打开付款页都不会再自动跳，
// 停在付款页（打开按钮、另一台手机扫码、换付款方式都在），不会来回弹。
// 装没装支付宝、收银台页面能不能唤起，浏览器不告诉我们，所以落回靠「退回来就是付款页」，不靠猜。
// ---------------------------------------------------------------------------
let armed: { orderId: string; at: number } | null = null
/** 点完「付款」到付款面板打开最多隔多久；隔久了（报价变了停在中途）就不算刚点的 */
const ARM_MS = 30_000

/** 用户刚点了「付款」：这张单的付款面板打开后可以直接去收银台 */
export function armLaunch(orderId: string): void {
  armed = { orderId, at: Date.now() }
}

/** 取走记号，只给一次；不是这张单的也作废 */
export function takeLaunch(orderId: string): boolean {
  const hit = armed?.orderId === orderId && Date.now() - armed.at < ARM_MS
  armed = null
  return hit
}

const PHONE = /iPhone|iPod|Android.+Mobile/
/** 微信、QQ、微博里打开的网页唤不起支付宝，微信里的网页也走不了普通的微信支付 */
const IN_APP = /MicroMessenger|QQ\/|Weibo/i
const APP_METHODS = new Set(['alipay', 'wxpay', 'wechat'])

/** 直接去收银台的条件：手机、不在别的 App 里、支付宝或微信支付、地址是网页 */
export function canLaunch(ua: string, method: Pick<PaymentMethod, 'method'>, url: string): boolean {
  return PHONE.test(ua) && !IN_APP.test(ua) && APP_METHODS.has(method.method) && /^https?:\/\//i.test(url)
}

// ---------------------------------------------------------------------------
// 记住上次用的付款方式（xiaobai 12-24 定），下次默认选它。只存方式代号（alipay、wxpay），不存走的哪条线路：
// 线路照渠道排的顺序取第一条能付的。没有代号的渠道（BTCPay）存渠道名。存不了就当没记过。
// ---------------------------------------------------------------------------
const LAST_METHOD_KEY = 'pandora-pay-method'

export const methodCode = (m: Pick<PaymentMethod, 'provider' | 'method'>) => m.method || m.provider

export function rememberMethod(m: Pick<PaymentMethod, 'provider' | 'method'>): void {
  try {
    browserStorage()?.setItem(LAST_METHOD_KEY, methodCode(m))
  } catch {
    // 存满或被禁用：下次照缺省选
  }
}

export function lastMethod(): string | null {
  try {
    return browserStorage()?.getItem(LAST_METHOD_KEY) ?? null
  } catch {
    return null
  }
}
