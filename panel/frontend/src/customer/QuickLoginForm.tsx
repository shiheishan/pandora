// 用另一台已登录的设备登录：手机扫那台设备上的二维码；电脑没法扫，直接给粘贴框
import { useState, type FormEvent } from 'react'
import { useRuntime } from '../shell/runtime'
import { Input } from '../ui/Input'
import { consumeQuickLogin, message } from './auth-requests'
import { FORM, FormError, LINE, LinkButton, SubpageHead } from './auth-ui'
import { quickLoginTokenFromInput } from './entry-links'
import { Btn } from './kit/Btn'

export default function QuickLoginForm({ initialError, onBack }: { initialError: string | null; onBack: () => void }) {
  const { api, tokens } = useRuntime()
  const [canScan] = useState(() => window.matchMedia('(pointer: coarse)').matches)
  const [paste, setPaste] = useState(!canScan)
  const [value, setValue] = useState('')
  const [error, setError] = useState<string | null>(initialError)
  const [busy, setBusy] = useState(false)

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    const token = quickLoginTokenFromInput(value)
    if (!token) return setError('请粘贴完整的登录链接')
    setBusy(true)
    setError(null)
    try {
      await consumeQuickLogin(api, tokens, token)
    } catch (err) {
      setError(message(err, '登录失败，请稍后重试'))
      setBusy(false)
    }
  }

  return (
    <>
      <SubpageHead title="用其他设备登录" onBack={onBack}>
        在已登录的设备上打开 <b>账号安全 → 在新设备上登录</b>，{paste ? '把那里的登录链接粘贴到下面。' : '用这台手机的相机扫屏幕上的二维码。'}
      </SubpageHead>
      {paste ? (
        <form className={FORM} onSubmit={submit} noValidate>
          <Input
            label="登录链接"
            placeholder="粘贴链接"
            mono
            autoFocus
            autoComplete="off"
            spellCheck={false}
            value={value}
            onChange={(e) => {
              setValue(e.target.value)
              setError(null)
            }}
            error={error ?? undefined}
            hint={LINE}
          />
          <Btn type="submit" full busy={busy}>
            登录
          </Btn>
        </form>
      ) : (
        <div className="mt-4 flex flex-col items-start gap-3">
          <LinkButton onClick={() => setPaste(true)}>扫不了？粘贴链接</LinkButton>
          <FormError>{error}</FormError>
        </div>
      )}
    </>
  )
}
