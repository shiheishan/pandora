import { useEffect, useRef, useState } from 'react'
import { useRuntime } from '../../shell/runtime'
import { useHashLocation } from '../../core/router'
import { failureText } from '../../core/error-ref'
import { Btn } from '../kit'
import css from './ReasonPage.module.css'
import { answerLinks, churnAnswerSchema, reasonLabel, reasonQuery, type ChurnAnswer } from './logic'

type State = { phase: 'saving' } | { phase: 'done'; answer: ChurnAnswer } | { phase: 'failed'; message: string }

/** 召回邮件里点了没续原因：打开就记下（不用登录），再给回到续费页的入口；「连不上」另给工单与帮助中心 */
export function ReasonPage() {
  const { api } = useRuntime()
  const { query } = useHashLocation()
  const [input] = useState(() => reasonQuery(query))
  const [state, setState] = useState<State>(() => (input ? { phase: 'saving' } : { phase: 'failed', message: '链接不完整，请回到邮件里重新点一次。' }))

  // 只发一次：开发期 StrictMode 会把副作用跑两遍，第二次会被当成「之前已经记过」
  const started = useRef(false)
  useEffect(() => {
    if (!input || started.current) return
    started.current = true
    api
      .post('v1/churn-reasons', churnAnswerSchema, { auth: false, body: { token: input.token, reason: input.reason } })
      .then((answer) => setState({ phase: 'done', answer }))
      .catch((e: unknown) => setState({ phase: 'failed', message: failureText(e, '没记上，请稍后再点一次。') }))
  }, [api, input])

  return (
    <main className={css.page}>
      <div className={css.card}>
        {state.phase === 'saving' && <p className={css.muted}>正在记下…</p>}
        {state.phase === 'failed' && (
          <>
            <h1 className={css.h1}>没能记下</h1>
            <p className={css.muted} role="alert">
              {state.message}
            </p>
            <Btn href="#/subs" tone="soft" full>
              打开我的套餐
            </Btn>
          </>
        )}
        {state.phase === 'done' && <Answered answer={state.answer} />}
      </div>
    </main>
  )
}

function Answered({ answer }: { answer: ChurnAnswer }) {
  const links = answerLinks(answer)
  return (
    <>
      <h1 className={css.h1}>谢谢，已经记下了</h1>
      <p className={css.muted}>{answer.recorded ? `你选的是「${reasonLabel(answer.reason)}」。` : `这一份之前已经记过「${reasonLabel(answer.reason)}」，不再改。`}</p>
      {links.help && (
        <div className={css.help}>
          <p>连不上多半能解决：告诉我们你用的 App 和报错，或者先看看帮助中心。</p>
          <div className={css.row}>
            <Btn href={links.help.tickets} tone="soft" grow>
              提交工单
            </Btn>
            <Btn href={links.help.guide} tone="soft" grow>
              看帮助中心
            </Btn>
          </div>
        </div>
      )}
      <Btn href={links.renew} tone="primary" full>
        回到续费页
      </Btn>
      <p className={css.note}>续费后原来的链接不变，在 App 里更新一次订阅就能接着用。没登录会先让你登录。</p>
    </>
  )
}
