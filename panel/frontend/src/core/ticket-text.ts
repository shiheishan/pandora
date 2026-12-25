// 工单系统消息的显示文字（用户端与后台共用）。
/**
 * 新的系统消息已是中文（「客服将工单标为已解决：原因」）；迁移前留下的历史消息是
 * 「客服将工单状态改为 resolved：原因」，状态码是英文，把「改为 <状态码>」里的码换成当年界面上的叫法，其余原样
 */
const LEGACY_STATUS_TEXT = {
  open: '待处理',
  pending_user: '等待用户',
  pending_agent: '处理中',
  escalated: '已升级',
  resolved: '已解决',
  closed: '已关闭',
} as const

export function systemText(body: string): string {
  return body.replace(/改为 (open|pending_user|pending_agent|escalated|resolved|closed)(?=：|$)/, (_, code: keyof typeof LEGACY_STATUS_TEXT) => `改为「${LEGACY_STATUS_TEXT[code]}」`)
}

/** 新工单自动回复的正文开头，与后端 support 的 AutoReplyPrefix 一致 */
const AUTO_REPLY_PREFIX = '自动回复：'

/** 自动回复存成系统消息：是的话给出去掉开头的文字，画成一条完整的消息；别的系统消息回 null */
export const autoReplyText = (m: { author_kind: string; body: string }): string | null =>
  m.author_kind === 'system' && m.body.startsWith(AUTO_REPLY_PREFIX) ? m.body.slice(AUTO_REPLY_PREFIX.length) : null
