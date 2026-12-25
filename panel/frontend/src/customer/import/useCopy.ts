import { useEffect, useState } from 'react'
import { copyText } from '../../core/clipboard'

/** 复制订阅链接：成功 1.5 秒后按钮文字复原，失败一直留着让人手动选中 */
export function useCopy(link: string, onCopied?: () => void) {
  const [state, setState] = useState<'idle' | 'done' | 'failed'>('idle')
  useEffect(() => {
    if (state !== 'done') return
    const t = window.setTimeout(() => setState('idle'), 1500)
    return () => window.clearTimeout(t)
  }, [state])
  const copy = () =>
    void copyText(link).then((ok) => {
      setState(ok ? 'done' : 'failed')
      if (ok) onCopied?.()
    })
  return { state, copy }
}
