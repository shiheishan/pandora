import { useState, type ReactNode } from 'react'
import { isApiError } from '../../../core/api'
import { formatMoney } from '../../../core/format'
import { useApi } from '../../../shell/runtime'
import { Button, Input, Modal, Segmented, Select, TextArea, useToast } from '../../../ui'
import { endsIntent, useFailure, useIntentKey } from '../../actions'
import { balanceSchema, passwordResetSchema, revealedSchema, rotatedSchema, statusSetSchema, terminatedSchema, type UserDetail } from './api'
import { balanceCents, passwordProblem, REASON_MIN, rotatableSubscriptions, subLabel, type BalanceDirection } from './model'
import subsCss from './Subs.module.css'
import css from './Users.module.css'

const reasonShort = (r: string) => [...r.trim()].length < REASON_MIN

/** 对话框的通用骨架：进行中不可关、按钮用动词 */
export function ActionModal({
  open,
  title,
  busy,
  confirm,
  tone = 'primary',
  disabled = false,
  onCancel,
  onConfirm,
  children,
}: {
  open: boolean
  title: string
  busy: boolean
  confirm: string
  tone?: 'primary' | 'danger'
  disabled?: boolean
  onCancel: () => void
  onConfirm: () => void
  children: ReactNode
}) {
  return (
    <Modal
      open={open}
      onClose={onCancel}
      dismissible={!busy}
      title={title}
      actions={
        <>
          <Button size="dialog" onClick={onCancel} disabled={busy}>
            取消
          </Button>
          <Button size="dialog" variant={tone} busy={busy} disabled={disabled} onClick={onConfirm}>
            {confirm}
          </Button>
        </>
      }
    >
      <div className={css.dialogBody}>{children}</div>
    </Modal>
  )
}

// ---------------------------------------------------------------------------
// 启用 / 停用 / 封禁：POST v1/users/{id}/status（reauth，无幂等）
// ---------------------------------------------------------------------------
export function StatusDialog({ user, open, onClose, onDone }: { user: UserDetail; open: boolean; onClose: () => void; onDone: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const enabling = user.status === 'suspended' || user.status === 'banned'
  const [target, setTarget] = useState<'suspended' | 'banned'>('suspended')
  const [reason, setReason] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const close = () => {
    setReason('')
    setError(null)
    onClose()
  }
  const submit = async () => {
    if (!enabling && !reason.trim()) return setError('停用或封禁必须填写原因，会写进审计')
    setBusy(true)
    try {
      const body = enabling ? { status: 'active' as const, reason: reason.trim() } : { status: target, reason: reason.trim() }
      await api.post(`v1/users/${encodeURIComponent(user.id)}/status`, statusSetSchema, { body })
      toast(enabling ? '账号已启用' : target === 'banned' ? '账号已封禁，登录会话已全部失效' : '账号已停用，登录会话已全部失效')
      close()
      onDone()
    } catch (e) {
      // 422（缺原因）没有 fields；409 是「自己」或「最后一个管理员」
      if (isApiError(e, 'validation_failed')) setError(e.message)
      else fail(e)
    } finally {
      setBusy(false)
    }
  }

  return (
    <ActionModal
      open={open}
      title={enabling ? '启用该账号？' : '停用该账号？'}
      busy={busy}
      confirm={enabling ? '启用' : target === 'banned' ? '封禁' : '停用'}
      tone={enabling ? 'primary' : 'danger'}
      onCancel={close}
      onConfirm={() => void submit()}
    >
      {enabling ? (
        <p className={css.dialogText}>{user.email} 可以重新登录，没到期的套餐恢复可用（停用期间的时间不补）。</p>
      ) : (
        <>
          {/* 以后端为准：账号不是 active 时登录、订阅拉取、节点名单一律拒，停用与封禁走同一判断 */}
          <p className={css.dialogText}>立即生效：{user.email} 的全部登录会话失效，节点马上断开，套餐不能再用（到期时间照常走，不顺延）。</p>
          <p className={css.dialogText}>用户再登录时，密码输对会看到「账号已停用」，输错仍只提示「邮箱或密码不正确」；找回密码收不到邮件。</p>
          <p className={css.dialogText}>「停用」和「封禁」效果完全一样，只是后台记的状态不同（封禁一般用于违规），用户列表可以按状态分开筛。</p>
        </>
      )}
      {!enabling && (
        <div className={css.dialogField}>
          <span className={css.fieldLabel}>方式</span>
          <Segmented
            size="sm"
            label="停用方式"
            options={[
              { value: 'suspended', label: '停用' },
              { value: 'banned', label: '封禁' },
            ]}
            value={target}
            onChange={setTarget}
          />
        </div>
      )}
      <TextArea
        label={enabling ? '原因（选填）' : '原因'}
        rows={2}
        value={reason}
        onChange={(e) => {
          setReason(e.target.value)
          setError(null)
        }}
        error={error ?? undefined}
        hint="只写进审计日志，用户看不到"
      />
    </ActionModal>
  )
}

// ---------------------------------------------------------------------------
// 设新密码：POST v1/users/{id}/reset-password（reauth，无幂等）
// D-B-2 已决（5.A.2）、R101：管理员直接设新密码，不要原因、不发邮件；新密码不回显
// ---------------------------------------------------------------------------
export function ResetPasswordDialog({ user, open, onClose }: { user: UserDetail; open: boolean; onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const [password, setPassword] = useState('')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)

  const close = () => {
    setPassword('')
    setErrors({})
    onClose()
  }
  const submit = async () => {
    const local: Record<string, string> = {}
    const problem = passwordProblem(password)
    if (problem) local.password = problem
    if (Object.keys(local).length) return setErrors(local)
    setBusy(true)
    try {
      await api.post(`v1/users/${encodeURIComponent(user.id)}/reset-password`, passwordResetSchema, { body: { new_password: password } })
      toast('新密码已生效，该用户的登录会话已全部失效')
      close()
    } catch (e) {
      // 注意键名：密码策略错误在 fields.password，不是 new_password
      fail(e, setErrors)
    } finally {
      setBusy(false)
    }
  }

  return (
    <ActionModal open={open} title="重置密码" busy={busy} confirm="设为新密码" onCancel={close} onConfirm={() => void submit()}>
      <p className={css.dialogText}>为 {user.email} 设一个新密码。生效后该用户的全部会话立即失效；新密码不会再显示，请通过安全渠道告诉用户。</p>
      <Input
        label="新密码"
        type="text"
        autoComplete="new-password"
        spellCheck={false}
        mono
        value={password}
        onChange={(e) => {
          setPassword(e.target.value)
          setErrors((f) => ({ ...f, password: '' }))
        }}
        error={errors.password || undefined}
        hint="至少 8 位，同时包含字母和数字"
        data-autofocus=""
      />
    </ActionModal>
  )
}

// ---------------------------------------------------------------------------
// 换发订阅链接：POST v1/subscriptions/{id}/rotate（reauth，无幂等）
// 保留规则 2：后台看不到订阅地址；响应只有 user_email / old_revoked（schema 用 strict 守住）
// ---------------------------------------------------------------------------
export function RotateDialog({
  user,
  subscriptionId = null,
  open,
  onClose,
  onDone,
}: {
  user: UserDetail
  /** 给了就只换发这一份（订阅表行「操作」菜单进来），不显示订阅下拉；不传保持原行为 */
  subscriptionId?: string | null
  open: boolean
  onClose: () => void
  onDone: () => void
}) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const fixed = subscriptionId ? user.subscriptions.find((s) => s.id === subscriptionId) ?? null : null
  const choices = fixed ? [fixed] : rotatableSubscriptions(user.subscriptions)
  const [picked, setPicked] = useState<string>('')
  const [reason, setReason] = useState('')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const subId = picked || choices[0]?.id || ''

  const close = () => {
    setPicked('')
    setReason('')
    setErrors({})
    onClose()
  }
  const submit = async () => {
    if (!subId) return
    if (reasonShort(reason)) return setErrors({ reason: `请写清原因，至少 ${REASON_MIN} 个字` })
    setBusy(true)
    try {
      const r = await api.post(`v1/subscriptions/${encodeURIComponent(subId)}/rotate`, rotatedSchema, { body: { reason: reason.trim() } })
      toast(`已换发，已通知 ${r.user_email} 到用户端重新复制订阅地址`)
      close()
      onDone()
    } catch (e) {
      fail(e, setErrors)
    } finally {
      setBusy(false)
    }
  }

  return (
    <ActionModal open={open} title="更换订阅地址？" busy={busy} confirm="更换" tone="danger" disabled={!subId} onCancel={close} onConfirm={() => void submit()}>
      <p className={css.dialogText}>换发后旧链接和用户已导入的节点立即失效（节点密码一起换），用户所有设备都要到用户端重新复制地址、在客户端重新更新一次订阅。系统会通知用户。后台看不到新地址。</p>
      {choices.length > 1 && (
        <Select label="订阅" options={choices.map((s) => ({ value: s.id, label: subLabel(s) }))} value={subId} onChange={(e) => setPicked(e.target.value)} />
      )}
      {choices.length === 1 && <p className={css.dialogText}>订阅：{subLabel(choices[0]!)}</p>}
      <TextArea
        label="原因"
        rows={2}
        value={reason}
        onChange={(e) => {
          setReason(e.target.value)
          setErrors({})
        }}
        error={errors.reason}
        hint="写进审计日志，至少 5 个字"
      />
    </ActionModal>
  )
}

// ---------------------------------------------------------------------------
// 终止订阅：POST v1/subscriptions/{id}/terminate（reauth，原因必填，无幂等）
// 立即到期、关闭续费窗口、吊销全部订阅链接并移出节点名单；用户账号、订单与账本都保留，不退款
// ---------------------------------------------------------------------------
export function TerminateDialog({
  user,
  subscriptionId,
  open,
  onClose,
  onDone,
}: {
  user: UserDetail
  subscriptionId: string | null
  open: boolean
  onClose: () => void
  onDone: () => void
}) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const sub = subscriptionId ? user.subscriptions.find((s) => s.id === subscriptionId) ?? null : null
  const [reason, setReason] = useState('')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)

  const close = () => {
    setReason('')
    setErrors({})
    onClose()
  }
  const submit = async () => {
    if (!subscriptionId) return
    if (reasonShort(reason)) return setErrors({ reason: `请写清原因，至少 ${REASON_MIN} 个字` })
    setBusy(true)
    try {
      await api.post(`v1/subscriptions/${encodeURIComponent(subscriptionId)}/terminate`, terminatedSchema, { body: { reason: reason.trim() } })
      toast('订阅已终止')
      close()
      onDone()
    } catch (e) {
      fail(e, setErrors)
    } finally {
      setBusy(false)
    }
  }

  return (
    <ActionModal open={open} title="终止这份订阅？" busy={busy} confirm="终止" tone="danger" disabled={!sub} onCancel={close} onConfirm={() => void submit()}>
      <p className={css.dialogText}>终止后这份订阅立即到期，续费窗口关闭（之后只能重新购买），订阅链接全部失效，节点连接随之断开。用户账号、订单和账本记录都保留，不会退款。</p>
      {sub && <p className={css.dialogText}>订阅：{subLabel(sub)}</p>}
      <TextArea
        label="原因"
        rows={2}
        value={reason}
        onChange={(e) => {
          setReason(e.target.value)
          setErrors({})
        }}
        error={errors.reason}
        hint="写进审计日志，至少 5 个字"
      />
    </ActionModal>
  )
}

// ---------------------------------------------------------------------------
// 复制订阅地址：POST v1/subscriptions/{id}/reveal（不要原因、不要 reauth，2026-11-08 用户定；写审计，无幂等）
// 保留规则 2 的唯一例外：地址只写进剪贴板，不进 query 缓存、全局 state 与日志；
// 浏览器不让写剪贴板时才临时放进本对话框的 state 里让管理员手动复制，关闭即清
// ---------------------------------------------------------------------------
export function RevealDialog({
  user,
  subscriptionId,
  open,
  onClose,
}: {
  user: UserDetail
  subscriptionId: string | null
  open: boolean
  onClose: () => void
}) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const target = subscriptionId ? user.subscriptions.find((s) => s.id === subscriptionId) ?? null : null
  const [busy, setBusy] = useState(false)
  const [manualUrl, setManualUrl] = useState<string | null>(null)

  const close = () => {
    setManualUrl(null)
    onClose()
  }
  const submit = async () => {
    if (!subscriptionId) return
    setBusy(true)
    try {
      const r = await api.post(`v1/subscriptions/${encodeURIComponent(subscriptionId)}/reveal`, revealedSchema, { body: {} })
      try {
        await navigator.clipboard.writeText(r.url)
        toast(`已复制 ${r.user_email} 的订阅地址，这次查看已写入审计`)
        close()
      } catch {
        setManualUrl(r.url)
        toast('浏览器不让自动复制，请在对话框里手动复制', 'danger')
      }
    } catch (e) {
      fail(e)
    } finally {
      setBusy(false)
    }
  }

  if (manualUrl !== null) {
    return (
      <ActionModal open={open} title="订阅地址" busy={false} confirm="关闭" onCancel={close} onConfirm={close}>
        <p className={css.dialogText}>这次查看已写入审计。关闭对话框后地址不会再显示。</p>
        <Input label="订阅地址" value={manualUrl} readOnly onFocus={(e) => e.target.select()} />
      </ActionModal>
    )
  }
  return (
    <ActionModal open={open} title="复制订阅地址？" busy={busy} confirm="复制" disabled={!subscriptionId} onCancel={close} onConfirm={() => void submit()}>
      <p className={css.dialogText}>
        点「复制」把这份订阅地址放进剪贴板，不用填原因、不用重新验证。每次复制会写进审计日志（记下谁、哪一份），地址本身不入库、不入日志。
        {target ? `订阅：${subLabel(target)}` : ''}
      </p>
    </ActionModal>
  )
}

// ---------------------------------------------------------------------------
// 人工调账：POST v1/users/{id}/balance（reauth + 幂等 admin_user_balance_adjust）
// ---------------------------------------------------------------------------
export function BalanceForm({ user, onClose, onDone }: { user: UserDetail; onClose: () => void; onDone: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const [direction, setDirection] = useState<BalanceDirection>('plus')
  const [amount, setAmount] = useState('')
  const [reason, setReason] = useState('')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [confirming, setConfirming] = useState<number | null>(null)
  const [busy, setBusy] = useState(false)

  const check = () => {
    const cents = balanceCents(direction, amount)
    const local: Record<string, string> = {}
    if (cents === null) local.amount = '请填写大于 0 的金额，最多两位小数'
    if (reasonShort(reason)) local.reason = `原因至少 ${REASON_MIN} 个字`
    if (Object.keys(local).length) return setErrors(local)
    setConfirming(cents)
  }
  const submit = async () => {
    if (confirming === null) return
    const body = { amount: confirming, reason: reason.trim() }
    setBusy(true)
    try {
      const r = await api.post(`v1/users/${encodeURIComponent(user.id)}/balance`, balanceSchema, { body, idempotencyKey: intent.keyFor([user.id, body]) })
      intent.reset()
      toast(`余额已调整为 ${formatMoney(r.balance)}`)
      setConfirming(null)
      onDone()
      onClose()
    } catch (e) {
      if (endsIntent(e)) intent.reset()
      setConfirming(null)
      // 金额为 0 的 422 没有 fields；409 余额不足扣减
      if (isApiError(e, 'validation_failed') && Object.keys(e.fields).length === 0) setErrors({ amount: e.message })
      else fail(e, setErrors)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className={subsCss.balanceForm}>
      <Segmented
        size="sm"
        label="调整方向"
        options={[
          { value: 'plus', label: '增加' },
          { value: 'minus', label: '扣减' },
        ]}
        value={direction}
        onChange={setDirection}
      />
      <Input
        aria-label="调整金额（元）"
        placeholder="金额（元）"
        inputMode="decimal"
        mono
        value={amount}
        onChange={(e) => {
          setAmount(e.target.value)
          setErrors((f) => ({ ...f, amount: '' }))
        }}
        error={errors.amount || undefined}
        data-autofocus=""
      />
      {/* 原因原样显示在用户钱包的「人工调整」流水里（用户 10-21 定：不拆字段，标签写明） */}
      <Input
        aria-label="原因（用户能看到）"
        placeholder="原因（用户能看到）"
        value={reason}
        onChange={(e) => {
          setReason(e.target.value)
          setErrors((f) => ({ ...f, reason: '' }))
        }}
        error={errors.reason || undefined}
      />
      <div className={subsCss.balanceFormActions}>
        <Button size="sm" onClick={onClose}>
          取消
        </Button>
        <Button size="sm" variant="primary" onClick={check}>
          确认
        </Button>
      </div>
      <ActionModal
        open={confirming !== null}
        title="调整余额"
        busy={busy}
        confirm="确认调整"
        tone={confirming !== null && confirming < 0 ? 'danger' : 'primary'}
        onCancel={() => setConfirming(null)}
        onConfirm={() => void submit()}
      >
        <p className={css.dialogText}>
          {confirming !== null && confirming < 0 ? '扣减' : '增加'} {formatMoney(Math.abs(confirming ?? 0))}，余额 {formatMoney(user.balance)} → {formatMoney(user.balance + (confirming ?? 0))}。
        </p>
        <p className={css.dialogText}>原因：{reason.trim()}</p>
      </ActionModal>
    </div>
  )
}
