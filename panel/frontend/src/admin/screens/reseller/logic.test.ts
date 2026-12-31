import { describe, expect, it } from 'vitest'
import { ApiError } from '../../../core/api-error'
import { aboveUnified, aboveUnifiedText, approveBody, dayDetail, discountText, levelBp, memberDailyLimit, memberDiscount, memberIncome, memberSold, noteProblem, ownDailyLimitBody, ownDiscountBody, parseFilter, quotaGrantBody, resellerRowEntries, settingsBody, settingsToForm, unifiedFromConflict } from './logic'

describe('分销设置表单', () => {
  it('万分比与百分数互转；折扣说法', () => {
    expect(settingsToForm({ enabled: true, discount_bp: 1250, daily_limit: 200, gift_card_prefix: 'PD', levels: [] })).toEqual({ enabled: true, discount: '12.5', dailyLimit: '200', prefix: 'PD', levels: [] })
    expect(discountText(0)).toBe('不打折')
    expect(discountText(2000)).toBe('打 8 折')
    expect(discountText(1250)).toBe('打 8.75 折')
    expect(discountText(9000)).toBe('打 1 折')
  })

  it('整份请求体：合法时按万分比发', () => {
    expect(settingsBody({ enabled: false, discount: '12.5', dailyLimit: '300', prefix: ' gc9 ', levels: [] })).toEqual({ body: { enabled: false, discount_bp: 1250, daily_limit: 300, gift_card_prefix: 'GC9', levels: [] } })
    expect(settingsBody({ enabled: true, discount: ' 0 ', dailyLimit: '1', prefix: '', levels: [] })).toEqual({ body: { enabled: true, discount_bp: 0, daily_limit: 1, gift_card_prefix: '', levels: [] } })
  })

  it('越界与格式错误标到与后端同名的键，文案同 Go', () => {
    expect(settingsBody({ enabled: true, discount: '90.01', dailyLimit: '2001', prefix: 'PD-1', levels: [] })).toEqual({
      errors: { discount_bp: '折扣要在 0 到 90% 之间', daily_limit: '每天上限要在 1 到 2000 份之间', gift_card_prefix: '卡密前缀最多 8 位，只能是字母和数字' },
    })
    expect(settingsBody({ enabled: true, discount: '1.234', dailyLimit: '1.5', prefix: 'ABCDEFGHI', levels: [] })).toMatchObject({ errors: { discount_bp: expect.any(String), daily_limit: expect.any(String), gift_card_prefix: expect.any(String) } })
    expect(settingsBody({ enabled: true, discount: '', dailyLimit: '', prefix: '', levels: [] })).toMatchObject({ errors: { discount_bp: expect.any(String), daily_limit: expect.any(String) } })
  })

  it('等级表：元与百分数换成分与万分比，回填成编辑框里的原文；一档都没有就发空数组', () => {
    const form = { enabled: true, discount: '20', dailyLimit: '200', prefix: '' }
    expect(settingsBody({ ...form, levels: [{ spend: ' 5000 ', discount: '38' }, { spend: '10000.5', discount: '40' }] })).toEqual({
      body: { enabled: true, discount_bp: 2000, daily_limit: 200, gift_card_prefix: '', levels: [{ spend: 500_000, discount_bp: 3800 }, { spend: 1_000_050, discount_bp: 4000 }] },
    })
    expect(settingsToForm({ enabled: true, discount_bp: 2000, daily_limit: 200, gift_card_prefix: '', levels: [{ spend: 500_000, discount_bp: 3800 }, { spend: 1_000_050, discount_bp: 3850 }] }).levels).toEqual([
      { spend: '5000', discount: '38' },
      { spend: '10000.5', discount: '38.5' },
    ])
    expect(levelBp('38')).toBe(3800)
    expect(levelBp('0')).toBeNull()
    expect(levelBp('90.01')).toBeNull()
    expect(levelBp('')).toBeNull()
  })

  it('等级表的错标到那一档，键与文案同 Go：门槛逐档更高、折扣逐档更优惠、最多 5 档', () => {
    const form = { enabled: true, discount: '20', dailyLimit: '200', prefix: '' }
    expect(settingsBody({ ...form, levels: [{ spend: '5000', discount: '38' }, { spend: '5000', discount: '38' }, { spend: '1000000.01', discount: '90.01' }, { spend: '', discount: '0' }] })).toEqual({
      errors: {
        'levels.1.spend': '门槛要比上一档高',
        'levels.1.discount_bp': '折扣要比上一档更优惠',
        'levels.2.spend': '门槛要在 0.01 到 1000000 元之间',
        'levels.2.discount_bp': '折扣要在 0.01% 到 90% 之间',
        'levels.3.spend': '门槛要在 0.01 到 1000000 元之间',
        'levels.3.discount_bp': '折扣要在 0.01% 到 90% 之间',
      },
    })
    // 上一档填错时不拿它比（只报上一档自己的错）
    expect(settingsBody({ ...form, levels: [{ spend: 'x', discount: '38' }, { spend: '100', discount: '40' }] })).toEqual({ errors: { 'levels.0.spend': '门槛要在 0.01 到 1000000 元之间' } })
    const six = Array.from({ length: 6 }, (_, i) => ({ spend: String((i + 1) * 1000), discount: String(30 + i) }))
    expect(settingsBody({ ...form, levels: six })).toEqual({ errors: { levels: '最多 5 档' } })
  })

  it('备注选填、最多 200 字', () => {
    expect(noteProblem('字'.repeat(201))).toBe('备注最多 200 个字')
  })

  it('地址筛选只认登记的值', () => {
    expect(parseFilter('active', ['active', 'suspended'] as const)).toBe('active')
    expect(parseFilter('x', ['active'] as const)).toBe('')
    expect(parseFilter(null, ['active'] as const)).toBe('')
  })
})

describe('专属折扣', () => {
  it('留空改回统一，百分数按万分比发；范围 0–90%，比统一更优惠也能发（页面另行确认）', () => {
    expect(ownDiscountBody('  ')).toEqual({ body: { discount_bp: null } })
    expect(ownDiscountBody('20')).toEqual({ body: { discount_bp: 2000 } })
    expect(ownDiscountBody('12.5')).toEqual({ body: { discount_bp: 1250 } })
    expect(ownDiscountBody('30')).toEqual({ body: { discount_bp: 3000 } })
    expect(ownDiscountBody('90.01')).toEqual({ error: '折扣要在 0 到 90% 之间' })
    expect(ownDiscountBody('七折')).toMatchObject({ error: expect.any(String) })
  })

  it('列表说法：专属照专属算，比统一更优惠的另加提示；等于统一或统一没读到不提示', () => {
    expect(memberDiscount(1500, 2000)).toEqual({ value: '打 8.5 折', from: '专属' })
    expect(memberDiscount(3000, 2000)).toEqual({ value: '打 7 折', from: '专属，比统一更优惠' })
    expect(memberDiscount(null, 2000)).toEqual({ value: '打 8 折', from: '统一' })
    expect(memberDiscount(null, undefined)).toEqual({ value: '—', from: '统一' })
    // 统一折扣调低到 1000 后，原来不比统一优惠的 1500 也出现提示
    expect(aboveUnified(1500, 2000)).toBe(false)
    expect(aboveUnified(1500, 1000)).toBe(true)
    expect(aboveUnified(2000, 2000)).toBe(false)
    expect(aboveUnified(3000, undefined)).toBe(false)
    expect(aboveUnified(null, 0)).toBe(false)
  })

  it('确认的话按统一价算少收多少：(专属 − 统一) ÷ (10000 − 统一)', () => {
    // 统一 8 折、专属 7 折：1000 ÷ 8000 = 12.5%（错按零售价算会是 10%）
    expect(aboveUnifiedText(3000, 2000)).toBe('比统一折扣（8 折）更优惠，每单少收约 12.5%')
    expect(aboveUnifiedText(2500, 2000)).toBe('比统一折扣（8 折）更优惠，每单少收约 6.3%')
    expect(aboveUnifiedText(1000, 0)).toBe('比统一折扣（不打折）更优惠，每单少收约 10%')
    expect(aboveUnifiedText(2000, 1250)).toBe('比统一折扣（8.75 折）更优惠，每单少收约 8.6%')
  })

  it('认出后端「比统一更优惠、没确认」的 409，取当时的统一折扣', () => {
    const conflict = (fields: Record<string, string>) => new ApiError({ status: 409, code: 'conflict', message: 'x', fields, retryable: false })
    expect(unifiedFromConflict(conflict({ reason: 'discount_above_unified', unified_discount_bp: '1000' }))).toBe(1000)
    expect(unifiedFromConflict(conflict({ reason: 'other' }))).toBeUndefined()
    expect(unifiedFromConflict(new Error('x'))).toBeUndefined()
  })
})

describe('通过申请时的条件', () => {
  it('留空跟统一；折扣 0–90%，比统一更优惠也能发', () => {
    expect(approveBody('', ' ')).toEqual({ body: { discount_bp: null, daily_limit: null } })
    expect(approveBody('15', '30')).toEqual({ body: { discount_bp: 1500, daily_limit: 30 } })
    expect(approveBody('0', '')).toEqual({ body: { discount_bp: 0, daily_limit: null } })
    expect(approveBody('30', '')).toEqual({ body: { discount_bp: 3000, daily_limit: null } })
    expect(approveBody('91', '')).toMatchObject({ errors: { discount_bp: expect.stringContaining('90%') } })
  })

  it('每天上限 1–2000 的整数', () => {
    expect(approveBody('', '0')).toMatchObject({ errors: { daily_limit: expect.stringContaining('1 到 2000') } })
    expect(approveBody('', '2001')).toMatchObject({ errors: { daily_limit: expect.any(String) } })
    expect(approveBody('', '1.5')).toMatchObject({ errors: { daily_limit: expect.any(String) } })
  })

  it('专属上限编辑框与列表说法', () => {
    expect(ownDailyLimitBody('')).toEqual({ body: { daily_limit: null } })
    expect(ownDailyLimitBody(' 80 ')).toEqual({ body: { daily_limit: 80 } })
    expect(ownDailyLimitBody('2001')).toMatchObject({ error: expect.any(String) })
    expect(memberDailyLimit(50, 200)).toEqual({ value: '50 份', from: '专属' })
    expect(memberDailyLimit(null, 200)).toEqual({ value: '200 份', from: '统一' })
    expect(memberDailyLimit(null, undefined)).toEqual({ value: '—', from: '统一' })
  })
})

describe('resellerRowEntries', () => {
  it('keeps every action in the menu and says why the unavailable ones cannot run', () => {
    expect(resellerRowEntries({ status: 'active', telegram_url: '', renew_url: '', note: '', custom_lines: [], tagline: '', intro: '' }).map((e) => [e.label, e.reason])).toEqual([
      ['写备注', null],
      ['加自定义线路', null],
      ['清掉 TG 群', '没填 TG 群'],
      ['清掉续费链接', '没填续费链接'],
      ['清掉简介与介绍', '没填简介'],
      ['暂停', null],
    ])
    const suspended = resellerRowEntries({ status: 'suspended', telegram_url: 'https://t.me/x', renew_url: 'https://shop.example.test/', note: '月结', custom_lines: ['官网 a.example.test'], tagline: '', intro: '周末也回消息' })
    expect(suspended.map((e) => [e.label, e.reason])).toEqual([
      ['改备注', null],
      ['改自定义线路', null],
      ['清掉 TG 群', null],
      ['清掉续费链接', null],
      ['清掉简介与介绍', null],
      ['恢复', null],
    ])
    expect(resellerRowEntries({ status: 'active', telegram_url: '', renew_url: '', note: '', custom_lines: [], tagline: '', intro: '' })[5]?.danger).toBe(true)
    expect(suspended[5]?.danger).toBeUndefined()
  })
})

describe('分销商卖出与收益', () => {
  const t = (opened: number, renewed: number, spent: number, refunded: number) => ({ opened, renewed, spent, refunded })
  it('份数是开通加续费；收益是付款减销毁退回，本月可以是负的', () => {
    const sales = { all: t(12, 5, 4080, 300), month: t(0, 1, 240, 720) }
    expect(memberSold(sales)).toEqual({ value: '17 份', from: '本月 1 份' })
    expect(memberIncome(sales)).toEqual({ value: '¥37.80', from: '本月 -¥4.80' })
    expect(dayDetail(sales.all)).toBe('开通 12 份 · 续费 5 份 · 退回 ¥3.00')
    expect(dayDetail(t(2, 0, 4800, 0))).toBe('开通 2 份 · 续费 0 份')
  })
  it('从没卖过只写横线', () => {
    const none = { all: t(0, 0, 0, 0), month: t(0, 0, 0, 0) }
    expect(memberSold(none)).toEqual({ value: '—', from: '' })
    expect(memberIncome(none)).toEqual({ value: '—', from: '' })
  })
})

describe('发折扣额度的表单', () => {
  const now = new Date('2026-12-31T04:00:00Z')
  const form = { off: '50', amount: '1000', days: '30', note: ' 元旦 ' }
  it('优惠百分数换万分比、元换分、天数换到期时刻', () => {
    expect(quotaGrantBody(form, now)).toEqual({ body: { discount_bp: 5000, amount: 100_000, expires_at: '2027-01-30T04:00:00.000Z', note: '元旦' } })
    // 0.1 + 0.2 这类小数换分不能差一分
    expect(quotaGrantBody({ ...form, amount: '10.29' }, now)).toMatchObject({ body: { amount: 1029 } })
  })
  it('边界与 Go 同：额度 0.01–100000 元、最多两位小数，有效期 1–366 天，优惠最多 90%', () => {
    expect(quotaGrantBody({ ...form, amount: '100000', days: '366', off: '90' }, now)).toHaveProperty('body')
    expect(quotaGrantBody({ ...form, amount: '0.01', days: '1', off: '0.01' }, now)).toHaveProperty('body')
    const bad = quotaGrantBody({ off: '90.01', amount: '100000.01', days: '367', note: '' }, now)
    expect(bad).toEqual({ errors: { off: expect.any(String), amount: expect.any(String), days: expect.any(String) } })
    expect(quotaGrantBody({ ...form, amount: '0' }, now)).toHaveProperty('errors.amount')
    expect(quotaGrantBody({ ...form, amount: '1.005' }, now)).toHaveProperty('errors.amount')
    expect(quotaGrantBody({ ...form, days: '0' }, now)).toHaveProperty('errors.days')
    expect(quotaGrantBody({ ...form, off: '0' }, now)).toHaveProperty('errors.off')
  })
})
