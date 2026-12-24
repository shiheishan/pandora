// 注册的邮箱框：不列可用后缀，输入 @ 后给补全，输完在标签右边说支持、在框下说不支持。
// 补全用 Base UI 的 Autocomplete（方向键、回车、读屏都由它管），列表样式取自 ReUI 的 autocomplete。
import { Autocomplete } from '@base-ui/react/autocomplete'
import { useState, type Ref } from 'react'
import { Input } from '../ui/Input'
import { LinkButton } from './auth-ui'
import { emailSupport, suggestEmails } from './email-suffix'

export function EmailField({
  value,
  onChange,
  suffixes,
  error,
  ref,
}: {
  value: string
  onChange: (email: string) => void
  /** 后台设的后缀白名单；空表示都行 */
  suffixes: readonly string[]
  /** 提交后的错误，盖过不支持的提示 */
  error?: string
  ref?: Ref<HTMLInputElement>
}) {
  const [left, setLeft] = useState(false)
  const [listed, setListed] = useState(false)
  const [open, setOpen] = useState(false)
  const support = emailSupport(value, suffixes, left)
  const items = suggestEmails(value, suffixes)

  const unsupported = support.state === 'unsupported' && (
    <>
      不支持 <b className="font-semibold break-all">{support.domain}</b>，换一个邮箱。
      {listed ? <span className="mt-1 block text-muted-foreground">支持 {suffixes.join('、')}</span> : <LinkButton onClick={() => setListed(true)}>看看支持哪些</LinkButton>}
    </>
  )

  return (
    // 没有可补全的就关掉：弹层开着时页面其余部分对读屏是隐藏的，空着也不能留着
    <Autocomplete.Root items={items} mode="none" value={value} onValueChange={onChange} open={open && items.length > 0} onOpenChange={setOpen} autoHighlight>
      <Autocomplete.Input
        ref={ref}
        onFocus={() => setLeft(false)}
        onBlur={() => setLeft(true)}
        render={
          <Input label="邮箱" type="email" autoComplete="email" status={support.state === 'ok' ? '支持这个邮箱' : ''} error={error || unsupported || undefined} />
        }
      />
      <Autocomplete.Portal>
        <Autocomplete.Positioner sideOffset={6} className="z-50 outline-none">
          <Autocomplete.Popup
            data-slot="email-suggestions"
            className="w-(--anchor-width) origin-(--transform-origin) rounded-lg bg-popover p-1 text-popover-foreground shadow-md ring-1 ring-foreground/10 transition-[scale,opacity] data-ending-style:opacity-0 data-starting-style:scale-98 data-starting-style:opacity-0"
          >
            <Autocomplete.List aria-label="补全地址">
              {(email: string) => (
                <Autocomplete.Item key={email} value={email} className="flex min-h-11 cursor-pointer items-center rounded-md px-3 text-body outline-none select-none data-highlighted:bg-accent">
                  <span className="truncate text-muted-foreground">{email.slice(0, email.lastIndexOf('@'))}</span>
                  <span className="flex-none font-medium">{email.slice(email.lastIndexOf('@'))}</span>
                </Autocomplete.Item>
              )}
            </Autocomplete.List>
          </Autocomplete.Popup>
        </Autocomplete.Positioner>
      </Autocomplete.Portal>
    </Autocomplete.Root>
  )
}
