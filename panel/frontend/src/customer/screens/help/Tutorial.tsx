import { useEffect, useState } from 'react'
import { cn } from '@/lib/utils'
import { Btn } from '../../kit'
import { downloadUrl, intelMacUrl } from '../../import/downloads'
import { iconKey } from '../../import/logic'
import { thisDevice } from '../common/app-update'
import type { Device } from '../common/clients'
import { downloadFor, useClientDownloads } from '../common/downloads'
import { Glyph, MockProvider } from './mocks/frame'
import { FlClashMock } from './mocks/FlClashMock'
import { StashMock } from './mocks/StashMock'
import { VergeMock } from './mocks/VergeMock'
import type { Tutorial } from './tutorials'
import { ARTICLE, BackToList, GuideLine, StillStuck } from './UpdateGuide'
import type { GuideText } from '../common/app-update'

// App 教程（tutorials.ts）：开头下载，接着一张照 App 界面画的示意图，下面是每一步的文字。
// 「播放演示」按步自动往下走，每步圈出要点的地方、画一个按下去的圆点，像一段录屏；点任意一步直接跳过去。

const SHORT: Readonly<Record<Device, string>> = { ios: 'iPhone', android: '安卓', mac: 'Mac', windows: 'Windows' }

/** 演示时每一步停多久 */
const STEP_MS = 3800

// 图标与导入页同一份（import/icons/<iconKey>.webp）
const ICONS = import.meta.glob<string>('../../import/icons/*.webp', { eager: true, query: '?url', import: 'default' })
const iconOf = (app: string) => {
  const key = iconKey(app)
  return key ? (ICONS[`../../import/icons/${key}.webp`] ?? null) : null
}

export function TutorialGuide({ tutorial: t }: { tutorial: Tutorial }) {
  const [step, setStep] = useState(0)
  const [playing, setPlaying] = useState(false)
  const last = t.steps.length - 1
  const current = t.steps[step]!

  useEffect(() => {
    if (!playing) return
    const id = window.setTimeout(() => (step < last ? setStep(step + 1) : setPlaying(false)), STEP_MS)
    return () => window.clearTimeout(id)
  }, [playing, step, last])

  const go = (i: number) => {
    setPlaying(false)
    setStep(Math.max(0, Math.min(last, i)))
  }
  const play = () => {
    if (step === last) setStep(0)
    setPlaying(!playing)
  }

  const icon = iconOf(t.app)
  // 同一篇里每个带说明的按钮只在第一次出现时补那半句
  const explained = new Set<string>()
  const phone = t.frame === 'phone'

  return (
    <article data-slot="help-article" data-tutorial={t.id} className={ARTICLE}>
      <BackToList />
      <header className="flex items-center gap-3">
        {icon && <img src={icon} alt="" className="size-12 shrink-0 rounded-[12px] shadow-[0_0_0_1px_var(--border)]" />}
        <div className="min-w-0">
          <h2 className="text-heading">{t.name} 使用教程</h2>
          <p className="mt-0.5 text-label text-muted-foreground">{t.intro}</p>
        </div>
      </header>

      <Downloads tutorial={t} />

      <section aria-label="示意演示" className={cn('mt-8 flex flex-col gap-6', phone && 'min-[1180px]:flex-row min-[1180px]:items-start')}>
        <div className={cn('flex flex-col gap-3', phone ? 'min-[1180px]:w-[300px] min-[1180px]:shrink-0' : 'w-full')}>
          <div className="rounded-2xl bg-foreground/[0.04] p-3 min-[640px]:p-5">
            <MockProvider hit={current.hit} playing={playing}>
              <Mock tutorial={t} screen={current.screen} />
            </MockProvider>
          </div>
          <div className="flex items-center gap-2">
            <Btn size="sm" tone="soft" onClick={() => go(step - 1)} disabled={step === 0} aria-label="上一步">
              ‹
            </Btn>
            <Btn size="sm" tone="primary" grow onClick={play} aria-pressed={playing}>
              <span className="inline-flex items-center gap-1.5">
                {playing ? Glyph.pause('size-4') : Glyph.play('size-4')}
                {playing ? '暂停' : step === last ? '从头播放' : step === 0 ? '播放演示' : '继续播放'}
              </span>
            </Btn>
            <Btn size="sm" tone="soft" onClick={() => go(step + 1)} disabled={step === last} aria-label="下一步">
              ›
            </Btn>
          </div>
          <p className="text-center text-label text-muted-foreground tabular-nums" aria-live="polite">
            第 {step + 1} / {t.steps.length} 步 · {current.title}
          </p>
        </div>

        <ol className="flex min-w-0 flex-1 flex-col gap-1">
          {t.steps.map((s, i) => (
            <li key={i}>
              <button
                type="button"
                onClick={() => go(i)}
                aria-current={i === step ? 'step' : undefined}
                className="flex w-full cursor-pointer gap-3 rounded-xl px-3 py-2.5 text-left outline-none transition-colors hover:bg-foreground/[0.04] focus-visible:ring-3 focus-visible:ring-ring/50 aria-[current]:bg-foreground/[0.06]"
              >
                <span
                  aria-hidden="true"
                  className={cn('mt-px grid size-6 shrink-0 place-items-center rounded-full text-label font-semibold tabular-nums', i === step ? 'bg-foreground text-background' : 'bg-foreground/[0.08]')}
                >
                  {i + 1}
                </span>
                <span className="min-w-0 flex-1 wrap-anywhere">
                  <b className="block text-body font-semibold">{s.title}</b>
                  <span className="mt-0.5 block text-label text-muted-foreground">
                    {guideLine(s.text, explained)}
                  </span>
                </span>
              </button>
            </li>
          ))}
        </ol>
      </section>

      {t.tips.length > 0 && (
        <section className="mt-8">
          <h3 className="text-body font-semibold">用顺手以后</h3>
          <ul className="mt-2 flex max-w-[640px] list-disc flex-col gap-1.5 pl-5 text-label text-muted-foreground">
            {t.tips.map((tip, i) => (
              <li key={i}>
                {guideLine(tip, explained)}
              </li>
            ))}
          </ul>
        </section>
      )}
      <StillStuck />
    </article>
  )
}

/** 在本组件的渲染里按顺序展开（不作子组件挂载）：「第一次出现补半句」靠 explained 的顺序，子组件在开发模式下会渲染两遍 */
const guideLine = (text: GuideText, explained: Set<string>) => GuideLine({ text, explained })

function Mock({ tutorial, screen }: { tutorial: Tutorial; screen: string }) {
  if (tutorial.id === 'flclash') return <FlClashMock screen={screen} />
  if (tutorial.id === 'stash') return <StashMock screen={screen} />
  return <VergeMock screen={screen} mac={thisDevice() === 'mac'} />
}

/**
 * 下载：每个系统一个按钮，这台设备排第一个。地址先用后台「客户端下载」填的（店家可能放了国内能下的镜像），
 * 没填用导入页那份官方地址；Mac 另给 Intel 芯片的包
 */
function Downloads({ tutorial: t }: { tutorial: Tutorial }) {
  const configured = useClientDownloads().data ?? []
  const here = thisDevice()
  const devices = [...t.devices].sort((a, b) => Number(b === here) - Number(a === here))
  const links = devices.flatMap((d: Device) => {
    const url = downloadFor(configured, d, t.app) ?? downloadUrl(d, t.app)
    return url ? [{ device: d, url, intel: intelMacUrl(d, t.app) }] : []
  })
  if (links.length === 0) return null
  return (
    <section aria-label={`下载 ${t.name}`} className="mt-6 rounded-2xl bg-foreground/[0.04] p-4">
      <div className="flex flex-wrap items-center gap-2">
        {links.map((l, i) => (
          <Btn key={l.device} size="sm" tone={i === 0 ? 'primary' : 'soft'} href={l.url} target="_blank" rel="noopener noreferrer">
            {t.devices.length > 1 ? `下载 ${SHORT[l.device]} 版` : `下载 ${t.name}`}
          </Btn>
        ))}
        {links.map(
          (l) =>
            l.intel && (
              <a key={`${l.device}-intel`} href={l.intel} target="_blank" rel="noopener noreferrer" className="px-1 text-label font-semibold text-brand-ink no-underline">
                Intel 芯片的 Mac ›
              </a>
            ),
        )}
        {t.releases && (
          <a href={t.releases} target="_blank" rel="noopener noreferrer" className="px-1 text-label font-semibold text-brand-ink no-underline">
            发布页 ›
          </a>
        )}
      </div>
      <p className="mt-3 text-label text-muted-foreground">{t.installNote}</p>
      {t.oneTapResume && (
        <p className="mt-1.5 text-label text-muted-foreground">
          装好后在「我的套餐」点「添加到 App」选 {t.app}，可以直接跳到第 {t.oneTapResume} 步。
        </p>
      )}
    </section>
  )
}
