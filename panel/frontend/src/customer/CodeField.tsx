// 六位验证码：一格一位，粘贴整串（带空格也行）自动分格，填满时回调。底层是 Base UI 的 OTPField；
// 没用 shadcn 的 input-otp：那个库运行时往页面注入 <style>，入口页 CSP 不许。
import { OTPField } from '@base-ui/react/otp-field'
import { useId, type Ref } from 'react'

const LENGTH = 6

export function CodeField({
  label,
  value,
  onChange,
  onComplete,
  error,
  hint,
  autoFocus = true,
  ref,
}: {
  label: string
  value: string
  onChange: (code: string) => void
  /** 填满六位时：自动提交，或把光标带到下一项 */
  onComplete?: (code: string) => void
  error?: string | null
  hint?: string
  /** 出现时光标落在第一格；上面还有东西要先看（扫码）时给 false，手机上不弹键盘挡住 */
  autoFocus?: boolean
  /** 第一格 */
  ref?: Ref<HTMLInputElement>
}) {
  const id = useId()
  const message = error || hint
  return (
    <div data-slot="code-field" className="flex flex-col gap-2">
      <label htmlFor={id} className="text-label [line-height:inherit] text-(--label-color)">
        {label}
      </label>
      <OTPField.Root id={id} length={LENGTH} value={value} onValueChange={onChange} onValueComplete={onComplete} aria-describedby={message ? `${id}-message` : undefined} className="flex gap-2">
        {Array.from({ length: LENGTH }, (_, i) => (
          <OTPField.Input
            key={i}
            ref={i === 0 ? ref : undefined}
            autoFocus={autoFocus && i === 0}
            aria-label={i === 0 ? undefined : `第 ${i + 1} 位`}
            aria-invalid={error ? true : undefined}
            className="h-12.5 w-0 min-w-0 flex-1 rounded-lg border border-(--control-border-color) bg-transparent text-center text-heading tabular-nums transition-colors outline-none focus:border-ring focus:ring-3 focus:ring-ring/25 aria-invalid:border-destructive"
          />
        ))}
      </OTPField.Root>
      {/* 没有提示时也占着这一行：报错出来时下面的不挪 */}
      <span id={`${id}-message`} role={error ? 'alert' : undefined} className={`min-h-[1lh] text-label [line-height:inherit] ${error ? 'text-destructive' : 'text-muted-foreground'}`}>
        {message}
      </span>
    </div>
  )
}
