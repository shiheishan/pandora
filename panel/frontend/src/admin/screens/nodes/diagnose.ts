import type { Tone } from './logic'
import type { CertBadge, RunState } from './runtime'
import type { NodeRow } from './schemas'
import { trafficPercent } from './xb'

/**
 * 节点列表的「诊断」一列：把散在状态、运行、证书、下发、流量里的信号合成一句话加一个下一步。
 * 一次只说最要紧的一件；健康的节点返回 null（列里留空，有问题的才显眼）。
 * 原因文字来自后端的 delivery_note 与 runState / certBadge，这里只排优先级、挑下一步去哪。
 */
export interface Diagnosis {
  tone: Extract<Tone, 'danger' | 'warn' | 'info'>
  text: string
  /** 悬停给的完整说明 */
  detail: string
  /** 下一步：去哪个页面处理；没有明确去处就是 null */
  action: DiagnosisAction | null
}

export interface DiagnosisAction {
  label: string
  path: string
  query?: Record<string, string>
}

export type DiagnoseInput = Pick<
  NodeRow,
  'id' | 'serving_status' | 'stale' | 'server_id' | 'pool_id' | 'delivered_to_users' | 'delivery_note' | 'traffic' | 'cpu_percent'
>

/** 流量用到这个比例开始提醒 */
export const TRAFFIC_WARN_PERCENT = 90
/** CPU 高于这个比例提醒（与列表负载条的红色阈值同一个数） */
export const CPU_WARN_PERCENT = 85

/** delivery_note 是一整段话（理由，后面跟处理办法）；列里只放第一句 */
export function noteHead(note: string): string {
  const cut = note.search(/[，：]| —— /)
  return (cut > 0 ? note.slice(0, cut) : note).trim()
}

export function diagnose(n: DiagnoseInput, run: RunState | null, cert: CertBadge | null): Diagnosis | null {
  if (n.serving_status === 'retired' || n.serving_status === 'disabled') return null
  const node = (tab: string): DiagnosisAction['path'] => `/nodes/nodes/${n.id}/${tab}`
  const toSettings = (label: string): DiagnosisAction => ({ label, path: node('settings') })
  const toServer = (label: string): DiagnosisAction | null =>
    n.server_id ? { label, path: `/nodes/servers/${n.server_id}` } : null

  if (n.serving_status === 'draft') {
    return { tone: 'info', text: '草稿', detail: '还没上线：配好协议、绑上服务器后上线，才会开始服务用户', action: { label: '去配置', path: node('proto') } }
  }
  if (!n.server_id) {
    return {
      tone: 'warn',
      text: '未绑定服务器',
      detail: n.delivery_note,
      action: { label: '去绑定', path: node('ops'), query: { bind: '1' } },
    }
  }
  if (n.stale) {
    return { tone: 'danger', text: '心跳超时', detail: n.delivery_note, action: toServer('看服务器') }
  }
  if (run && run.tone === 'danger') return { tone: 'danger', text: run.label, detail: run.detail || run.label, action: toServer('看服务器') }
  if (n.traffic.exceeded_at !== null) {
    return { tone: 'danger', text: '本周期流量已达上限', detail: n.delivery_note, action: toSettings('调上限') }
  }
  if (!n.pool_id) return { tone: 'warn', text: '未划入节点池', detail: n.delivery_note, action: toSettings('去划入') }
  if (cert && (cert.tone === 'danger' || cert.tone === 'warn')) {
    return { tone: cert.tone, text: cert.label, detail: cert.detail || cert.label, action: toServer('看服务器') }
  }
  if (run && run.tone === 'warn') return { tone: 'warn', text: run.label, detail: run.detail || run.label, action: toServer('看服务器') }
  if (!n.delivered_to_users) {
    return { tone: 'warn', text: noteHead(n.delivery_note) || '不下发', detail: n.delivery_note, action: toServer('看服务器') }
  }
  if (run && run.tone === 'info') return { tone: 'info', text: run.label, detail: run.detail || run.label, action: null }
  const percent = trafficPercent(n.traffic)
  if (percent !== null && percent >= TRAFFIC_WARN_PERCENT) {
    return { tone: 'warn', text: `流量已用 ${percent}%`, detail: '到上限会停止下发，到重置日自动恢复', action: toSettings('调上限') }
  }
  if (n.cpu_percent !== null && n.cpu_percent > CPU_WARN_PERCENT) {
    return { tone: 'warn', text: 'CPU 偏高', detail: `CPU ${Math.round(n.cpu_percent)}%：用户多时会变慢，考虑加机器或把用户分流到别的节点`, action: null }
  }
  return null
}
