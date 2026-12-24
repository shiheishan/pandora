import { useState } from 'react'
import { failureText } from '../../../core/error-ref'
import { useToast } from '../../../ui'
import type { Naming } from '../common/purchase'
import type { Subscription } from '../common/subscriptions'
import { movedTo, orderBy } from './logic'
import { useSaveOrder } from './queries'

/**
 * 几份的先后。拖着的时候、保存还没回来的时候先按新顺序画（draft），列表换成新顺序后 draft 自己消失；
 * 存不上就退回原来的顺序并说一声。
 */
export function useOrder(saved: readonly Subscription[], naming: Naming) {
  const save = useSaveOrder()
  const toast = useToast()
  const [draft, setDraft] = useState<readonly string[] | null>(null)
  const held = draft ? orderBy(saved, draft) : saved
  const before = saved.map((s) => s.id)
  // 列表已经是这个顺序了，草稿用完
  if (draft && held.map((s) => s.id).join() === before.join()) setDraft(null)

  const store = (ids: string[], message: string, undo?: string[]) => {
    setDraft(ids)
    save.mutate(ids, {
      onSuccess: () => toast(message, 'ok', undo && { action: { label: '撤销', onClick: () => store(undo, '已恢复原来的顺序') } }),
      onError: (e) => {
        setDraft(null)
        toast(failureText(e, '顺序没存上，请稍后再试'), 'danger')
      },
    })
  }

  const drop = (ids: string[], moved: string) => {
    // 拖了一圈又放回原处：不用存
    if (ids.join() === before.join()) return setDraft(null)
    const sub = saved.find((s) => s.id === moved)
    store(ids, `${sub ? `「${naming.sn(sub)}」` : ''}排到第 ${ids.indexOf(moved) + 1} 个`, before)
  }

  return {
    held,
    drag: setDraft,
    drop,
    toFront: (id: string) => {
      const next = movedTo(before, id, 0)
      if (next) drop(next, id)
    },
  }
}
