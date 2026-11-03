import { type MenuEntry } from '../../../ui'
import { useInvalidateUsers, type UserDetail } from './api'
import { RevealDialog, ResetPasswordDialog, RotateDialog, StatusDialog } from './dialogs'
import { currentSubscription } from './model'
import { ResetTrafficDialog } from './SubEditDialogs'
import { DeleteDialog, EmailDialog, NoteDialog, ReferrerDialog } from './UserEditDialogs'

// ---------------------------------------------------------------------------
// 用户详情页头的「更多操作」菜单：把原来散在右栏小链接、资料页底部处置区、订阅表菜单里的账号级操作
// 收在一处，顺序是 资料 → 订阅 → 账号处置（危险的放最后、红字）。
// 对话框是原来就有的那些，这里只负责按菜单选了什么挂哪一个。
// ---------------------------------------------------------------------------
export type UserDialogKey = 'email' | 'note' | 'referrer' | 'password' | 'status' | 'delete' | 'reveal' | 'rotate' | 'resetTraffic'

const NO_SUB = '这个用户没有订阅'

export function userMenuEntries(d: UserDetail, open: (key: UserDialogKey) => void): MenuEntry[] {
  const hasSub = currentSubscription(d.subscriptions) !== undefined
  const item = (key: UserDialogKey, label: string, extra: { danger?: boolean; disabled?: boolean; hint?: string } = {}): MenuEntry => ({
    kind: 'item',
    key,
    label,
    onSelect: () => open(key),
    ...extra,
  })
  const subOnly = (key: UserDialogKey, label: string) => item(key, label, hasSub ? {} : { disabled: true, hint: NO_SUB })
  const disabled = d.status === 'suspended' || d.status === 'banned'
  return [
    item('email', '修改邮箱'),
    item('note', '显示名与备注'),
    item('referrer', '修改邀请人'),
    item('password', '重置登录密码'),
    { kind: 'separator', key: 'sep-sub' },
    subOnly('reveal', '复制订阅链接'),
    subOnly('rotate', '重置订阅链接'),
    subOnly('resetTraffic', '重置流量'),
    { kind: 'separator', key: 'sep-account' },
    item('status', disabled ? '启用账号' : '禁用账号'),
    // 管理员账号不给注销（与原资料页一致）
    ...(d.is_admin ? [] : [item('delete', '注销账号', { danger: true })]),
  ]
}

/** 菜单选中的那一个对话框；dialog 为 null 时什么都不挂 */
export function UserDialogs({ d, dialog, onClose }: { d: UserDetail; dialog: UserDialogKey | null; onClose: () => void }) {
  const invalidate = useInvalidateUsers()
  if (dialog === null) return null
  const done = () => void invalidate()
  const sub = currentSubscription(d.subscriptions)
  switch (dialog) {
    case 'email':
      return <EmailDialog user={d} open onClose={onClose} onDone={done} />
    case 'note':
      return <NoteDialog user={d} open onClose={onClose} onDone={done} />
    case 'referrer':
      return <ReferrerDialog user={d} open onClose={onClose} onDone={done} />
    case 'password':
      return <ResetPasswordDialog user={d} open onClose={onClose} />
    case 'status':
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
