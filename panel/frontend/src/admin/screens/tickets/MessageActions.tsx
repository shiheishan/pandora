import { useState, type ReactNode } from 'react'
import { useApi } from '../../../shell/runtime'
import { Button, ConfirmModal, Modal, TextArea } from '../../../ui'
import { useFailure, useIntentKey } from '../../actions'
import { okSchema, useInvalidateTickets, type Message } from './queries'

/** 客服发的、还没撤回的消息才能编辑和撤回 */
export const canRevise = (m: Message) => m.author_kind === 'agent' && !m.withdrawn

/** 编辑、撤回一条客服消息的两个弹窗：整段对话共用一份，open 传要改的那条 */
export function useMessageActions(ticketId: string): { open: (mode: 'edit' | 'withdraw', message: Message) => void; dialogs: ReactNode } {
  const api = useApi()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateTickets()
  const [mode, setMode] = useState<'edit' | 'withdraw' | null>(null)
  const [body, setBody] = useState('')
  const [error, setError] = useState<string | undefined>()
  const [busy, setBusy] = useState(false)
  // 打开时冻结这条消息与它的版本，实时刷新不能悄悄把旧草稿升级成覆盖新消息的请求。
  const [target, setTarget] = useState<Pick<Message, 'id' | 'version'> | null>(null)
  const open = (next: 'edit' | 'withdraw', message: Message) => {
    setTarget({ id: message.id, version: message.version })
    setBody(message.body)
    setError(undefined)
    setMode(next)
  }
  // 成功返回 true；撤回走长按确认，失败要让按钮复原（见下方 onConfirm）
  async function submit() {
    if (busy || !mode || !target) return false
    const payload = mode === 'edit' ? { body: body.trim(), version: target.version } : { version: target.version }
    const path = `v1/tickets/${encodeURIComponent(ticketId)}/messages/${encodeURIComponent(target.id)}${mode === 'withdraw' ? '/withdraw' : ''}`
    setBusy(true)
    try {
      await api.request(path, okSchema, { method: mode === 'edit' ? 'PATCH' : 'POST', body: payload, idempotencyKey: intent.keyFor([path, payload]) })
      intent.reset()
      setMode(null)
      return true
    } catch (e) {
      fail(e, { fields: (f) => setError(f.body ?? f.version ?? Object.values(f)[0]), intent })
      return false
    } finally {
      setBusy(false)
      void invalidate()
    }
  }
  const dialogs = <>
    <Modal open={mode === 'edit'} onClose={() => setMode(null)} title="编辑客服消息" size="md" dismissible={!busy}
      actions={<><Button size="dialog" disabled={busy} onClick={() => setMode(null)}>取消</Button><Button size="dialog" variant="primary" busy={busy} onClick={() => void submit()}>保存修改</Button></>}>
      <TextArea data-autofocus label="消息内容" rows={6} value={body} error={error} onChange={(e) => { setBody(e.target.value); setError(undefined) }} />
    </Modal>
    <ConfirmModal open={mode === 'withdraw'} title="撤回这条客服消息？" body="撤回后正文与图片不再显示，不能恢复。" confirmLabel="撤回消息" tone="danger" onConfirm={async () => {
        if (!(await submit())) throw new Error('withdraw failed')
      }} onCancel={() => setMode(null)} />
  </>
  return { open, dialogs }
}
