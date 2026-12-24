// 新密码的规则清单：满足一条勾一条，不用等提交才知道。做法取自 Shadcn UI Kit 的 password-input2；
// 放在 PasswordInput 的 hint 里，所以用行内元素。规则来自 core/password.ts，与后端同一套。
import { passwordChecks } from '../core/password'
import { Icon } from './kit/Icon'

export function PasswordRules({ password }: { password: string }) {
  const checks = passwordChecks(password)
  const rules = [
    { text: '至少 8 位', ok: checks.length },
    { text: '有字母和数字', ok: checks.mix },
  ]
  return (
    <span className="flex flex-wrap gap-x-4 gap-y-1">
      {rules.map((r) => (
        <span key={r.text} className={`inline-flex items-center gap-1.5 transition-colors ${r.ok ? 'text-success' : ''}`}>
          {r.ok ? <Icon name="check" size={16} /> : <span aria-hidden="true" className="mx-1 size-2 rounded-full border border-current" />}
          {r.text}
          <span className="sr-only">{r.ok ? '，已满足' : '，未满足'}</span>
        </span>
      ))}
    </span>
  )
}
