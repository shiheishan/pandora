import { useState } from 'react'
import { isApiError } from '../../../core/api'
import { useApi } from '../../../shell/runtime'
import { Input, TextArea, useToast } from '../../../ui'
import { useFailure } from '../../actions'
import { userPurgedSchema, useUserPurgePreview, type UserDetail } from './api'
import { ActionModal } from './dialogs'
import { REASON_MAX, REASON_MIN } from './model'
import { purgeDoneText, purgeSummary, type PurgeLine } from './purge'
import css from './PurgeDialog.module.css'
import users from './Users.module.css'

const reasonProblem = (reason: string): string | null => {
  const n = [...reason.trim()].length
  return n < REASON_MIN || n > REASON_MAX ? `请写清原因，${REASON_MIN} 到 ${REASON_MAX} 个字` : null
}

function Lines({ title, lines, empty }: { title: string; lines: PurgeLine[]; empty: string }) {
  return (
    <div>
      <h4 className={css.listTitle}>{title}</h4>
      {lines.length === 0 ? (
        <div className={css.empty}>{empty}</div>
      ) : (
        <ul className={css.list}>
          {lines.map((l) => (
            <li key={l.label}>
              <span>{l.label}</span>
              <span className={css.count}>{l.count}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

/**
 * 彻底删除：先注销（若还没注销），再物理清掉工单、流量、日志、凭据、通知、防御记录；
 * 订单、账本、佣金、提现、礼品卡兑换、推荐关系、审计保留（去标识）。同邮箱日后再注册会被标出。
 * 打开时先取预览（GET purge-preview），要输入用户邮箱确认并写原因；POST purge 要近期重认证（api 层自动弹框）。
 */
export function PurgeDialog({ user, open, onClose, onDone }: { user: UserDetail; open: boolean; onClose: () => void; onDone: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const preview = useUserPurgePreview(user.id, open)
  const [reason, setReason] = useState('')
  const [confirmEmail, setConfirmEmail] = useState('')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)

  const close = () => {
    setReason('')
    setConfirmEmail('')
    setErrors({})
    onClose()
  }

  const blockers = preview.data?.blockers ?? []
  const summary = preview.data ? purgeSummary(preview.data.counts) : null
  const canDelete = preview.data !== undefined && blockers.length === 0 && confirmEmail === user.email && reasonProblem(reason) === null

  const submit = async () => {
    const local: Record<string, string> = {}
    const rp = reasonProblem(reason)
    if (rp) local.reason = rp
    if (confirmEmail !== user.email) local.confirm_email = '请输入该用户的邮箱以确认'
    if (Object.keys(local).length) return setErrors(local)
    setBusy(true)
    try {
      const r = await api.post(`v1/users/${encodeURIComponent(user.id)}/purge`, userPurgedSchema, {
        body: { reason: reason.trim(), confirm_email: confirmEmail },
      })
      toast(purgeDoneText(r.short_id, r.counts))
      close()
      onDone()
    } catch (e) {
      if (isApiError(e) && Object.keys(e.fields).length) setErrors({ ...e.fields })
      else fail(e)
    } finally {
      setBusy(false)
    }
  }

  return (
    <ActionModal open={open} title="彻底删除该账号？" busy={busy} confirm="彻底删除" tone="danger" disabled={!canDelete} onCancel={close} onConfirm={() => void submit()}>
      <p className={users.dialogText}>
        先按「注销」处理（停订阅、作废未打款佣金、吊销登录、邮箱换成占位），再把下面左边这些数据从库里<strong>物理清掉</strong>；右边这些账务记录保留，但已不再指向任何个人信息。同一个邮箱日后再注册，后台会标出「曾被彻底删除」。<strong>不可撤销。</strong>
      </p>
      {preview.isPending && <div className={css.empty}>正在统计这个账号的数据…</div>}
      {preview.isError && <div className={css.blocker}>读取失败，请关闭后重试。</div>}
      {blockers.map((b) => (
        <p key={b} className={css.blocker} role="alert">
          {b}
        </p>
      ))}
      {summary && (
        <div className={css.lists}>
          <Lines title="会清掉" lines={summary.deleted} empty="没有要清的数据" />
          <Lines title="会保留（去标识）" lines={summary.kept} empty="没有账务记录" />
        </div>
      )}
      <TextArea
        label="原因"
        rows={2}
        value={reason}
        onChange={(e) => {
          setReason(e.target.value)
          setErrors((f) => ({ ...f, reason: '' }))
        }}
        error={errors.reason || undefined}
        hint="写进审计日志，5 到 500 个字"
      />
      <Input
        label="输入该用户邮箱以确认"
        type="email"
        autoComplete="off"
        value={confirmEmail}
        onChange={(e) => {
          setConfirmEmail(e.target.value)
          setErrors((f) => ({ ...f, confirm_email: '' }))
        }}
        error={errors.confirm_email || undefined}
      />
    </ActionModal>
  )
}
