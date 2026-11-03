import { useState } from 'react'
import { isApiError } from '../../../core/api'
import { useApi } from '../../../shell/runtime'
import { Input, Segmented, Select, TextArea, useToast } from '../../../ui'
import { useFailure } from '../../actions'
import { okSchema, statusSetSchema, userDeletedSchema, useInvalidateUsers, useUser, useUserGroups, type UserRow } from './api'
import { ActionModal, RevealDialog, RotateDialog, StatusDialog } from './dialogs'
import { assignableGroups, currentSubscription, groupOptionLabel, REASON_MAX, REASON_MIN, userLabel } from './model'
import { BULK_LABEL, bulkPlan, outcomeSummary, runBulk, type BulkKind, type RowActionKey } from './rowActions'
import { ResetTrafficDialog } from './SubEditDialogs'
import { DeleteDialog } from './UserEditDialogs'
import css from './Users.module.css'

// ---------------------------------------------------------------------------
// 行菜单里要弹对话框的几项（启用 / 禁用、注销、复制与重置订阅链接、重置流量）：
// 对话框原来都是详情页用的、要完整的用户详情，所以这里点了才按 id 取一次详情，取到再挂对应的那一个。
// ---------------------------------------------------------------------------
export type DialogAction = Extract<RowActionKey, 'disable' | 'enable' | 'delete' | 'reveal' | 'rotate' | 'resetTraffic'>

export interface RowTarget {
  id: string
  action: DialogAction
}

export function RowActionHost({ target, onClose }: { target: RowTarget | null; onClose: () => void }) {
  const detail = useUser(target?.id ?? null)
  const invalidate = useInvalidateUsers()
  const d = target ? detail.data : undefined
  if (!target || !d) return null
  const done = () => void invalidate()
  const sub = currentSubscription(d.subscriptions)
  switch (target.action) {
    case 'disable':
    case 'enable':
      return <StatusDialog user={d} open onClose={onClose} onDone={done} />
    case 'delete':
      return <DeleteDialog user={d} open onClose={onClose} onDone={done} />
    case 'reveal':
      return <RevealDialog user={d} subscriptionId={sub?.id ?? null} open onClose={onClose} />
    case 'rotate':
      return <RotateDialog user={d} subscriptionId={sub?.id ?? null} open onClose={onClose} onDone={done} />
    case 'resetTraffic':
      return <ResetTrafficDialog user={d} subscription={sub ?? null} onClose={onClose} onDone={done} />
  }
}

// ---------------------------------------------------------------------------
// 批量：对列表里勾选的人逐个调现有的单用户接口（并发 3），做完汇总成功、跳过、失败。
// 不另开后端批量接口：每一次仍走原来的审计、二次认证与校验；后端拒绝的（自己、最后一个管理员、有未打款提现）计入失败并写原因。
// ---------------------------------------------------------------------------
const reasonProblem = (reason: string, required: boolean): string | null => {
  const n = [...reason.trim()].length
  if (n === 0) return required ? '请填写原因，会写进审计' : null
  if (n < REASON_MIN) return `原因至少 ${REASON_MIN} 个字`
  if (n > REASON_MAX) return `原因最多 ${REASON_MAX} 个字`
  return null
}

const CONFIRM_WORD = '注销'

export function BulkDialog({
  kind,
  rows,
  onClose,
  onDone,
}: {
  kind: BulkKind | null
  rows: readonly UserRow[]
  onClose: () => void
  onDone: () => void
}) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const groups = useUserGroups()
  const [target, setTarget] = useState<'suspended' | 'banned'>('suspended')
  const [reason, setReason] = useState('')
  const [group, setGroup] = useState('')
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  if (kind === null) return null
  const plan = bulkPlan(rows, kind)
  const need = kind === 'delete' || kind === 'disable'
  const groupOptions = assignableGroups(groups.data ?? []).map((g) => ({ value: g.id, label: groupOptionLabel(g) }))

  const close = () => {
    setReason('')
    setGroup('')
    setConfirm('')
    setError(null)
    onClose()
  }

  const requestFor = (u: UserRow): Promise<unknown> => {
    const id = encodeURIComponent(u.id)
    switch (kind) {
      case 'disable':
        return api.post(`v1/users/${id}/status`, statusSetSchema, { body: { status: target, reason: reason.trim() } })
      case 'enable':
        return api.post(`v1/users/${id}/status`, statusSetSchema, { body: { status: 'active', reason: reason.trim() } })
      case 'group':
        return api.post(`v1/users/${id}/group`, okSchema, { body: { group_id: group } })
      case 'delete':
        return api.post(`v1/users/${id}/delete`, userDeletedSchema, { body: { reason: reason.trim() } })
    }
  }

  const submit = async () => {
    const problem = kind === 'group' ? null : reasonProblem(reason, need)
    if (problem) return setError(problem)
    if (kind === 'delete' && confirm.trim() !== CONFIRM_WORD) return setError(`请输入「${CONFIRM_WORD}」确认`)
    setBusy(true)
    try {
      const outcome = await runBulk(
        plan.todo,
        async (u) => {
          await requestFor(u)
        },
        userLabel,
        (e) => (isApiError(e) ? e.message : '失败'),
      )
      const sum = outcomeSummary(kind, outcome, plan.skipped.length)
      toast(sum.text, sum.tone)
      close()
      onDone()
    } catch (e) {
      fail(e)
    } finally {
      setBusy(false)
    }
  }

  const n = plan.todo.length
  const title = `${BULK_LABEL[kind]} ${n} 个用户？`
  const skipNote = plan.skipped.length > 0 ? `另有 ${plan.skipped.length} 个不适用，会自动跳过。` : ''
  return (
    <ActionModal
      open
      title={title}
      busy={busy}
      confirm={kind === 'disable' ? (target === 'banned' ? '封禁' : '停用') : BULK_LABEL[kind]}
      tone={kind === 'enable' || kind === 'group' ? 'primary' : 'danger'}
      disabled={
        n === 0 ||
        (kind === 'group' && groups.isPending) ||
        // 不可撤销的注销：原因与确认词都填对才能点
        (kind === 'delete' && (confirm.trim() !== CONFIRM_WORD || reasonProblem(reason, true) !== null))
      }
      onCancel={close}
      onConfirm={() => void submit()}
    >
      {n === 0 ? (
        <p className={css.dialogText}>勾选的用户里没有能{BULK_LABEL[kind]}的。{skipNote}</p>
      ) : (
        <>
          <p className={css.dialogText}>
            {kind === 'disable' && '立即生效：他们的全部登录会话失效，节点马上断开，套餐不能再用（到期时间照常走，不顺延）。'}
            {kind === 'enable' && '他们可以重新登录，没到期的套餐恢复可用（停用期间的时间不补）。'}
            {kind === 'group' && '把他们移到所选的用户组；选「未分组」就是移出分组。'}
            {kind === 'delete' && '匿名化资料并永久停用，停掉全部订阅；订单与账本保留。有已批准还没标记打款的提现的账号会失败。不可撤销。'}
            {skipNote && ` ${skipNote}`}
          </p>
          <p className={css.dialogText}>
            名单：{plan.todo.slice(0, 5).map(userLabel).join('、')}
            {n > 5 ? ` 等 ${n} 个` : ''}
          </p>
          {kind === 'disable' && (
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
          {kind === 'group' && (
            <Select
              size="sm"
              label="用户组"
              emptyOption="未分组（默认）"
              options={groupOptions}
              value={group}
              onChange={(e) => setGroup(e.target.value)}
            />
          )}
          {kind !== 'group' && (
            <TextArea
              label={need ? '原因' : '原因（选填）'}
              rows={2}
              value={reason}
              onChange={(e) => {
                setReason(e.target.value)
                setError(null)
              }}
              error={error && !error.includes(CONFIRM_WORD) ? error : undefined}
              hint="只写进审计日志，用户看不到"
            />
          )}
          {kind === 'delete' && (
            <Input
              label={`输入「${CONFIRM_WORD}」确认`}
              autoComplete="off"
              value={confirm}
              onChange={(e) => {
                setConfirm(e.target.value)
                setError(null)
              }}
              error={error?.includes(CONFIRM_WORD) ? error : undefined}
            />
          )}
        </>
      )}
    </ActionModal>
  )
}
