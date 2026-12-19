import { useState, type FormEvent } from 'react'
import { copyText } from '../../core/clipboard'
import { Btn } from '../kit/Btn'
import css from './RedeemPage.module.css'
import { normalize, post, RedeemError, shopDestination, shopRequest, type Preview } from './logic'

// 分销兑换页：输入兑换码，确认套餐后兑换，直接打开导入页。兑换后由卖家管理订阅，链接丢了找卖家。

export function RedeemPage() {
  const [shop, setShop] = useState<{ code: string; preview: Preview } | null>(null)
  return (
    <main className={css.page}>
      <h1 className={css.h1}>兑换订阅</h1>
      <p className={css.sub}>不用注册。兑换后直接拿到订阅链接。</p>
      {shop ? <ShopCard {...shop} reset={() => setShop(null)} /> : <Redeem onShop={setShop} />}
    </main>
  )
}

function Field({ label, hint, ...rest }: { label: string; hint?: string } & React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <label className={css.field}>
      <span>{label}</span>
      <input {...rest} />
      {hint && <small>{hint}</small>}
    </label>
  )
}

function Err({ text }: { text: string | null }) {
  return text ? (
    <p className={css.err} role="alert">
      {text}
    </p>
  ) : null
}

function ShopCard({ code, preview, reset }: { code: string; preview: Preview; reset: () => void }) {
  const [request] = useState(() => shopRequest(code))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const [done, setDone] = useState<ReturnType<typeof shopDestination> | null>(null)
  const c = useCopy()

  async function confirm() {
    setBusy(true)
    setErr(null)
    try {
      const result = shopDestination(await post('/v1/redeem', request))
      setDone(result)
      location.assign(result.href)
    } catch (x) {
      setErr((x as Error).message)
    } finally {
      setBusy(false)
    }
  }

  if (done)
    return (
      <section className={css.card}>
        <h2 className={css.h2}>兑换成功</h2>
        <p className={css.muted}>页面没打开？可以重新打开，或复制订阅链接到 App，无需再次兑换。</p>
        <Btn full href={done.href}>
          重新打开
        </Btn>
        <Btn full tone="soft" onClick={() => void c.copy(done.link, '订阅链接')}>
          复制订阅链接
        </Btn>
        {c.note && (
          <p role="status" className={css.note}>
            {c.note}
          </p>
        )}
      </section>
    )
  return (
    <section className={css.card}>
      {preview.redeemed ? (
        <p role="status">这个兑换码已使用。要找回订阅链接，请联系卖家。</p>
      ) : (
        <>
          <h2 className={css.h2}>确认套餐</h2>
          <div className={css.ok}>
            <b>{preview.plan_name}</b>
            <br />
            {preview.permanent ? '长期有效' : 'App 第一次连上后才开始计时'}
          </div>
          <p>卖家可以查看和重置你的订阅链接，也可以停止服务。链接丢失后，请联系卖家找回。</p>
          <Err text={err} />
          <Btn full busy={busy} onClick={() => void confirm()}>
            {err ? '重试' : '确认兑换'}
          </Btn>
        </>
      )}
      <Btn tone="text" disabled={busy} onClick={reset}>
        换个兑换码
      </Btn>
    </section>
  )
}

function Redeem({ onShop }: { onShop: (card: { code: string; preview: Preview }) => void }) {
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)

  async function next(e: FormEvent) {
    e.preventDefault()
    if (normalize(code).length < 16) return setErr('兑换码是 16 位字母和数字，请核对')
    setBusy(true)
    setErr(null)
    try {
      onShop({ code, preview: await post<Preview>('/v1/redeem/preview', { code }) })
    } catch (x) {
      setErr((x as RedeemError).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className={css.card} onSubmit={next}>
      <Field label="兑换码" disabled={busy} className={css.mono} autoComplete="off" autoCapitalize="characters" placeholder="XXXX-XXXX-XXXX-XXXX" value={code} onChange={(e) => setCode(e.target.value)} hint="空格、横线、大小写都没关系" />
      <Err text={err} />
      <Btn tone="hot" full busy={busy} type="submit">
        下一步
      </Btn>
    </form>
  )
}

function useCopy() {
  const [note, setNote] = useState<string | null>(null)
  return {
    note,
    copy: async (text: string, what: string) => setNote((await copyText(text)) ? `已复制${what}` : '复制失败，请长按选中复制'),
  }
}
