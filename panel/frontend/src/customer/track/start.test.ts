import { describe, expect, it } from 'vitest'
import { accountOf, landingEvent, VISITOR_STORAGE_KEY, visitorId } from './start'

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/

const memStore = (init: Record<string, string> = {}) => {
  const kv = new Map(Object.entries(init))
  return {
    kv,
    getItem: (k: string) => kv.get(k) ?? null,
    setItem: (k: string, v: string) => void kv.set(k, v),
  }
}

/** 只有 getRandomValues 的随机源（老浏览器）：字节按 seed 起递增，结果可预期 */
const bytesOnly = (seed: number) => ({
  getRandomValues: <T extends ArrayBufferView | null>(array: T): T => {
    if (array instanceof Uint8Array) array.forEach((_, i) => (array[i] = (seed + i) & 0xff))
    return array
  },
})

describe('访客号', () => {
  it('第一次生成并存下，之后一直用它', () => {
    const store = memStore()
    const first = visitorId(store, globalThis.crypto)
    expect(first).toMatch(UUID_RE)
    expect(store.kv.get(VISITOR_STORAGE_KEY)).toBe(first)
    expect(visitorId(store, globalThis.crypto)).toBe(first)
  })

  it('存着的不是 uuid 就换一个', () => {
    const store = memStore({ [VISITOR_STORAGE_KEY]: '<script>' })
    const id = visitorId(store, globalThis.crypto)
    expect(id).toMatch(UUID_RE)
    expect(store.kv.get(VISITOR_STORAGE_KEY)).toBe(id)
  })

  it('没有 randomUUID 的浏览器用随机字节拼出 v4', () => {
    const id = visitorId(memStore(), bytesOnly(0xf0))
    expect(id).toMatch(UUID_RE)
    expect(id).toBe('f0f1f2f3-f4f5-46f7-b8f9-fafbfcfdfeff')
  })

  it('存储不可用时照样给一个，只是每次不同', () => {
    const broken = {
      getItem: () => {
        throw new Error('denied')
      },
      setItem: () => {
        throw new Error('denied')
      },
    }
    expect(visitorId(broken, bytesOnly(1))).toMatch(UUID_RE)
    expect(visitorId(null, bytesOnly(1))).not.toBe(visitorId(null, bytesOnly(2)))
  })
})

describe('落地事件', () => {
  it('带上链接里的渠道标记与是否带邀请码，时刻是开机抓下的那一刻', () => {
    expect(landingEvent({ search: '?from=m-recall-0101', at: 5, invite: false })).toEqual({ kind: 'landing', code: 'm-recall-0101', at: 5 })
    expect(landingEvent({ search: '?invite=ABC123&from=N-Renew', at: 5, invite: true })).toEqual({ kind: 'landing', code: 'n-renew', value: 1, at: 5 })
    // 没有 from 时认 utm_source，与注册来源同一个口径
    expect(landingEvent({ search: '?utm_source=tg', at: 5, invite: false })).toEqual({ kind: 'landing', code: 'tg', at: 5 })
  })

  it('什么都没带也记一次落地；标记不合规就不带', () => {
    expect(landingEvent({ search: '', at: 5, invite: false })).toEqual({ kind: 'landing', at: 5 })
    expect(landingEvent({ search: '?from=<script>alert(1)</script>', at: 5, invite: false })).toEqual({ kind: 'landing', at: 5 })
    expect(landingEvent({ search: `?from=${'a'.repeat(33)}`, at: 5, invite: false })).toEqual({ kind: 'landing', at: 5 })
  })
})

describe('令牌是哪个账号的', () => {
  /** 照后端签发的样子拼一枚访问令牌（头.载荷.签名，base64url 不带补位）；签名随便写，这里不验 */
  const jwt = (payload: Record<string, unknown>) => {
    const part = btoa(JSON.stringify(payload)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
    return { token: `h.${part}.s`, part }
  }
  const USER = '0193e1a0-0000-7000-8000-0000000000aa'

  it('读载荷里的 sub；同一个人先后两枚令牌是同一个答案，换了人就不同', () => {
    // 载荷里放几个会编出 - 与 _ 的字符，确认 base64url 的两个替换字符真的走到了
    const first = jwt({ sub: USER, aud: ['public'], sid: 's-1', exp: 1798761600, jti: '???>>>~~~' })
    expect(first.part).toMatch(/[-_]/)
    expect(accountOf(first.token)).toBe(USER)
    expect(accountOf(jwt({ sub: USER, aud: ['public'], sid: 's-1', exp: 1798762500, jti: 'x' }).token)).toBe(USER)
    expect(accountOf(jwt({ sub: '0193e1a0-0000-7000-8000-0000000000bb', sid: 's-2' }).token)).toBe('0193e1a0-0000-7000-8000-0000000000bb')
    expect(accountOf(null)).toBeNull()
  })

  it('读不出账号就拿整枚令牌当答案：换一枚就算换了人，宁可多丢几条', () => {
    for (const token of ['opaque-token', 'a.b.c', `h.${btoa('not json')}.s`, jwt({ sid: 's-1' }).token, jwt({ sub: '' }).token, jwt({ sub: 7 }).token]) {
      expect(accountOf(token), token).toBe(token)
    }
  })
})
