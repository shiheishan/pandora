import { createContext, useContext, useEffect, useId, useRef, useState, useSyncExternalStore, type ChangeEvent, type ReactNode } from 'react'
import { isApiError } from '../../core/api-error'
import { setLeaveGuard } from '../../core/router'
import { Button, ConfirmModal, useToast } from '../../ui'
import { leavesPage, SaveScope, type SaveResult, type SaveSection } from './save-scope-logic'

const ScopeContext = createContext<SaveScope | null>(null)

/** 「保存」这个动作在一页上的叫法：verb 进「有 N 处没…」和离开前的提醒，button 是按钮上的字，done 是存成后的提示 */
interface SaveWording {
  verb: string
  button: string
  done: string
}

const SAVE_WORDING: SaveWording = { verb: '保存', button: '保存', done: '设置已保存' }

/**
 * 设置页的保存条：包住整页，页面里各块表单用 useSaveForm / useSaveSection 登记自己的改动。
 * 一有改动，底部浮出一条「有 N 处没保存 · 放弃 · 保存」；带着改动换页、关页面会先问一句。
 * 列表里单独的启停（如 Webhook 的开关）不进来，仍然拨了就生效。
 * 提交不叫「保存」的页面（如路由的「发布到全部节点」）传 wording，条上、提示和离开提醒一起换叫法。
 */
export function SaveScopeProvider({ children, wording = SAVE_WORDING }: { children: ReactNode; wording?: SaveWording }) {
  const [scope] = useState(() => new SaveScope())
  const { count, busy } = useSyncExternalStore(scope.subscribe, scope.getSnapshot)
  const toast = useToast()
  const root = useRef<HTMLDivElement>(null)

  const save = async () => {
    const result = await scope.save()
    if (!result) return
    if (result.notes.length > 0) toast(result.notes.join('；'))
    else if (result.ok) toast(wording.done)
    // 没存成的错误可能在屏幕外：等标红画出来，跳到第一处
    if (!result.ok) requestAnimationFrame(() => root.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus())
  }

  return (
    <ScopeContext.Provider value={scope}>
      <div ref={root}>
        {children}
        {count > 0 && (
          <div
            data-slot="save-bar"
            role="region"
            aria-label={`没${wording.verb}的改动`}
            className="sticky bottom-4 z-10 mt-4 flex items-center gap-2 rounded-xl border border-border bg-popover py-2 pr-2 pl-4 text-body text-popover-foreground shadow-[var(--popover-shadow)]"
          >
            <span role="status" className="mr-auto">
              有 <span className="tabular-nums">{count}</span> 处没{wording.verb}
            </span>
            <Button size="sm" onClick={() => scope.reset()} disabled={busy}>
              放弃
            </Button>
            <Button size="sm" variant="primary" busy={busy} onClick={() => void save()}>
              {wording.button}
            </Button>
          </div>
        )}
      </div>
      <LeaveGuard active={count > 0} verb={wording.verb} onDiscard={() => scope.reset()} />
    </ScopeContext.Provider>
  )
}

/** 带着没保存的改动离开：站内换地址先退回原地址、弹框问；关页面和刷新用浏览器自己的提示 */
function LeaveGuard({ active, verb, onDiscard }: { active: boolean; verb: string; onDiscard: () => void }) {
  const [target, setTarget] = useState<string | null>(null)
  const passing = useRef(false)

  useEffect(() => {
    if (!active) return
    passing.current = false
    const here = window.location.hash
    const release = setLeaveGuard(() => {
      const next = window.location.hash
      if (passing.current || !leavesPage(here, next)) return false
      window.history.replaceState(window.history.state, '', here)
      setTarget(next)
      return true
    })
    const onUnload = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', onUnload)
    return () => {
      release()
      window.removeEventListener('beforeunload', onUnload)
    }
  }, [active])

  return (
    <ConfirmModal
      open={target !== null}
      title={`离开前要${verb}吗？`}
      body={`这一页还有没${verb}的改动，离开后会丢掉。`}
      cancelLabel="留在这一页"
      confirmLabel="放弃并离开"
      onCancel={() => setTarget(null)}
      onConfirm={() => {
        const next = target
        setTarget(null)
        if (next === null) return
        passing.current = true
        onDiscard()
        window.location.hash = next
      }}
    />
  )
}

/** 登记一块表单。不在 SaveScopeProvider 里时什么都不做（组件单独用在别处） */
export function useSaveSection(section: SaveSection): void {
  const scope = useContext(ScopeContext)
  const id = useId()
  // 每次渲染后换上最新的闭包：点保存发生在渲染之后，拿到的总是最新的输入
  useEffect(() => scope?.set(id, section))
  useEffect(() => () => scope?.remove(id), [scope, id])
}

/** 与 kit 的 AutoSaveBuild 同形：要发的请求体 / 本地校验错误 / null = 没有真正的改动 */
type Built<B> = { body: B } | { errors: Record<string, string> } | null

interface SaveFormDeps<F extends object, B> {
  /** 服务端当前值（表单形状） */
  saved: F
  build: (form: F, saved: F) => Built<B>
  /** 发请求并等缓存刷新完；回一句话时由保存条提示 */
  send: (body: B) => Promise<string | void>
  /** 失败的提示；422 带 fields 的标到字段下，不进这里 */
  fail: (error: unknown) => void
  /** 有字段标了错：表单收在折叠组或关着的弹窗里时，用它把那一块打开 */
  onInvalid?: () => void
}

/**
 * 一块设置表单：改动先留在本地，点保存条的「保存」才发。参数与返回的 text / toggle / row / pick 同 kit 的 useAutoSave，
 * 从「改完即存」换过来只要改这一处。没存成时输入都留着。
 */
export function useSaveForm<F extends object, B>({ saved, build, send, fail, onInvalid }: SaveFormDeps<F, B>) {
  const [draft, setDraft] = useState<Partial<F>>({})
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const form: F = { ...saved, ...draft }
  const built = build(form, saved)
  const changed = (Object.keys(draft) as (keyof F)[]).filter((k) => draft[k] !== saved[k])
  const count = built === null ? 0 : changed.length

  const reset = () => {
    setDraft({})
    setErrors({})
  }
  const reject = (fields: Record<string, string>) => {
    setErrors(fields)
    onInvalid?.()
  }
  const save = async (): Promise<SaveResult> => {
    if (built === null) return true
    if ('errors' in built) {
      reject(built.errors)
      return false
    }
    setErrors({})
    setBusy(true)
    try {
      const note = await send(built.body)
      setDraft({})
      return note ?? true
    } catch (e) {
      if (isApiError(e) && Object.keys(e.fields).length > 0) reject(e.fields)
      else fail(e)
      return false
    } finally {
      setBusy(false)
    }
  }
  useSaveSection({ count, save, reset })

  /** errorKey 连同它下面的键一起清（'faq' 也清 'faq.0.q'） */
  const edit = (patch: Partial<F>, errorKey?: string) => {
    setDraft((d) => ({ ...d, ...patch }))
    if (errorKey) setErrors((prev) => Object.fromEntries(Object.entries(prev).filter(([k]) => k !== errorKey && !k.startsWith(`${errorKey}.`))))
  }

  return {
    form,
    errors,
    busy,
    dirty: count > 0,
    /** 只存这一块：弹窗里自己的保存按钮用；页面上的由保存条统一存 */
    save,
    /** 丢掉没保存的改动：弹窗的「取消」用 */
    reset,
    edit,
    /** 清掉全部错误：一块里只有一个输入框、而服务端的字段名不固定时用 */
    clearErrors: () => setErrors({}),
    /** 文本框 / 文本域、下拉；errorKey 是请求里的字段名（缺省同 key） */
    text: (key: keyof F & string, errorKey: string = key) => ({
      value: form[key] as string,
      disabled: busy,
      error: errors[errorKey],
      onChange: (e: { target: { value: string } }) => edit({ [key]: e.target.value } as Partial<F>, errorKey),
    }),
    /** 开关（ui 的 Switch，事件式 onChange） */
    toggle: (key: keyof F & string) => ({
      checked: form[key] as boolean,
      disabled: busy,
      onChange: (e: ChangeEvent<HTMLInputElement>) => edit({ [key]: e.target.checked } as Partial<F>, key),
    }),
    /** 设置行里的开关（kit 的 SettingRow，布尔式 onChange） */
    row: (key: keyof F & string) => ({
      checked: form[key] as boolean,
      disabled: busy,
      onChange: (v: boolean) => edit({ [key]: v } as Partial<F>, key),
    }),
  }
}
