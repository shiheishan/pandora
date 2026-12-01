import { memo, useEffect, useRef, useState, type MouseEvent, type ReactNode, type SyntheticEvent } from 'react'

/** <dialog> 上声明的过渡里最长的一段（毫秒）；没有过渡（样式没加载、不支持）时为 0 */
function exitDuration(dialog: HTMLElement): number {
  const parse = (v: string) => (v.trim().endsWith('ms') ? parseFloat(v) : parseFloat(v) * 1000) || 0
  const style = getComputedStyle(dialog)
  const durations = style.transitionDuration.split(',').map(parse)
  const delays = style.transitionDelay.split(',').map(parse)
  return Math.max(0, ...durations.map((d, i) => d + (delays[i] ?? 0)))
}

export function useModalDialog(open: boolean, onClose: () => void, dismissible: boolean) {
  const ref = useRef<HTMLDialogElement>(null)
  // 退场（D3）：open 变 false 后面板内容先不卸载，等 <dialog> 的淡出与面板的位移过渡播完再卸，
  // 这段时间里内容冻结在关闭前的样子（见 Frozen），调用方关闭时清掉的数据不会让面板先变空。
  // 按「prop 变了就在渲染里调整 state」的写法记上一次的 open，不在 effect 里同步 setState。
  const [lastOpen, setLastOpen] = useState(open)
  const [closing, setClosing] = useState(false)
  if (open !== lastOpen) {
    setLastOpen(open)
    setClosing(!open)
  }

  useEffect(() => {
    const dialog = ref.current
    if (!dialog) return
    if (open && !dialog.open) {
      dialog.showModal()
      // 初始焦点：浏览器默认落在第一个可聚焦元素上（常是「取消」），而且会画出键盘焦点圈。
      // 改成落在调用方标了 data-autofocus 的元素（如密码框），否则落在面板本身。
      const target = dialog.querySelector<HTMLElement>('[data-autofocus]') ?? dialog.querySelector<HTMLElement>('[data-dialog-panel]')
      target?.focus()
    }
    // 立刻 close()：焦点归还、页面解除 inert；画面上的淡出由 CSS 的 allow-discrete 过渡接着播
    if (!open && dialog.open) dialog.close()
  }, [open])

  // 退场播完再卸载内容；时长取 <dialog> 上声明的过渡（动效令牌，减少动效时更短），没有过渡就下一拍卸载
  useEffect(() => {
    const dialog = ref.current
    if (!closing || !dialog) return
    const timer = window.setTimeout(() => setClosing(false), exitDuration(dialog))
    return () => window.clearTimeout(timer)
  }, [closing])

  // 卸载时如果还开着，关掉它，否则页面会一直处于 inert
  useEffect(() => {
    const dialog = ref.current
    return () => {
      if (dialog?.open) dialog.close()
    }
  }, [])

  return {
    ref,
    /** 面板内容是否挂着：开着或正在退场 */
    mounted: open || closing,
    // Esc：浏览器默认会直接关闭 <dialog>，这里拦下来交给调用方决定（受控）
    onCancel: (event: SyntheticEvent<HTMLDialogElement>) => {
      event.preventDefault()
      if (dismissible) onClose()
    },
    // <dialog> 铺满视口，面板之外的区域就是遮罩：点在 dialog 自身上即点在遮罩上
    onClick: (event: MouseEvent<HTMLDialogElement>) => {
      if (dismissible && event.target === event.currentTarget) onClose()
    },
  }
}

/**
 * 退场期间冻结面板内容：frozen 为真时跳过重渲染，留着关闭前最后一次的输出。
 * 只挡住来自父组件的 props 变化；内容自己订阅的 context、查询变了仍会重渲染（退场只有一两百毫秒，可以接受）。
 */
export const Frozen = memo(
  function Frozen({ children }: { frozen: boolean; children: ReactNode }) {
    return children
  },
  (_prev, next) => next.frozen,
)
