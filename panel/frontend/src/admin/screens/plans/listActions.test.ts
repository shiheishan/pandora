import { describe, expect, it } from 'vitest'
import type { PlanDetail, PlanRow, PriceRow } from './api'
import { copyForm, flippedSalesBody, lineLabel, pendingNote, priceChips, rowMenu, switchView } from './listActions'

const GiB = 1024 ** 3

const price = (over: Partial<PriceRow> = {}): PriceRow => ({
  id: 'p1',
  billing_interval: 'month',
  interval_count: 1,
  unit_amount: 2500,
  validity_days: null,
  status: 'active',
  created_at: '2026-01-02T12:00:00',
  ...over,
})

const row = (over: Partial<PlanRow> = {}): PlanRow => ({
  id: 'plan-1',
  row_version: 7,
  code: 'standard',
  name: '标准版',
  description: '日常浏览与流媒体',
  kind: 'subscription',
  traffic_reset: 'cycle',
  status: 'active',
  visibility: 'public',
  recommended: false,
  allow_new_purchase: true,
  allow_renewal: true,
  prices: [price()],
  traffic_bytes: 200 * GiB,
  max_devices: 3,
  throttle_kbps: null,
  version: 2,
  draft_version: null,
  draft_version_id: null,
  pool_ids: ['a', 'b', 'c'],
  reset: { price: 1000, limit: 2 },
  active_subscriptions: 13,
  node_count: 4,
  ...over,
})

const detail = (over: Partial<PlanDetail> = {}): PlanDetail => ({
  ...row(),
  visible_group_ids: [],
  allow_upgrade: true,
  versions: [],
  ...over,
})

describe('priceChips', () => {
  it('订阅套餐：每个在售周期一枚，按月季半年年的顺序，最后是重置包', () => {
    const r = row({
      prices: [
        price({ id: 'y', billing_interval: 'year', interval_count: 1, unit_amount: 25000 }),
        price({ id: 'm', unit_amount: 2500 }),
        price({ id: 'q', interval_count: 3, unit_amount: 7000 }),
        price({ id: 'old', interval_count: 6, status: 'archived' }),
      ],
    })
    expect(priceChips(r)).toEqual(['月付 ¥25.00', '季付 ¥70.00', '年付 ¥250.00', '重置包 ¥10.00'])
  })

  it('一次性套餐写「一次性」；没定价写「未定价」且不带重置包', () => {
    expect(priceChips(row({ kind: 'one_time', prices: [price({ billing_interval: 'one_time', unit_amount: 19900, validity_days: 365 })], reset: null }))).toEqual(['一次性 ¥199.00'])
    expect(priceChips(row({ prices: [] }))).toEqual(['未定价'])
  })
})

describe('lineLabel', () => {
  const names = new Map([
    ['a', '香港优化'],
    ['b', '日本直连'],
  ])
  it('池名写成「低级 + 企业」时按成员去重列出，超过 4 个写「等 N 项」；其余写池名', () => {
    expect(lineLabel(row({ pool_ids: ['a'] }), names).text).toBe('香港优化')
    expect(lineLabel(row({ pool_ids: ['a', 'b'] }), names).text).toBe('全部权限组')
    expect(lineLabel(row({ pool_ids: ['a'] }), new Map([...names, ['b', '日本直连']])).text).toBe('香港优化')

    expect(lineLabel(row({ pool_ids: ['a', 'b', 'c'] }), names).text).toBe('香港优化、日本直连')
  })
  it('组合池按成员并集显示', () => {
    const combo = new Map([
      ['p1', '低级 + 企业 + 高级 + boos'],
      ['p2', '低级 + 高级 + boos'],
      ['p3', '企业 + 救济'],
      ['p4', '试用'],
    ])
    expect(lineLabel(row({ pool_ids: ['p1', 'p2'] }), combo).text).toBe('低级、企业、高级、boos')
    expect(lineLabel(row({ pool_ids: ['p1', 'p3'] }), combo).text).toBe('低级、企业、高级、boos 等 5 项')
    expect(lineLabel(row({ pool_ids: ['p4'] }), combo).text).toBe('试用')
  })
  it('池名没取到时退回个数；没绑权限组与没有可服务节点标警示，已归档不警示', () => {
    expect(lineLabel(row({ pool_ids: ['x', 'y'] }), names).text).toBe('2 个权限组')
    expect(lineLabel(row({ pool_ids: [] }), names)).toEqual({ text: '未绑定', warn: true })
    expect(lineLabel(row({ pool_ids: ['a'], node_count: 0 }), names).warn).toBe(true)
    expect(lineLabel(row({ pool_ids: [], status: 'archived' }), names).warn).toBe(false)
  })
})

describe('switchView', () => {
  it('在售订阅套餐两个开关都能点，值照库里的', () => {
    expect(switchView(row({ allow_new_purchase: false }), 'new')).toEqual({ checked: false, disabled: false, reason: null })
    expect(switchView(row(), 'renewal')).toEqual({ checked: true, disabled: false, reason: null })
  })
  it('一次性套餐的续费、已归档、还没发布的灰着并说原因', () => {
    expect(switchView(row({ kind: 'one_time' }), 'renewal')).toMatchObject({ checked: false, disabled: true, reason: '一次性套餐不能续费' })
    expect(switchView(row({ kind: 'one_time' }), 'new').disabled).toBe(false)
    expect(switchView(row({ status: 'archived' }), 'new')).toMatchObject({ disabled: true, reason: '已归档的套餐不能再改销售设置' })
    expect(switchView(row({ status: 'draft' }), 'new')).toMatchObject({ disabled: true })
  })
})

describe('flippedSalesBody', () => {
  it('只翻转点的那一项，其余（可见范围、变更、推荐、行版本）原样带回', () => {
    const d = detail({ visibility: 'group', visible_group_ids: ['g1'], allow_upgrade: false, recommended: true, row_version: 9 })
    expect(flippedSalesBody(d, 'new')).toEqual({
      expected_row_version: 9,
      visibility: 'group',
      visible_group_ids: ['g1'],
      allow_new_purchase: false,
      allow_renewal: true,
      allow_upgrade: false,
      recommended: true,
    })
    expect(flippedSalesBody(d, 'renewal')).toMatchObject({ allow_new_purchase: true, allow_renewal: false })
  })
  it('一次性套餐的续费恒为 false', () => {
    expect(flippedSalesBody(detail({ kind: 'one_time', allow_renewal: false }), 'new')).toMatchObject({ allow_new_purchase: false, allow_renewal: false })
  })
})

describe('pendingNote 与 rowMenu', () => {
  it('有草稿给一句话：已上架写「有改动待发布」，还没上架写「还没上架」', () => {
    expect(pendingNote({ status: 'active', draft_version: 3 })).toBe('有改动待发布 v3')
    expect(pendingNote({ status: 'draft', draft_version: 1 })).toBe('还没上架，v1 待发布')
    expect(pendingNote({ status: 'active', draft_version: null })).toBeNull()
  })
  it('菜单五项，归档红字；已归档的只能看与复制', () => {
    expect(rowMenu({ status: 'active' }).map((m) => m.key)).toEqual(['edit', 'prices', 'pools', 'copy', 'archive'])
    expect(rowMenu({ status: 'active' }).every((m) => m.reason === null)).toBe(true)
    const archived = rowMenu({ status: 'archived' })
    expect(archived.filter((m) => m.reason === null).map((m) => m.key)).toEqual(['edit', 'copy'])
    expect(archived.find((m) => m.key === 'archive')?.danger).toBe(true)
  })
})

describe('copyForm', () => {
  it('订阅套餐：带上在售价格、额度、权限组与重置包，名字加「副本」，默认直接上架', () => {
    const f = copyForm(
      detail({
        prices: [price({ unit_amount: 2500 }), price({ id: 'y', billing_interval: 'year', unit_amount: 25000 }), price({ id: 'x', interval_count: 3, status: 'archived', unit_amount: 1 })],
        traffic_reset: 'month',
      }),
    )
    expect(f).toMatchObject({
      kind: 'subscription',
      trafficReset: 'month',
      name: '标准版 副本',
      description: '日常浏览与流媒体',
      gb: '200',
      devices: '3',
      poolIds: ['a', 'b', 'c'],
      resetOn: true,
      resetPrice: '10',
      resetLimit: '2',
      publish: true,
    })
    expect(f.tiers['month:1']).toBe('25')
    expect(f.tiers['year:1']).toBe('250')
    expect(f.tiers['month:3']).toBe('')
  })

  it('一次性套餐：金额与有效天数；不限流量与设备留空；永久有效天数留空', () => {
    const f = copyForm(
      detail({ kind: 'one_time', traffic_bytes: null, max_devices: null, reset: null, prices: [price({ billing_interval: 'one_time', unit_amount: 19900, validity_days: null })] }),
    )
    expect(f).toMatchObject({ kind: 'one_time', trafficReset: 'cycle', amount: '199', days: '', gb: '', devices: '', resetOn: false })
  })

  it('名字截到 120 个字', () => {
    expect([...copyForm(detail({ name: '字'.repeat(119) })).name]).toHaveLength(120)
  })
})
