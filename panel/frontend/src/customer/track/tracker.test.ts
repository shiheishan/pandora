import { describe, expect, it } from 'vitest'
import type { SessionState } from '../../shell/session'
import { MAX_BATCH, type WireBatch } from './events'
import { createTracker, FIRST_FLUSH_DELAY_MS, FLUSH_DELAY_MS, type SendResult } from './tracker'

const VISITOR = '0193e1a0-0000-7000-8000-0000000000aa'

/** 假时钟、假定时器、假发送：tick 推进时间并跑到点的定时器，settle 等发送的回调跑完。
 *  账号取令牌里 # 前面那一段：'甲#1' 与 '甲#2' 是同一个人先后两枚令牌，'乙#1' 是另一个人 */
function harness(over: { session?: SessionState; token?: string | null; reply?: (n: number, token: string | null) => SendResult | Error } = {}) {
  let now = 1_000_000
  let timers: { at: number; run: () => void; id: number }[] = []
  let nextId = 1
  const sent: { batch: WireBatch; token: string | null }[] = []
  const state = { session: over.session ?? ('signed-in' as SessionState), token: over.token === undefined ? 'tok' : over.token }
  const tracker = createTracker({
    now: () => now,
    visitor: () => VISITOR,
    token: () => state.token,
    who: () => state.token?.split('#')[0] ?? null,
    session: () => state.session,
    send: (batch, token) => {
      sent.push({ batch, token })
      const r = over.reply?.(sent.length, token) ?? { status: 200, recording: true }
      return r instanceof Error ? Promise.reject(r) : Promise.resolve(r)
    },
    setTimer: (run, ms) => {
      const id = nextId++
      timers.push({ at: now + ms, run, id })
      return id
    },
    clearTimer: (id) => {
      timers = timers.filter((t) => t.id !== id)
    },
  })
  const tick = (ms: number) => {
    now += ms
    const due = timers.filter((t) => t.at <= now)
    timers = timers.filter((t) => t.at > now)
    due.forEach((t) => t.run())
  }
  const settle = async () => {
    for (let i = 0; i < 5; i++) await Promise.resolve()
  }
  return { tracker, sent, state, tick, settle, pending: () => timers.length }
}

describe('行为事件的攒批与发送', () => {
  it('这次访问的头一批两秒就发，之后的攒十秒；ago 是事件发生到发出隔了多久', async () => {
    // 没登录、带着信里的标记打开首页，看一眼就走：落地和首页是头一批，不等十秒
    const h = harness({ session: 'signed-out', token: null })
    h.tracker.track({ kind: 'landing', code: 'm-recall-0101', at: 1_000_000 - 300 })
    h.tracker.track({ kind: 'page_view', code: 'home' })
    h.tick(FIRST_FLUSH_DELAY_MS - 1)
    expect(h.sent).toHaveLength(0)
    h.tick(1)
    await h.settle()
    expect(h.sent).toEqual([
      {
        token: null,
        batch: {
          visitor: VISITOR,
          events: [
            { kind: 'landing', code: 'm-recall-0101', ago: FIRST_FLUSH_DELAY_MS + 300 },
            { kind: 'page_view', code: 'home', ago: FIRST_FLUSH_DELAY_MS },
          ],
        },
      },
    ])
    // 发完没有攒着的，也没有空转的定时器
    expect(h.pending()).toBe(0)
    h.tracker.flush(true)
    expect(h.sent).toHaveLength(1)

    // 头一批发过以后，后面的照旧攒满十秒（从那一批的第一个事件算起），不是两秒一发
    h.tracker.track({ kind: 'page_view', code: 'login' })
    h.tick(4000)
    h.tracker.track({ kind: 'page_view', code: 'register' })
    h.tick(FLUSH_DELAY_MS - 4000 - 1)
    expect(h.sent).toHaveLength(1)
    h.tick(1)
    await h.settle()
    expect(h.sent[1]!.batch.events).toEqual([
      { kind: 'page_view', code: 'login', ago: FLUSH_DELAY_MS },
      { kind: 'page_view', code: 'register', ago: FLUSH_DELAY_MS - 4000 },
    ])
  })

  it('页面收起时立刻把攒着的发出去，之后回来接着记', async () => {
    const h = harness()
    h.tracker.track({ kind: 'page_view', code: 'plans' })
    h.tracker.flush(true)
    await h.settle()
    expect(h.sent).toHaveLength(1)
    expect(h.pending()).toBe(0)
    // 收起时发的那一次就是头一批：回来以后的攒满十秒
    h.tracker.track({ kind: 'page_view', code: 'subs' })
    h.tick(FIRST_FLUSH_DELAY_MS)
    expect(h.sent).toHaveLength(1)
    h.tick(FLUSH_DELAY_MS - FIRST_FLUSH_DELAY_MS)
    expect(h.sent).toHaveLength(2)
  })

  it('开机恢复登录还没结果时先等，等到了带上令牌；页面要关了不等', async () => {
    const h = harness({ session: 'unknown', token: null })
    h.tracker.track({ kind: 'landing' })
    h.tick(FIRST_FLUSH_DELAY_MS)
    expect(h.sent).toHaveLength(0)
    h.state.session = 'signed-in'
    h.state.token = 'tok'
    h.tick(FIRST_FLUSH_DELAY_MS)
    await h.settle()
    expect(h.sent.map((s) => s.token)).toEqual(['tok'])

    const slow = harness({ session: 'unknown', token: null })
    slow.tracker.track({ kind: 'landing' })
    slow.tracker.flush(true)
    expect(slow.sent.map((s) => s.token)).toEqual([null])

    // 一直恢复不出来也不会永远等：再等两轮照发（头一批一轮两秒，最晚第六秒）
    const stuck = harness({ session: 'unknown', token: null })
    stuck.tracker.track({ kind: 'landing' })
    stuck.tick(FIRST_FLUSH_DELAY_MS)
    stuck.tick(FIRST_FLUSH_DELAY_MS)
    expect(stuck.sent).toHaveLength(0)
    stuck.tick(FIRST_FLUSH_DELAY_MS)
    expect(stuck.sent).toHaveLength(1)
  })

  it('退出登录后，登录着时攒的事件不再发，更不会搭上下一个登录的人的令牌', async () => {
    // 一台电脑两个人轮流用：甲打开页面（落地是头一批，两秒后已经发了），看了订单页，十秒内退出，乙接着登录
    const h = harness({ token: '甲#1' })
    h.tracker.track({ kind: 'landing' })
    h.tick(FIRST_FLUSH_DELAY_MS)
    h.tracker.track({ kind: 'page_view', code: 'orders' })
    h.tick(3000)
    h.state.session = 'signed-out'
    h.state.token = null
    h.tracker.sessionChanged()
    h.tracker.track({ kind: 'page_view', code: 'login' })
    h.tick(3000)
    h.state.session = 'signed-in'
    h.state.token = '乙#1'
    h.tracker.sessionChanged()
    h.tracker.track({ kind: 'page_view', code: 'subs' })
    h.tick(FLUSH_DELAY_MS)
    await h.settle()
    // 乙登录前看的登录页跟着他登录后的第一批发（同一次页面加载里输口令的就是他）；甲的订单页不在里面
    expect(h.sent.map((s) => [s.token, s.batch.events.map((e) => e.code ?? e.kind)])).toEqual([
      ['甲#1', ['landing']],
      ['乙#1', ['login', 'subs']],
    ])

    // 退出后没人再登录：甲攒着的那条到点也不按访客发，定时器不空转
    const alone = harness({ token: '甲#1' })
    alone.tracker.track({ kind: 'page_view', code: 'orders' })
    alone.state.session = 'signed-out'
    alone.state.token = null
    alone.tracker.sessionChanged()
    expect(alone.pending()).toBe(0)
    alone.tick(FLUSH_DELAY_MS)
    alone.tracker.flush(true)
    expect(alone.sent).toHaveLength(0)

    // 登录状态变了但还登录着（比如别处触发的通知）：攒着的照发
    const same = harness({ token: '甲#1' })
    same.tracker.track({ kind: 'page_view', code: 'orders' })
    same.tracker.sessionChanged()
    same.tick(FLUSH_DELAY_MS)
    expect(same.sent.map((s) => s.token)).toEqual(['甲#1'])

    // 开机恢复出甲的登录（落地是恢复出来之前记的），甲随即退出、乙登录：落地从恢复出登录起就算甲的，不搭乙的令牌
    const boot = harness({ session: 'unknown', token: null })
    boot.tracker.track({ kind: 'landing', code: 'n-expired' })
    boot.state.session = 'signed-in'
    boot.state.token = '甲#1'
    boot.tracker.sessionChanged()
    boot.state.session = 'signed-out'
    boot.state.token = null
    boot.tracker.sessionChanged()
    boot.state.session = 'signed-in'
    boot.state.token = '乙#1'
    boot.tracker.sessionChanged()
    boot.tick(FLUSH_DELAY_MS)
    boot.tracker.flush(true)
    expect(boot.sent).toHaveLength(0)
  })

  it('没经过退出就换了账号，之前攒的不搭新令牌；同一个人换了新令牌照发', async () => {
    // 别的标签页用登录链接登了乙，这一页还拿着甲的令牌；等它刷新令牌，换来的是乙的，中间没有「退出」这一步
    const h = harness({ token: '甲#1' })
    h.tracker.track({ kind: 'page_view', code: 'orders', order: '0193e1a0-0000-7000-8000-0000000000bb' })
    h.state.token = '乙#1'
    h.tracker.sessionChanged()
    // 通知到的那一刻就丢，不拖到发的时候：乙紧接着看的页面是新的一批，不跟着甲的一起丢
    expect(h.pending()).toBe(0)
    h.tracker.track({ kind: 'page_view', code: 'subs' })
    h.tick(FLUSH_DELAY_MS)
    await h.settle()
    expect(h.sent.map((s) => [s.token, s.batch.events.map((e) => e.code)])).toEqual([['乙#1', ['subs']]])

    // 访问令牌每十几分钟换一枚，人没换：攒着的不能丢（隔了很久回来点续费的那一下正好赶上换令牌）
    const same = harness({ token: '甲#1' })
    same.tracker.track({ kind: 'page_view', code: 'checkout.renew' })
    same.state.token = '甲#2'
    same.tracker.sessionChanged()
    same.tick(FLUSH_DELAY_MS)
    await same.settle()
    expect(same.sent.map((s) => [s.token, s.batch.events.map((e) => e.code)])).toEqual([['甲#2', ['checkout.renew']]])

    // 登录前攒的几条在登录那一刻归了甲；随后不经退出换成乙，同样不搭乙的令牌
    const early = harness({ session: 'signed-out', token: null })
    early.tracker.track({ kind: 'landing', code: 'n-expired' })
    early.state.session = 'signed-in'
    early.state.token = '甲#1'
    early.tracker.sessionChanged()
    early.state.token = '乙#1'
    early.tracker.sessionChanged()
    early.tick(FLUSH_DELAY_MS)
    expect(early.sent).toHaveLength(0)
  })

  it('换了账号却没有人通知：发出前自己再核一次，照样不搭新令牌', async () => {
    // 不靠调用方每次都来报「登录状态变了」：攒着的这批有主，到发的时候登录着的不是他，就不发
    const h = harness({ token: '甲#1' })
    h.tracker.track({ kind: 'page_view', code: 'orders', order: '0193e1a0-0000-7000-8000-0000000000bb' })
    h.state.token = '乙#1'
    h.tick(FLUSH_DELAY_MS)
    await h.settle()
    expect(h.sent).toHaveLength(0)
    expect(h.pending()).toBe(0)
    // 丢掉以后乙自己的事件照常记在乙头上
    h.tracker.track({ kind: 'page_view', code: 'subs' })
    h.tick(FLUSH_DELAY_MS)
    await h.settle()
    expect(h.sent.map((s) => [s.token, s.batch.events.map((e) => e.code)])).toEqual([['乙#1', ['subs']]])

    // 页面收起时的那一次补发同样要核；令牌没了（退出却没人通知）也算不是他
    const closing = harness({ token: '甲#1' })
    closing.tracker.track({ kind: 'page_view', code: 'wallet' })
    closing.state.session = 'signed-out'
    closing.state.token = null
    closing.tracker.flush(true)
    expect(closing.sent).toHaveLength(0)

    // 同一个人换了新令牌、没人通知：照发
    const same = harness({ token: '甲#1' })
    same.tracker.track({ kind: 'page_view', code: 'checkout.renew' })
    same.state.token = '甲#2'
    same.tick(FLUSH_DELAY_MS)
    await same.settle()
    expect(same.sent.map((s) => [s.token, s.batch.events.map((e) => e.code)])).toEqual([['甲#2', ['checkout.renew']]])
  })

  it('没登录时攒的事件，退出登录的通知不会把它们丢掉', async () => {
    // 没登录的访客看了登录页，登录状态的通知来了（比如恢复登录没成）：照旧按访客发
    const h = harness({ session: 'unknown', token: null })
    h.tracker.track({ kind: 'landing', code: 'm-recall-0101' })
    h.state.session = 'signed-out'
    h.tracker.sessionChanged()
    h.tracker.track({ kind: 'page_view', code: 'login' })
    h.tick(FLUSH_DELAY_MS)
    await h.settle()
    expect(h.sent.map((s) => [s.token, s.batch.events.map((e) => e.kind)])).toEqual([[null, ['landing', 'page_view']]])
  })

  it('后台没开记录：收到以后这次访问不再发', async () => {
    const h = harness({ reply: () => ({ status: 200, recording: false }) })
    h.tracker.track({ kind: 'landing' })
    h.tick(FLUSH_DELAY_MS)
    await h.settle()
    h.tracker.track({ kind: 'page_view', code: 'subs' })
    h.tick(FLUSH_DELAY_MS)
    h.tracker.flush(true)
    expect(h.sent).toHaveLength(1)
    expect(h.pending()).toBe(0)
  })

  it('令牌过期（401）：这一批丢掉，不按访客另发；不算失败，页面换上新令牌后照常发', async () => {
    // 登录着时看的页面按访客另发，会变成没登录的行，读数时归给这个浏览器上之后最早登录的账号，未必还是他
    const h = harness({ token: '甲#1', reply: (_n, token) => (token === '甲#1' ? { status: 401 } : { status: 200, recording: true }) })
    for (let i = 0; i < 4; i++) {
      h.tracker.track({ kind: 'page_view', code: 'orders' })
      h.tick(FLUSH_DELAY_MS)
      await h.settle()
    }
    // 四批都只带着过期的令牌发了一次：没有不带令牌的重发，连续四次 401 也没让这次访问停下
    expect(h.sent.map((s) => s.token)).toEqual(['甲#1', '甲#1', '甲#1', '甲#1'])
    // 页面刷新出同一个人的新令牌以后，新的一批照常记在他头上；之前丢掉的不补发
    h.state.token = '甲#2'
    h.tracker.sessionChanged()
    h.tracker.track({ kind: 'page_view', code: 'checkout.renew' })
    h.tick(FLUSH_DELAY_MS)
    await h.settle()
    expect(h.sent).toHaveLength(5)
    expect([h.sent[4]!.token, h.sent[4]!.batch.events.map((e) => e.code)]).toEqual(['甲#2', ['checkout.renew']])
  })

  it('被限速（429）这次访问就停；别的失败丢掉这一批，连续三次才停', async () => {
    const limited = harness({ reply: () => ({ status: 429 }) })
    limited.tracker.track({ kind: 'landing' })
    limited.tick(FLUSH_DELAY_MS)
    await limited.settle()
    limited.tracker.track({ kind: 'page_view', code: 'subs' })
    limited.tick(FLUSH_DELAY_MS)
    expect(limited.sent).toHaveLength(1)

    // 头一批没发出去也算发过：后面的不改成两秒一发去追，照旧攒十秒
    const down = harness({ reply: () => new Error('offline') })
    down.tracker.track({ kind: 'landing' })
    down.tick(FIRST_FLUSH_DELAY_MS)
    await down.settle()
    down.tracker.track({ kind: 'page_view', code: 'subs' })
    down.tick(FIRST_FLUSH_DELAY_MS)
    expect(down.sent).toHaveLength(1)
    down.tick(FLUSH_DELAY_MS - FIRST_FLUSH_DELAY_MS)
    expect(down.sent).toHaveLength(2)

    const flaky = harness({ reply: (n) => (n === 2 ? { status: 200, recording: true } : new Error('offline')) })
    for (let i = 0; i < 6; i++) {
      flaky.tracker.track({ kind: 'page_view', code: 'subs' })
      flaky.tick(FLUSH_DELAY_MS)
      await flaky.settle()
    }
    // 第 1 次失败、第 2 次成功（失败数清零）、第 3–5 次连续失败后停，第 6 次不再发；失败的批不重发
    expect(flaky.sent).toHaveLength(5)
    expect(flaky.sent.every((s) => s.batch.events.length === 1)).toBe(true)
  })

  it('一批不超过后端的上限，多出来的不记', async () => {
    const h = harness()
    for (let i = 0; i < MAX_BATCH + 7; i++) h.tracker.track({ kind: 'page_view', code: 'subs' })
    h.tick(FLUSH_DELAY_MS)
    expect(h.sent[0]!.batch.events).toHaveLength(MAX_BATCH)
  })
})
