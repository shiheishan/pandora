import { Popover as PopoverPrimitive } from '@base-ui/react/popover'
import { cn } from '@/lib/utils'

/**
 * 点开才显示的小浮层：补充说明、某一项的明细。Esc、点外面都收起，焦点回到触发按钮。
 * 浮层挂在 body 上，不被表格的滚动容器裁掉；原生 <dialog> 在顶层，弹窗里用时要把 container 指到那个 dialog，否则会被它盖住。
 * React 的事件照组件树冒泡：放在整行可点的表格里时，外面包一层 stopPropagation。
 * 浮层是 dialog，要有名字：里面放 PopoverTitle，没有标题的给 PopoverContent 传 aria-label。触发按钮的名字就用它上面看得见的字，不另写 aria-label。
 */
function Popover(props: PopoverPrimitive.Root.Props) {
  return <PopoverPrimitive.Root {...props} />
}

function PopoverTrigger(props: PopoverPrimitive.Trigger.Props) {
  return <PopoverPrimitive.Trigger data-slot="popover-trigger" {...props} />
}

function PopoverContent({
  className,
  align = 'start',
  side = 'bottom',
  sideOffset = 6,
  container,
  ...props
}: PopoverPrimitive.Popup.Props & Pick<PopoverPrimitive.Positioner.Props, 'align' | 'side' | 'sideOffset'> & Pick<PopoverPrimitive.Portal.Props, 'container'>) {
  return (
    <PopoverPrimitive.Portal container={container}>
      <PopoverPrimitive.Positioner align={align} side={side} sideOffset={sideOffset} collisionPadding={12} className="isolate z-50">
        <PopoverPrimitive.Popup
          data-slot="popover-content"
          className={cn(
            'flex w-72 max-w-[calc(100vw-24px)] flex-col gap-2 rounded-lg border border-border bg-popover p-3 text-label text-popover-foreground shadow-[var(--popover-shadow)] outline-hidden transition-opacity duration-(--motion-dur-fast) data-starting-style:opacity-0',
            className,
          )}
          {...props}
        />
      </PopoverPrimitive.Positioner>
    </PopoverPrimitive.Portal>
  )
}

function PopoverTitle({ className, ...props }: PopoverPrimitive.Title.Props) {
  return <PopoverPrimitive.Title data-slot="popover-title" className={cn('text-body font-semibold', className)} {...props} />
}

export { Popover, PopoverContent, PopoverTitle, PopoverTrigger }
