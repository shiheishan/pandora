import { describe, expect, it } from 'vitest'
import {
  DEFAULT_PROXY_ROTATION_GRACE,
  PROXY_ROTATION_GRACE_OPTIONS,
  parseProxyRotationGraceHours,
  proxyRotationGraceHint,
  proxyRotationPreviewText,
  proxyRotationResultToast,
} from './proxy-rotation'

describe('proxy-rotation', () => {
  it('exposes 0 / 6 / 24 / 72 hour options with 24 recommended', () => {
    expect(PROXY_ROTATION_GRACE_OPTIONS.map((o) => o.hours)).toEqual([0, 6, 24, 72])
    expect(DEFAULT_PROXY_ROTATION_GRACE).toBe('24')
    expect(parseProxyRotationGraceHours('24')).toBe(24)
    expect(parseProxyRotationGraceHours('72')).toBe(72)
    expect(parseProxyRotationGraceHours('0')).toBe(0)
    expect(parseProxyRotationGraceHours('unknown')).toBe(0)
  })

  it('explains unaffected servers remain connectable during grace window', () => {
    expect(proxyRotationGraceHint(24)).toContain('宽限期内旧链接在未受影响的服务器上仍可连')
    expect(proxyRotationGraceHint(24)).toContain('24 小时')
    expect(proxyRotationGraceHint(0)).toContain('全网所有服务器上立即失效')
    expect(proxyRotationGraceHint(0)).toContain('宽限期内旧链接在未受影响的服务器上仍可连')
  })

  it('formats dry-run preview and rotation result toast', () => {
    expect(
      proxyRotationPreviewText({ dry_run: true, grace_hours: 0, nodes: 3, subscriptions: 42, users: 38, on_roster: 31, rotated: 0 }),
    ).toBe('涉及 3 个在役节点、42 份订阅（38 个账号，其中 31 份此刻在名单上）；订阅链接本身不变。')

    expect(
      proxyRotationResultToast({ dry_run: false, grace_hours: 24, nodes: 3, subscriptions: 42, users: 38, on_roster: 31, rotated: 42 }),
    ).toContain('保留宽限 24 小时')

    expect(
      proxyRotationResultToast({ dry_run: false, grace_hours: 0, nodes: 3, subscriptions: 42, users: 38, on_roster: 31, rotated: 42 }),
    ).toContain('全网旧凭据已立即失效')
  })
})
