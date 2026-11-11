import { useState } from 'react'
import { formatBytes } from '../../../core/format'
import { useApi } from '../../../shell/runtime'
import { Button, Input, Modal, useToast } from '../../../ui'
import { useFailure } from '../../actions'
import { okSchema, type SubscriptionRow } from './api'
import { subName } from './model'
import { cycleTrafficView, parseSpeedKbps, parseTrafficGiB, speedView } from './overrides'
import { GiB } from './subEdit'
import css from './Users.module.css'

/** 已存的覆盖值折成输入框初值（GiB 去尾零；不限、跟随为空） */
const gibText = (bytes: number | null) => (bytes === null ? '' : String(Number((bytes / GiB).toFixed(3))))

/**
 * 改每期流量（长期覆盖）：POST v1/subscriptions/{id}/traffic-override（无幂等，同值后端不写审计）。
 * 本期上限当场改，之后每个新周期、续费后都照它；「恢复套餐默认」清掉覆盖。只给订阅套餐（菜单里一次性的灰着）。
 */
export function CycleTrafficDialog({ subscription, onClose, onDone }: { subscription: SubscriptionRow | null; onClose: () => void; onDone: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const [value, setValue] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  // 只认订阅 id 填初值（详情重拉对象会换新，不能因此清掉正在输入的值），同 DeviceLimitDialog
  const [openedFor, setOpenedFor] = useState<string | null>(null)
  const subId = subscription?.id ?? null
  if (subId !== openedFor) {
    setOpenedFor(subId)
    setValue(subscription?.traffic_override === 'limit' ? gibText(subscription.traffic_override_bytes) : '')
    setError(null)
  }
  if (!subscription) return null
  const s = subscription
  const view = cycleTrafficView(s)

  const send = async (mode: 'plan' | 'limit' | 'unlimited', bytes: number | null) => {
    setBusy(true)
    try {
      await api.post(`v1/subscriptions/${encodeURIComponent(s.id)}/traffic-override`, okSchema, { body: { mode, limit_bytes: bytes } })
      toast(mode === 'plan' ? '每期流量已恢复套餐默认' : mode === 'unlimited' ? '每期流量已改为不限' : `每期流量已改为 ${formatBytes(bytes!)}`)
      onDone()
      onClose()
    } catch (e) {
      fail(e, { fields: (f) => setError(Object.values(f)[0] ?? null) })
    } finally {
      setBusy(false)
    }
  }

  const submit = () => {
    const parsed = parseTrafficGiB(value)
    if ('error' in parsed) return setError(parsed.error)
    void send('limit', parsed.bytes)
  }

  return (
    <Modal
      open
      onClose={onClose}
      dismissible={!busy}
      size="sm"
      title="改每期流量"
      subtitle={subName(s)}
      footerStart={
        <>
          <Button size="dialog" variant="ghost" disabled={busy || s.traffic_override === 'unlimited'} onClick={() => void send('unlimited', null)}>
            不限
          </Button>
          <Button size="dialog" variant="ghost" disabled={busy || s.traffic_override === 'plan'} onClick={() => void send('plan', null)}>
            恢复套餐默认
          </Button>
        </>
      }
      actions={
        <>
          <Button size="dialog" onClick={onClose} disabled={busy}>
            取消
          </Button>
          <Button size="dialog" variant="primary" busy={busy} onClick={submit}>
            保存
          </Button>
        </>
      }
    >
      <p className={css.dialogText}>
        当前每期 {view.text}（{view.source === 'override' ? '已单独设置' : '跟套餐'}）· 套餐规定 {view.planText}
      </p>
      <p className={css.dialogText}>本期上限马上按新值改，已用不动；之后每个新周期、续费后都按这里，直到恢复套餐默认。</p>
      <Input
        label="每期流量（GiB）"
        inputMode="decimal"
        mono
        value={value}
        onChange={(e) => {
          setValue(e.target.value)
          setError(null)
        }}
        error={error ?? undefined}
        hint="0 到 10240 GiB；不限用左下角按钮"
        data-autofocus=""
      />
    </Modal>
  )
}

/**
 * 改限速（长期覆盖）：POST v1/subscriptions/{id}/speed-override（无幂等）。节点名单立即按新值下发；
 * 「不限」写 0，「恢复套餐默认」写 null。
 */
export function SpeedDialog({ subscription, onClose, onDone }: { subscription: SubscriptionRow | null; onClose: () => void; onDone: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const [value, setValue] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const [openedFor, setOpenedFor] = useState<string | null>(null)
  const subId = subscription?.id ?? null
  if (subId !== openedFor) {
    setOpenedFor(subId)
    const cur = subscription?.throttle_override_kbps ?? null
    setValue(cur !== null && cur > 0 ? String(cur / 1000) : '')
    setError(null)
  }
  if (!subscription) return null
  const s = subscription
  const view = speedView(s)

  const send = async (kbps: number | null) => {
    setBusy(true)
    try {
      await api.post(`v1/subscriptions/${encodeURIComponent(s.id)}/speed-override`, okSchema, { body: { throttle_kbps: kbps } })
      toast(kbps === null ? '限速已恢复套餐默认' : kbps === 0 ? '已改为不限速' : `限速已改为 ${kbps / 1000} Mbps`)
      onDone()
      onClose()
    } catch (e) {
      fail(e, { fields: (f) => setError(Object.values(f)[0] ?? null) })
    } finally {
      setBusy(false)
    }
  }

  const submit = () => {
    const parsed = parseSpeedKbps(value)
    if ('error' in parsed) return setError(parsed.error)
    void send(parsed.kbps)
  }

  return (
    <Modal
      open
      onClose={onClose}
      dismissible={!busy}
      size="sm"
      title="改限速"
      subtitle={subName(s)}
      footerStart={
        <>
          <Button size="dialog" variant="ghost" disabled={busy || s.throttle_override_kbps === 0} onClick={() => void send(0)}>
            不限速
          </Button>
          <Button size="dialog" variant="ghost" disabled={busy || s.throttle_override_kbps === null} onClick={() => void send(null)}>
            恢复套餐默认
          </Button>
        </>
      }
      actions={
        <>
          <Button size="dialog" onClick={onClose} disabled={busy}>
            取消
          </Button>
          <Button size="dialog" variant="primary" busy={busy} onClick={submit}>
            保存
          </Button>
        </>
      }
    >
      <p className={css.dialogText}>
        当前 {view.text}（{view.source === 'override' ? '已单独设置' : '跟套餐'}）· 套餐规定 {view.planText}
      </p>
      <p className={css.dialogText}>节点马上按新值限速；换套餐、续费后照样有效，直到恢复套餐默认。</p>
      <Input
        label="限速（Mbps）"
        inputMode="decimal"
        mono
        value={value}
        onChange={(e) => {
          setValue(e.target.value)
          setError(null)
        }}
        error={error ?? undefined}
        hint="0.001 到 10000 Mbps；不限速用左下角按钮"
        data-autofocus=""
      />
    </Modal>
  )
}
