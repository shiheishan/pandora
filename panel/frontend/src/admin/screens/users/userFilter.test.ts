import { describe, expect, it } from 'vitest'
import { advBody, advChips, advQuery, filterParam, isYmd, parseAdv, patchAdv, type AdvState } from './userFilter'

const q = (s: string) => new URLSearchParams(s)

describe('parseAdv / advQuery', () => {
  it('reads valid values and drops anything malformed', () => {
    expect(
      parseAdv(q('ev=1&hr=1&hn=1&nl=1&ed=%40Example.TEST&cf=2026-11-01&ct=2026-11-07&im=3&rf=%20inv%20&nt=vip')),
    ).toEqual({ ev: '1', hr: '1', hn: '1', nl: '1', ed: 'example.test', cf: '2026-11-01', ct: '2026-11-07', im: '3', rf: 'inv', nt: 'vip' })
    expect(parseAdv(q('ev=2&hr=yes&nl=0&cf=2026-02-30&ct=11-07&lf=x&im=0&im=-1'))).toEqual({})
    expect(parseAdv(q('im=1000001&ed=&rf=%20&nt=' + 'a'.repeat(201)))).toEqual({})
    expect(parseAdv(q('ed=a%20b.com'))).toEqual({})
    expect(parseAdv(q('im=1000000'))).toEqual({ im: '1000000' })
  })

  it('resolves contradictory combinations typed into the address', () => {
    expect(parseAdv(q('nl=1&lf=2026-01-01&lt=2026-01-02'))).toEqual({ nl: '1' })
    expect(parseAdv(q('hr=0&rf=x'))).toEqual({ hr: '0' })
    expect(parseAdv(q('hn=0&nt=x'))).toEqual({ hn: '0' })
    expect(parseAdv(q('cf=2026-02-01&ct=2026-01-01'))).toEqual({ cf: '2026-02-01' })
    expect(parseAdv(q('lf=2026-02-01&lt=2026-01-01'))).toEqual({ lf: '2026-02-01' })
    // 不矛盾的组合原样保留
    expect(parseAdv(q('hr=1&rf=x&hn=1&nt=y&cf=2026-01-01&ct=2026-01-01'))).toEqual({ hr: '1', rf: 'x', hn: '1', nt: 'y', cf: '2026-01-01', ct: '2026-01-01' })
  })

  it('writes back only what is set', () => {
    const out = advQuery({ ev: '1', nt: 'x' })
    expect(out.ev).toBe('1')
    expect(out.nt).toBe('x')
    expect(out.ed).toBeUndefined()
    expect(Object.keys(out)).toHaveLength(12)
  })

  it('round-trips through the query string', () => {
    const adv: AdvState = { ev: '0', cf: '2026-01-02', lf: '2026-03-04', lt: '2026-03-05', hr: '1', rf: 'a b', im: '2' }
    const sp = new URLSearchParams()
    for (const [k, v] of Object.entries(advQuery(adv))) if (v) sp.set(k, v)
    expect(parseAdv(sp)).toEqual(adv)
  })
})

describe('isYmd', () => {
  it('rejects impossible days', () => {
    expect(isYmd('2026-02-28')).toBe(true)
    expect(isYmd('2028-02-29')).toBe(true)
    expect(isYmd('2026-02-29')).toBe(false)
    expect(isYmd('2026-13-01')).toBe(false)
    expect(isYmd('2026-1-1')).toBe(false)
  })
})

describe('patchAdv', () => {
  it('sets, replaces and clears keys', () => {
    expect(patchAdv({ ev: '1' }, { ed: 'a.test' })).toEqual({ ev: '1', ed: 'a.test' })
    expect(patchAdv({ ev: '1' }, { ev: '0' })).toEqual({ ev: '0' })
    expect(patchAdv({ ev: '1', ed: 'a.test' }, { ev: undefined })).toEqual({ ed: 'a.test' })
    expect(patchAdv({ ev: '1' }, { ev: '' })).toEqual({})
  })

  it('never-logged-in and login dates exclude each other', () => {
    expect(patchAdv({ lf: '2026-01-01', lt: '2026-01-02' }, { nl: '1' })).toEqual({ nl: '1' })
    expect(patchAdv({ nl: '1' }, { lf: '2026-01-01' })).toEqual({ lf: '2026-01-01' })
    expect(patchAdv({ nl: '1' }, { lt: '2026-01-01' })).toEqual({ lt: '2026-01-01' })
  })

  it('"no referrer" / "no note" drop their content, and content drops "no ..."', () => {
    expect(patchAdv({ rf: 'x' }, { hr: '0' })).toEqual({ hr: '0' })
    expect(patchAdv({ hr: '0' }, { rf: 'x' })).toEqual({ rf: 'x' })
    expect(patchAdv({ hr: '1' }, { rf: 'x' })).toEqual({ hr: '1', rf: 'x' })
    expect(patchAdv({ nt: 'x' }, { hn: '0' })).toEqual({ hn: '0' })
    expect(patchAdv({ hn: '0' }, { nt: 'x' })).toEqual({ nt: 'x' })
  })

  it('keeps date ranges ordered by pulling the other end along', () => {
    expect(patchAdv({ cf: '2026-01-01', ct: '2026-01-10' }, { cf: '2026-02-01' })).toEqual({ cf: '2026-02-01', ct: '2026-02-01' })
    expect(patchAdv({ cf: '2026-01-05', ct: '2026-01-10' }, { ct: '2026-01-02' })).toEqual({ cf: '2026-01-02', ct: '2026-01-02' })
    expect(patchAdv({ lf: '2026-01-01' }, { lt: '2026-01-01' })).toEqual({ lf: '2026-01-01', lt: '2026-01-01' })
    expect(patchAdv({}, { cf: '2026-05-05' })).toEqual({ cf: '2026-05-05' })
  })
})

describe('advChips', () => {
  it('is empty without conditions', () => {
    expect(advChips({})).toEqual([])
  })

  it('makes one chip per condition and a date range counts once', () => {
    const chips = advChips({ ev: '0', cf: '2026-11-01', ct: '2026-11-07', nl: '1', hr: '1', rf: 'a', im: '3', hn: '0' })
    expect(chips.map((c) => c.label)).toEqual([
      '邮箱未验证',
      '注册 2026-11-01 ~ 2026-11-07',
      '从没登录过',
      '有邀请人',
      '邀请人含「a」',
      '邀请人数 ≥ 3',
      '没有备注',
    ])
    expect(chips[1]!.keys).toEqual(['cf', 'ct'])
  })

  it('writes open and single-day ranges plainly', () => {
    expect(advChips({ cf: '2026-11-01' })[0]!.label).toBe('注册 2026-11-01 起')
    expect(advChips({ lt: '2026-11-07' })[0]!.label).toBe('最近登录 2026-11-07 前')
    expect(advChips({ cf: '2026-11-03', ct: '2026-11-03' })[0]!.label).toBe('注册 2026-11-03')
  })
})

describe('advBody / filterParam', () => {
  it('maps every key to the backend field', () => {
    const body = advBody({ ev: '1', ed: 'a.test', nl: '1', hr: '0', rf: 'x', im: '4', hn: '1', nt: 'vip' })
    expect(body).toEqual({
      email_verified: true,
      email_domain: 'a.test',
      never_logged_in: true,
      has_referrer: false,
      referrer: 'x',
      invitees_min: 4,
      has_note: true,
      note: 'vip',
    })
  })

  it('turns inclusive end dates into the next local midnight', () => {
    const body = advBody({ cf: '2026-11-01', ct: '2026-11-07', lf: '2026-10-01', lt: '2026-10-31' })
    expect(body.created_from).toBe(new Date(2026, 10, 1).toISOString())
    expect(body.created_to).toBe(new Date(2026, 10, 8).toISOString())
    expect(body.last_login_from).toBe(new Date(2026, 9, 1).toISOString())
    // 10 月 31 日含当天，右端是 11 月 1 日零点
    expect(body.last_login_to).toBe(new Date(2026, 10, 1).toISOString())
    expect(new Date(body.created_to!).getTime() - new Date(body.created_from!).getTime()).toBeGreaterThanOrEqual(7 * 23 * 3600_000)
  })

  it('omits the param when nothing is set', () => {
    expect(filterParam({})).toBeUndefined()
    expect(filterParam({ q: 'a', email_verified: false })).toBe('{"q":"a","email_verified":false}')
  })
})
