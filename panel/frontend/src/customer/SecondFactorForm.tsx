import { useRef, useState, type FormEvent } from 'react'
import { z } from 'zod'
import { isApiError } from '../core/api-error'
import { codeProblem, normalizeCode, SECOND_FACTOR_PATH, type SecondFactorChallenge } from '../core/second-factor'
import { useRuntime } from '../shell/runtime'
import { Input } from '../ui/Input'
import { FORM, LINE, LinkButton, SubpageHead } from './auth-ui'
import { CodeField } from './CodeField'
import { Btn } from './kit/Btn'

const tokenSchema = z.object({ access_token: z.string().min(1) })

const FALLBACK = '验证失败，请稍后重试'

/**
 * 两步验证登录的第二步（密码登录与邮件链接登录共用）：账号开了两步验证、第一步已过时，输入验证器上的动态码或一个恢复码。
 * 拿到凭证后才懒加载，不进登录页主包。凭证 5 分钟、最多试 5 次；过期或作废回 401，退回登录页并说明原因。
 */
export default function SecondFactorForm({ challenge, onBack }: { challenge: SecondFactorChallenge; onBack: (reason?: string) => void }) {
  const { api, tokens } = useRuntime()
  const [recovery, setRecovery] = useState(false)
  const [code, setCode] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const inputRef = useRef<HTMLInputElement>(null)

  const switchMode = () => {
    setRecovery((r) => !r)
    setCode('')
    setError(null)
  }

  const verify = async (value: string) => {
    if (busy) return
    const problem = codeProblem(value, recovery)
    if (problem) {
      setError(problem)
      inputRef.current?.focus()
      return
    }
    setBusy(true)
    setError(null)
    try {
      const body = { challenge: challenge.challenge, code: normalizeCode(value) }
      const out = await api.post(SECOND_FACTOR_PATH, tokenSchema, { auth: false, withCookies: true, body })
      tokens.set(out.access_token)
    } catch (err) {
      setBusy(false)
      // 凭证过期、试满 5 次、两步之间改了密码：只能从头登录
      if (isApiError(err) && err.status === 401) return onBack(err.message)
      // 422 的字段错误标在输入框；其余照服务端的话说。动态码清空重输（填满会自动提交），恢复码留着改
      setError(isApiError(err) ? (err.fields.code ?? err.message) : FALLBACK)
      if (!recovery) setCode('')
      inputRef.current?.focus()
    }
  }

  const submit = (event: FormEvent) => {
    event.preventDefault()
    void verify(code)
  }

  const change = (value: string) => {
    setCode(value)
    // 出错后清空也会走到这里：只有真输入了才收起错误
    if (value) setError(null)
  }

  return (
    <>
      <SubpageHead title="两步验证" onBack={() => onBack()}>
        {recovery ? '输入保存下来的一个恢复码，每个只能用一次。' : '输入验证器 App 上的 6 位动态码。'}
      </SubpageHead>
      <form className={FORM} onSubmit={submit} noValidate>
        {recovery ? (
          <Input
            ref={inputRef}
            label="恢复码"
            autoFocus
            autoComplete="off"
            maxLength={16}
            spellCheck={false}
            mono
            placeholder="xxxxx-xxxxx"
            value={code}
            onChange={(e) => change(e.target.value)}
            error={error ?? undefined}
            hint={LINE}
          />
        ) : (
          <CodeField ref={inputRef} label="动态码" value={code} onChange={change} onComplete={(v) => void verify(v)} error={error} />
        )}
        <Btn type="submit" full busy={busy}>
          验证并登录
        </Btn>
      </form>
      <p className="mt-4 text-center">
        <LinkButton onClick={switchMode}>{recovery ? '用验证器上的动态码' : '验证器不在身边？用恢复码'}</LinkButton>
      </p>
    </>
  )
}
