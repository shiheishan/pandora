import type { ReactNode } from 'react'
import { HugeiconsIcon } from '@hugeicons/react'
import { HelpCircleIcon } from '@hugeicons-pro/core-stroke-rounded'
import { Popover, PopoverContent, PopoverTitle, PopoverTrigger } from './popover'

/**
 * 规则类说明的收纳处：列名、标题旁一个问号，点开才看（设计规范第 8 节：长说明不常驻在页面上）。
 * 点开而不是悬停：手机上没有悬停，键盘也打得开。
 */
export function HelpTip({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Popover>
      <PopoverTrigger
        aria-label={`${title}说明`}
        className="inline-flex size-6 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-colors outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring data-popup-open:text-foreground"
      >
        <HugeiconsIcon icon={HelpCircleIcon} size={16} strokeWidth={1.6} aria-hidden="true" />
      </PopoverTrigger>
      <PopoverContent>
        <PopoverTitle>{title}</PopoverTitle>
        {children}
      </PopoverContent>
    </Popover>
  )
}
