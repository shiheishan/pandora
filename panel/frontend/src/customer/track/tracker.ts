import type { SessionState } from '../../shell/session'
import { MAX_BATCH, type Kind, type WireBatch } from './events'

// 站内行为事件的攒批与发送节奏（不碰浏览器对象，发送与时钟由调用方给，测试里换成假的）。
// 记录是旁路：发不出去、被限速、后台没开记录，都只是少记几条，页面不受任何影响，也不重发。

/** 攒多久发一批。面板前面的 nginx 按 IP 给所有接口共用一个限速桶，很多用户又经同一个节点出口访问：
 *  记录每发一次就占一次额度，所以攒着发，不做到每个事件一个请求 */
export const FLUSH_DELAY_MS = 10_000
/** 这次访问的头一批（落地和打开时看到的那一页）只攒这么久。页面被直接销毁时（内置浏览器被关掉、App 被划掉、崩溃）
 *  浏览器不给任何离开事件，还攒着的就没了：头一批也攒十秒的话，看一眼就走的人连落地都记不下，而一封信带回多少人数的正是落地
 *  （12-25 实测：硬杀浏览器，停 1、4、8 秒的都没落库）。两秒够开机恢复登录、链接登录出结果，这批多半带得上账号；
 *  一次访问至多因此多发一个请求 */
export const FIRST_FLUSH_DELAY_MS = 2_000
/** 开机恢复登录还没结果时最多再等几轮（头一批一轮两秒）：等到了这批事件就带得上账号 */
const MAX_SESSION_WAITS = 2
/** 连续几次发不出去就不再发（断网、接口不通），这次访问到此为止 */
const MAX_FAILURES = 3

/** 一次发送的结果：status 是 HTTP 状态码，recording 是后端回的「记录开着没有」 */
export interface SendResult {
  status: number
  recording?: boolean
}

export interface TrackerDeps {
  now: () => number
  visitor: () => string
  /** 当前的访问令牌，没登录为 null */
  token: () => string | null
  /** 登录着的是哪个账号，没登录为 null。只用来比较「还是不是同一个人」：令牌会定时换新，账号不变 */
  who: () => string | null
  session: () => SessionState
  send: (batch: WireBatch, token: string | null) => Promise<SendResult>
  setTimer: (run: () => void, ms: number) => unknown
  clearTimer: (handle: unknown) => void
}

/** 一个要记的事件；at 缺省是现在（落地是开机那一刻抓的，记录的代码稍后才加载到） */
export interface TrackInput {
  kind: Kind
  code?: string
  plan?: string
  sub?: string
  order?: string
  value?: number
  at?: number
}

export interface Tracker {
  track(event: TrackInput): void
  /** 把攒着的发出去。final 为真表示页面正在收起或关掉：不再等登录状态，立刻发 */
  flush(final: boolean): void
  /** 登录状态或令牌变了（登录、退出、登录失效、换了新令牌）时调：攒着的这批不再是登录着的那个人的就丢掉，见 createTracker 里的说明 */
  sessionChanged(): void
}

export function createTracker(deps: TrackerDeps): Tracker {
  let queue: (TrackInput & { at: number })[] = []
  /** 攒着的这批算在哪个账号头上（who 的值）：里面有他登录着时发生的事件，或者攒着的时候他登录了。null 是还没有主 */
  let owner: string | null = null
  let timer: unknown = null
  /** 这次访问还没发过任何一批（发没发成都算发过：头一批失败了，后面的也不改成两秒一发去追） */
  let first = true
  let stopped = false
  let failures = 0
  let waits = 0

  const disarm = () => {
    if (timer === null) return
    deps.clearTimer(timer)
    timer = null
  }
  const arm = () => {
    if (timer !== null || stopped) return
    timer = deps.setTimer(
      () => {
        timer = null
        flush(false)
      },
      first ? FIRST_FLUSH_DELAY_MS : FLUSH_DELAY_MS,
    )
  }
  const empty = () => {
    queue = []
    owner = null
    disarm()
  }
  const stop = () => {
    stopped = true
    empty()
  }
  const failed = () => {
    failures += 1
    if (failures >= MAX_FAILURES) stop()
  }

  async function deliver(batch: WireBatch): Promise<void> {
    try {
      const res = await deps.send(batch, deps.token())
      // 访问令牌过期或失效（401）：这一批丢掉，不按访客另发。登录着时看的页面一旦记成没登录的行，读数时会归给这个浏览器上
      // 之后最早登录的账号，未必还是他（甲的令牌过期后、页面还没刷新时，另一个标签页登了乙：真浏览器里跑出来过）。
      // 不替页面刷新令牌、不因此登出，也不算发送失败：页面下一次调接口就会换上新令牌，之后的批照常发
      if (res.status === 401) return
      // 被限速：这个 IP 的额度已经紧了，这次访问不再占它
      if (res.status === 429) return stop()
      if (res.status < 200 || res.status >= 300) return failed()
      failures = 0
      // 后台没开记录：这次访问不用再报
      if (res.recording === false) stop()
    } catch {
      failed()
    }
  }

  function flush(final: boolean): void {
    if (stopped || queue.length === 0) return
    // 发出前再核一次主：这批算某个账号的，现在登录着的却不是他（换了人或退出了，而 sessionChanged 没被调到），不发。
    // 有了这一道，「甲攒的事件不搭乙的令牌」不靠调用方把每次登录状态变化都报过来
    if (owner !== null && owner !== deps.who()) return empty()
    if (!final && deps.session() === 'unknown' && waits < MAX_SESSION_WAITS) {
      waits += 1
      disarm()
      arm()
      return
    }
    const now = deps.now()
    const events = queue.map(({ at, ...event }) => ({ ...event, ago: Math.max(0, now - at) }))
    empty()
    first = false
    void deliver({ visitor: deps.visitor(), events })
  }

  return {
    track(event) {
      // 一批的上限是后端定的；十秒里攒不到这么多，真到了就是页面在乱跳，多的不记
      if (stopped || queue.length >= MAX_BATCH) return
      queue.push({ ...event, at: event.at ?? deps.now() })
      if (owner === null && deps.session() === 'signed-in') owner = deps.who()
      arm()
    },
    flush,
    // 一批事件记到谁头上，由发出那一刻带的令牌定。所以攒着的这批一旦有了主，登录着的人不再是他就整批丢掉，
    // 不留到下一批搭别人的令牌、记到别人头上。两种情况：
    // - 退出登录、登录失效：他的令牌已经没了，之后在这个页面登录的可能是另一个人（一台电脑几个人轮流用）；
    // - 没经过退出就换了人：别的标签页登了另一个账号，这一页刷新令牌时换来的是那个账号的。
    // 丢的只是变之前十秒内的几条。同一个人换新令牌（十几分钟一次）不算换人，所以比的是账号、不是令牌。
    // 反过来不用管：登录前攒的几条跟着登录后的第一批记到账号上，同一次页面加载里输口令的就是这个人；
    // 从登录那一刻起它们算他的，他十秒内又退出或换了人就一起丢。
    sessionChanged() {
      if (deps.session() !== 'signed-in') {
        if (owner !== null) empty()
        return
      }
      if (queue.length === 0) return
      const now = deps.who()
      if (owner === null) owner = now
      else if (owner !== now) empty()
    },
  }
}
