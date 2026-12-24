import { useEffect, useRef, useState } from 'react'
import { useToast } from '../../ui'

/**
 * 保存前要先弹确认框的表单用：save 里 `if (!(await confirm.ask())) return false`，确认框的取消 / 确认调 `settle`。
 * 等着的时候表单被换掉（别人刚改了同一份设置，按版本重建）按取消算：没人回话的话，整页的保存条会一直停在「保存中」
 */
export function useSaveConfirm() {
  const toast = useToast()
  const pending = useRef<((ok: boolean) => void) | null>(null)
  const [asking, setAsking] = useState(false)
  const settle = (ok: boolean) => {
    pending.current?.(ok)
    pending.current = null
    setAsking(false)
  }
  const notify = useRef(toast)
  useEffect(() => {
    notify.current = toast
  }, [toast])
  useEffect(
    () => () => {
      if (!pending.current) return
      pending.current(false)
      pending.current = null
      notify.current('这份设置刚被改过，没有保存；请对着新的值再改')
    },
    [],
  )
  const ask = () =>
    new Promise<boolean>((resolve) => {
      pending.current = resolve
      setAsking(true)
    })
  return { asking, ask, settle }
}
