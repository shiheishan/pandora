import { afterEach, describe, expect, it, vi } from 'vitest'
import type { PaymentMethod } from './catalog'
import { armLaunch, canLaunch, rememberMethod, takeLaunch } from './pay-launch'
import { pickMethod } from './PayMethodPicker'

const IPHONE = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1'
const ANDROID = 'Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36'
const QQ_BROWSER = `${ANDROID} MQQBrowser/14.8`
const URL_ = 'https://pay.example.test/submit.php?money=30.00'

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('手机上点付款直接去收银台', () => {
  it('手机浏览器里的支付宝、微信支付可以', () => {
    expect([IPHONE, ANDROID, QQ_BROWSER].map((ua) => canLaunch(ua, { method: 'alipay' }, URL_))).toEqual([true, true, true])
    expect(canLaunch(IPHONE, { method: 'wxpay' }, URL_)).toBe(true)
  })

  it('微信、QQ、微博里不跳，电脑与平板不跳', () => {
    const uas = [`${IPHONE} MicroMessenger/8.0.50`, `${ANDROID} V1_AND_SQ_9.1.0 QQ/9.1.0`, `${IPHONE} Weibo (iPhone17,1__weibo__14.12.0)`, 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Safari/605.1.15', 'Mozilla/5.0 (Linux; Android 15; SM-X910) Chrome/131.0.0.0 Safari/537.36']
    expect(uas.map((ua) => canLaunch(ua, { method: 'alipay' }, URL_))).toEqual(uas.map(() => false))
  })

  it('USDT 与没有方式代号的渠道、不是网页的地址不跳', () => {
    expect(canLaunch(IPHONE, { method: 'usdt.tron' }, URL_)).toBe(false)
    expect(canLaunch(IPHONE, { method: '' }, URL_)).toBe(false)
    expect(canLaunch(IPHONE, { method: 'alipay' }, 'javascript:alert(1)')).toBe(false)
  })

  it('点一次只跳一次；不是这张单、隔太久的不算', () => {
    armLaunch('o1')
    expect([takeLaunch('o1'), takeLaunch('o1')]).toEqual([true, false])
    armLaunch('o1')
    expect([takeLaunch('o2'), takeLaunch('o1')]).toEqual([false, false])
    vi.useFakeTimers()
    armLaunch('o1')
    vi.advanceTimersByTime(31_000)
    expect(takeLaunch('o1')).toBe(false)
  })
})

describe('记住上次用的付款方式', () => {
  const m = (over: Partial<PaymentMethod>): PaymentMethod => ({ provider: 'epay', provider_name: '易支付', method: 'alipay', label: '支付宝', fee_fixed: 0, fee_percent: '0', min_amount: 100, total: 500, ...over })
  const ali = m({})
  const wx = m({ method: 'wxpay', label: '微信支付', min_amount: 300 })
  const wxBackup = m({ provider: 'backup', method: 'wxpay', label: '微信支付' })
  const tron = m({ method: 'usdt.tron', label: 'USDT（TRC20）' })
  const btc = m({ provider: 'btcpay', method: '', label: 'BTCPay' })
  const store = () => {
    const data = new Map<string, string>()
    vi.stubGlobal('window', { localStorage: { getItem: (k: string) => data.get(k) ?? null, setItem: (k: string, v: string) => data.set(k, v) } })
  }

  it('下次默认选它，线路照渠道顺序取；链上与没有代号的也记得', () => {
    store()
    expect(pickMethod([ali, wx, tron], '', 500)).toBe(ali)
    rememberMethod(wxBackup)
    expect(pickMethod([ali, wx, wxBackup], '', 500)).toBe(wx)
    rememberMethod(tron)
    expect(pickMethod([ali, wx, tron], '', 500)).toBe(tron)
    rememberMethod(btc)
    expect(pickMethod([ali, btc], '', 500)).toBe(btc)
  })

  it('这次用不了就落回缺省：金额不够最低额、渠道停了、没有报价', () => {
    store()
    rememberMethod(wx)
    expect(pickMethod([ali, wx], '', 200)).toBe(ali)
    expect(pickMethod([ali, tron], '', 500)).toBe(ali)
    expect(pickMethod([ali, { ...wx, total: undefined }], '', 500)).toBe(ali)
  })

  it('这次明确选过的优先', () => {
    store()
    rememberMethod(wx)
    expect(pickMethod([ali, wx], 'epay:alipay', 500)).toBe(ali)
  })

  it('浏览器不让存时照缺省选，不报错', () => {
    vi.stubGlobal('window', { get localStorage(): Storage { throw new Error('denied') } })
    rememberMethod(wx)
    expect(pickMethod([ali, wx], '', 500)).toBe(ali)
  })
})
