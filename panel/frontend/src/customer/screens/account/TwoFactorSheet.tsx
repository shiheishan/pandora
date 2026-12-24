import { useState, type FormEvent } from 'react'
import { isApiError } from '../../../core/api-error'
import { saveFile } from '../../../core/download'
import { failureText } from '../../../core/error-ref'
import { codeProblem, normalizeCode } from '../../../core/second-factor'
import { groupSecret, recoveryCodesFilename, recoveryCodesText } from '../../../core/two-factor'
import { HoldButton, Input, PasswordInput, Skeleton, useToast } from '../../../ui'
import { Btn, Sheet } from '../../kit'
import { useSiteName } from '../../appearance'
import { CodeField } from '../../CodeField'
import { useCustomerMe } from '../../queries'
import { copyText } from '../../../core/clipboard'
import css from './Account.module.css'
import { type useBeginTwoFactor, useDisableTwoFactor, useEnableTwoFactor, useRegenerateRecoveryCodes, useTwoFactor } from './queries'
import { twoFactorLead } from './logic'

type Step =
  | { kind: 'setup' }
  | { kind: 'manage' }
  | { kind: 'confirm'; action: 'disable' | 'regenerate' }
  | { kind: 'codes'; codes: string[]; regenerated: boolean }

type Begin = ReturnType<typeof useBeginTwoFactor>

/**
 * 账号安全「两步验证」：没开时一屏做完扫码与输码，再存恢复码；开着时先看状态，再选重新生成恢复码或关闭。
 * 每次打开重新挂载（`open` 为假时不渲染），步骤与输入不跨次保留。
 * 密钥由打开弹层的那次点击签发（`begin` 在页面上）：再签发一次旧密钥就作废，不能放进 effect。
 */
export function TwoFactorSheet({ open, enabled, begin, onClose }: { open: boolean; enabled: boolean; begin: Begin; onClose: () => void }) {
  return open ? <TwoFactorFlow enabled={enabled} begin={begin} onClose={onClose} /> : null
}

function TwoFactorFlow({ enabled, begin, onClose }: { enabled: boolean; begin: Begin; onClose: () => void }) {
  const [step, setStep] = useState<Step>({ kind: enabled ? 'manage' : 'setup' })
  switch (step.kind) {
    case 'setup':
      return <SetupStep begin={begin} onClose={onClose} onEnabled={(codes) => setStep({ kind: 'codes', codes, regenerated: false })} />
    case 'codes':
      return <CodesStep codes={step.codes} regenerated={step.regenerated} onClose={onClose} />
    case 'confirm':
      return (
        <ConfirmStep
          action={step.action}
          onClose={onClose}
          onBack={() => setStep({ kind: 'manage' })}
          onRegenerated={(codes) => setStep({ kind: 'codes', codes, regenerated: true })}
        />
      )
    default:
      return <ManageStep onClose={onClose} onPick={(action) => setStep({ kind: 'confirm', action })} />
  }
}

/** 扫码与输码在同一屏（Retool、Basecamp、YNAB 的做法），扫不了的用下面的密钥 */
function SetupStep({ begin, onClose, onEnabled }: { begin: Begin; onClose: () => void; onEnabled: (codes: string[]) => void }) {
  const toast = useToast()
  const enable = useEnableTwoFactor()
  const [code, setCode] = useState('')
  const [error, setError] = useState<string | null>(null)
  const setup = begin.data

  async function copySecret(secret: string) {
    const ok = await copyText(secret)
    toast(ok ? '密钥已复制' : '复制失败，请手动选择', ok ? undefined : 'danger')
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    const problem = codeProblem(code, false)
    if (problem) return setError(problem)
    setError(null)
    enable.mutate(normalizeCode(code), {
      onSuccess: (out) => onEnabled(out.recovery_codes),
      // 422 落在输入框；409（别的标签页已开启、密钥过期）与 5xx 写原因
      onError: (err) => setError((isApiError(err) ? err.fields.code : undefined) ?? failureText(err, '开启失败，请稍后重试')),
    })
  }

  return (
    <Sheet
      open
      onClose={onClose}
      dismissible={!enable.isPending}
      title="开启两步验证"
      actions={
        <>
          <Btn tone="soft" onClick={onClose} disabled={enable.isPending}>
            取消
          </Btn>
          <Btn tone="hot" type="submit" form="tf-setup" busy={enable.isPending} disabled={!setup}>
            确认开启
          </Btn>
        </>
      }
    >
      <form id="tf-setup" data-slot="two-factor-setup" onSubmit={submit} noValidate className="flex flex-col gap-5 pt-2">
        <p className="text-label text-muted-foreground">用验证器 App 扫码，再输入它显示的 6 位数字。还没装的话，Google Authenticator、微软 Authenticator 都可以。</p>

        {setup ? (
          <div className="flex animate-enter flex-col items-center gap-4">
            {/* 二维码固定白底：深色模式下验证器才扫得出 */}
            <img className="size-40 rounded-2xl border border-border bg-white p-2 [image-rendering:pixelated]" src={setup.qr} width={160} height={160} alt="两步验证二维码，用验证器 App 扫描" />
            <div className="flex w-full items-center gap-3 rounded-xl bg-muted px-4 py-3">
              <span className="min-w-0 flex-1">
                <span className="block text-label text-muted-foreground">扫不了，就在 App 里输入密钥</span>
                <code className="mt-1 block font-mono text-label wrap-anywhere">{groupSecret(setup.secret)}</code>
              </span>
              <Btn tone="text" onClick={() => void copySecret(setup.secret)}>
                复制密钥
              </Btn>
            </div>
          </div>
        ) : begin.isError ? (
          <div role="alert" className="flex h-40 flex-col items-center justify-center gap-3 rounded-2xl bg-muted px-4 text-center text-label text-destructive">
            {failureText(begin.error, '二维码没取到，请稍后重试')}
            <Btn size="sm" tone="soft" onClick={() => begin.mutate()}>
              重试
            </Btn>
          </div>
        ) : (
          <div role="status" aria-busy="true" aria-label="正在生成二维码" className="flex flex-col items-center gap-4">
            <Skeleton width={160} height={160} radius={16} />
            <Skeleton height={74} radius={12} />
          </div>
        )}

        <CodeField
          label="动态码"
          autoFocus={false}
          value={code}
          onChange={(v) => {
            setCode(v)
            setError(null)
          }}
          error={error}
          hint="开启后其他设备会下线，要重新登录"
        />
      </form>
    </Sheet>
  )
}

function CodesStep({ codes, regenerated, onClose }: { codes: string[]; regenerated: boolean; onClose: () => void }) {
  const toast = useToast()
  const site = useSiteName()
  const email = useCustomerMe().data?.email ?? ''

  function download() {
    const text = recoveryCodesText(site, email, codes, new Date())
    saveFile(new Blob([text], { type: 'text/plain;charset=utf-8' }), recoveryCodesFilename(site))
  }
  async function copyAll() {
    const ok = await copyText(codes.join('\n'))
    toast(ok ? '恢复码已复制' : '复制失败，请手动抄下来', ok ? undefined : 'danger')
  }

  return (
    <Sheet
      open
      onClose={onClose}
      title={regenerated ? '新的恢复码' : '已开启，存好恢复码'}
      actions={
        <>
          <Btn tone="soft" onClick={download}>
            下载恢复码
          </Btn>
          <Btn onClick={onClose}>我已存好</Btn>
        </>
      }
    >
      <p className={css.sheetLead}>
        {regenerated ? '旧的恢复码已全部作废。' : '其他设备已下线，重新登录时要输入动态码。'}
        手机不在身边时，用一个恢复码代替动态码，每个只能用一次。只显示这一次，请下载或抄下来。
      </p>
      <ul className={css.tfCodes} aria-label="恢复码">
        {codes.map((c) => (
          <li key={c}>{c}</li>
        ))}
      </ul>
      <button type="button" className={css.capLink} onClick={() => void copyAll()}>
        复制全部
      </button>
    </Sheet>
  )
}

function ManageStep({ onClose, onPick }: { onClose: () => void; onPick: (action: 'disable' | 'regenerate') => void }) {
  const status = useTwoFactor()
  return (
    <Sheet
      open
      onClose={onClose}
      title="两步验证"
      actions={
        <>
          <Btn tone="soft" onClick={() => onPick('regenerate')}>
            重新生成恢复码
          </Btn>
          <Btn tone="danger" onClick={() => onPick('disable')}>
            关闭两步验证
          </Btn>
        </>
      }
    >
      <p className={css.sheetLead}>{status.data ? twoFactorLead(status.data) : '已开启。'}</p>
    </Sheet>
  )
}

/** 关闭，或重新生成恢复码：都要当前密码加一个动态码或恢复码 */
function ConfirmStep({
  action,
  onClose,
  onBack,
  onRegenerated,
}: {
  action: 'disable' | 'regenerate'
  onClose: () => void
  onBack: () => void
  onRegenerated: (codes: string[]) => void
}) {
  const toast = useToast()
  const email = useCustomerMe().data?.email ?? ''
  const disable = useDisableTwoFactor()
  const regenerate = useRegenerateRecoveryCodes()
  const busy = disable.isPending || regenerate.isPending
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [recovery, setRecovery] = useState(false)
  const [errors, setErrors] = useState<{ password?: string; code?: string; form?: string }>({})
  const isRegen = action === 'regenerate'

  function fail(err: unknown) {
    const what = isRegen ? '生成失败，请稍后重试' : '关闭失败，请稍后重试'
    if (isApiError(err) && (err.fields.password || err.fields.code)) return setErrors({ password: err.fields.password, code: err.fields.code })
    setErrors({ form: failureText(err, what) })
  }

  // 关闭（降低账号安全）与重新生成（旧恢复码全部作废）都是高风险，确认键长按（design-spec-customer 第 9 节）。
  // 按满后先查输入：没填好就抛出，按钮退回初始状态、错误落在输入框；接口失败同样抛出
  async function confirm() {
    const local = { password: password ? undefined : '请输入当前密码', code: codeProblem(code, recovery) ?? undefined }
    setErrors(local)
    if (local.password || local.code) throw new Error('invalid')
    const body = { password, code: normalizeCode(code) }
    try {
      if (isRegen) {
        onRegenerated((await regenerate.mutateAsync(body)).recovery_codes)
        return
      }
      await disable.mutateAsync(body)
    } catch (err) {
      fail(err)
      throw err
    }
    toast('两步验证已关闭')
    onClose()
  }

  return (
    <Sheet
      open
      onClose={onClose}
      dismissible={!busy}
      title={isRegen ? '重新生成恢复码' : '关闭两步验证'}
      actions={
        <>
          <Btn tone="soft" onClick={onBack} disabled={busy}>
            返回
          </Btn>
          {isRegen ? (
            <HoldButton onConfirm={confirm} confirmAgainLabel="再点一次确认重新生成" doneLabel="已生成">
              按住重新生成
            </HoldButton>
          ) : (
            <HoldButton onConfirm={confirm} confirmAgainLabel="再点一次确认关闭" doneLabel="已关闭">
              按住关闭两步验证
            </HoldButton>
          )}
        </>
      }
    >
      <p className={css.sheetLead}>
        {isRegen ? '生成新的 10 个恢复码，旧的（含没用过的）全部作废，已登录的设备不受影响。' : '关闭后登录只要密码。'}
        先确认是你本人：输入当前密码和一个动态码。
      </p>
      {/* 没有提交按钮：在输入框里按回车不执行，执行只经下面的长按 */}
      <form id="tf-confirm" className={css.form} onSubmit={(e) => e.preventDefault()} noValidate>
        {/* 给密码管理器认账号用，不显示 */}
        <input type="email" name="username" autoComplete="username" value={email} readOnly hidden />
        <PasswordInput
          label="当前密码"
          autoComplete="current-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          error={errors.password}
        />
        <Input
          label={recovery ? '恢复码' : '动态码'}
          autoComplete="one-time-code"
          inputMode={recovery ? 'text' : 'numeric'}
          maxLength={recovery ? 16 : 8}
          placeholder={recovery ? '10 位字母和数字' : '6 位数字'}
          value={code}
          onChange={(e) => setCode(e.target.value)}
          error={errors.code}
        />
        <button
          type="button"
          className={css.capLink}
          onClick={() => {
            setRecovery((r) => !r)
            setCode('')
            setErrors((e) => ({ ...e, code: undefined }))
          }}
        >
          {recovery ? '用验证器 App 上的动态码' : '手机不在身边？用恢复码'}
        </button>
        {errors.form && (
          <p className={css.formError} role="alert">
            {errors.form}
          </p>
        )}
      </form>
    </Sheet>
  )
}
