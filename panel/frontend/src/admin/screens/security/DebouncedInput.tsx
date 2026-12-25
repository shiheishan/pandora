import { Input, useTypedText } from '../../../ui'

/**
 * 筛选输入框：停手 300ms 后回写地址；地址被外部改了（前进后退、从别的页面带筛选跳进来）跟着地址走；
 * 输入法拼字期间不回写，选完字才算（与 SearchField 同一份 useTypedText）
 */
export function DebouncedInput({
  value,
  onChange,
  placeholder,
  label,
  'aria-label': ariaLabel,
  mono,
  fieldClassName,
}: {
  value: string
  onChange: (text: string) => void
  placeholder: string
  /** 可见标签（放在「筛选」浮层里时给）；没有它就必须给 aria-label */
  label?: string
  'aria-label'?: string
  mono?: boolean
  fieldClassName?: string
}) {
  const typed = useTypedText(value, onChange, 300)
  const commit = () => {
    if (typed.value !== value) onChange(typed.value)
  }
  return (
    <Input
      size={label ? undefined : 'sm'}
      mono={mono}
      label={label}
      aria-label={ariaLabel}
      fieldClassName={fieldClassName}
      placeholder={placeholder}
      {...typed}
      // 填完马上关浮层时停手的 300ms 还没到，先回写，免得刚填的丢了。点外面走失焦；
      // Esc 直接把输入框卸掉、收不到失焦，单独接（输入法拼字时的 Esc 是取消拼字，不算）
      onBlur={commit}
      onKeyDown={(e) => {
        if (e.key === 'Escape' && !e.nativeEvent.isComposing) commit()
      }}
    />
  )
}
