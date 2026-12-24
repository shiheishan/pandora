import { ArrowRight01Icon } from '@hugeicons-pro/core-stroke-rounded'
import { HugeiconsIcon } from '@hugeicons/react'
import { cn } from '@/lib/utils'
import { href } from '../../../core/router'
import { modulePath } from '../../modules'
import { requiredLeft } from '../setup/logic'
import { useSetupChecklist } from '../setup/queries'

// 页头右侧的一个链接：清单里还有没做完的必做 / 建议项时出现，指向「上线清单」；读不到或都做完了就不画。
export function SetupHint() {
  const { data } = useSetupChecklist()
  if (!data) return null
  const left = data.total - data.done
  if (left <= 0) return null
  const required = requiredLeft(data)
  return (
    <a
      href={href(modulePath('system', 'setup'))}
      className={cn(
        'max-sm:order-last max-sm:self-start max-sm:[overflow-anchor:none] inline-flex h-8 items-center gap-1 rounded-md border px-2.5 text-label transition-colors duration-(--motion-dur-fast) focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring',
        required > 0 ? 'border-warn-line bg-warn-soft text-warn' : 'border-border text-muted-foreground hover:text-foreground',
      )}
    >
      上线清单还差 {left} 项{required > 0 ? `，${required} 项必做` : ''}
      <HugeiconsIcon icon={ArrowRight01Icon} size={14} strokeWidth={1.8} aria-hidden="true" />
    </a>
  )
}
