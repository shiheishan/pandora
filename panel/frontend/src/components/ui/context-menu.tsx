import { ContextMenu as ContextMenuPrimitive } from '@base-ui/react/context-menu'
import { cn } from '@/lib/utils'

/**
 * 右键菜单：鼠标右键、触屏长按 500ms、键盘的菜单键或 Shift+F10 打开，出现在指针旁边。Esc、点外面收起。
 * 一片区域共用一个：Trigger 包住整片，在它的 onContextMenu、onTouchStart 里认出点的是哪一条；不该出菜单的地方调 event.preventBaseUIHandler()。
 * 它没有看得见的入口，只放在大家本来就会右键、长按的东西上（对话消息）；列表行用一直看得见的「⋯」（row-menu.tsx）。
 */
function ContextMenu(props: ContextMenuPrimitive.Root.Props) {
  return <ContextMenuPrimitive.Root {...props} />
}

function ContextMenuTrigger(props: ContextMenuPrimitive.Trigger.Props) {
  return <ContextMenuPrimitive.Trigger data-slot="context-menu-trigger" {...props} />
}

function ContextMenuContent({ className, ...props }: ContextMenuPrimitive.Popup.Props) {
  return (
    <ContextMenuPrimitive.Portal>
      <ContextMenuPrimitive.Positioner collisionPadding={8} className="isolate z-50">
        <ContextMenuPrimitive.Popup
          data-slot="context-menu-content"
          className={cn(
            'min-w-36 rounded-md border border-border bg-popover p-1 text-body text-popover-foreground shadow-[var(--popover-shadow)] outline-hidden transition-opacity duration-(--motion-dur-fast) select-none data-starting-style:opacity-0',
            className,
          )}
          {...props}
        />
      </ContextMenuPrimitive.Positioner>
    </ContextMenuPrimitive.Portal>
  )
}

function ContextMenuItem({ className, danger = false, ...props }: ContextMenuPrimitive.Item.Props & { danger?: boolean }) {
  return (
    <ContextMenuPrimitive.Item
      data-slot="context-menu-item"
      className={cn(
        'flex h-8 cursor-pointer items-center gap-2 rounded-sm px-2 outline-hidden data-highlighted:bg-sunken pointer-coarse:h-11 pointer-coarse:px-3',
        danger && 'text-destructive',
        className,
      )}
      {...props}
    />
  )
}

export { ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuTrigger }
