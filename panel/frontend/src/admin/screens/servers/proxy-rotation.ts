import type { ProxyRotationResponse } from './schemas'

/** 一次事故按服务器换代理身份最多勾选 20 台服务器（与 Go maxProxyRotationServers 一致） */
export const PROXY_ROTATION_MAX_SERVERS = 20

/** 后台弹窗可选的宽限小时数（API 缺省为 0；后台交互推荐 24 小时） */
export const PROXY_ROTATION_GRACE_OPTIONS = [
  { value: '0', hours: 0, label: '0 小时（全网立即失效）' },
  { value: '6', hours: 6, label: '6 小时' },
  { value: '24', hours: 24, label: '24 小时（推荐）' },
  { value: '72', hours: 72, label: '72 小时' },
] as const

export type ProxyRotationGraceValue = (typeof PROXY_ROTATION_GRACE_OPTIONS)[number]['value']

export const DEFAULT_PROXY_ROTATION_GRACE: ProxyRotationGraceValue = '24'

export function parseProxyRotationGraceHours(value: string): number {
  const hit = PROXY_ROTATION_GRACE_OPTIONS.find((o) => o.value === value)
  return hit ? hit.hours : 0
}

export function proxyRotationGraceHint(hours: number): string {
  if (hours > 0) {
    return `宽限期内旧链接在未受影响的服务器上仍可连（持续 ${hours} 小时），在所选涉事服务器上立即失效；客户端刷新一次订阅即切到新凭据。`
  }
  return '不设宽限期：旧凭据在全网所有服务器上立即失效，未刷新订阅的客户端会立即断连。（选择 6 / 24 / 72 小时则宽限期内旧链接在未受影响的服务器上仍可连。）'
}

export function proxyRotationPreviewText(r: ProxyRotationResponse): string {
  if (r.subscriptions === 0) {
    return '所选服务器当前没有关联订阅需要更换代理身份。'
  }
  return `涉及 ${r.nodes} 个在役节点、${r.subscriptions} 份订阅（${r.users} 个账号，其中 ${r.on_roster} 份此刻在名单上）；订阅链接本身不变。`
}

export function proxyRotationResultToast(r: ProxyRotationResponse): string {
  if (r.rotated === 0) {
    return '没有需要更换代理身份的订阅'
  }
  if (r.grace_hours > 0) {
    return `已为 ${r.rotated} 份订阅更换代理身份（所选涉事服务器立即失效，其余服务器保留宽限 ${r.grace_hours} 小时）`
  }
  return `已为 ${r.rotated} 份订阅更换代理身份（全网旧凭据已立即失效）`
}
