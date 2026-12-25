import { useRef, useState } from 'react'
import { cn } from '@/lib/utils'
import type { GuideText } from '../common/app-update'
import type { TutorialVideo, VideoStep } from './tutorials'
import css from './VideoGuide.module.css'

// 视频教程：左边录好的完整操作，右边每一步的文字，步骤跟着视频走，点哪步从哪步放起。
// 步骤左侧的竖线就是进度：放完的填满，正在放的那段跟着填。手机上视频在上、步骤在下；电脑 App 的画面是横的，宽屏也上下排。

const clock = (s: number) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, '0')}`

export function VideoGuide({ video, steps }: { video: TutorialVideo; steps: readonly VideoStep[] }) {
  const ref = useRef<HTMLVideoElement>(null)
  const stage = useRef<HTMLDivElement>(null)
  const [time, setTime] = useState(0)
  const [playing, setPlaying] = useState(false)
  const [failed, setFailed] = useState(false)
  // 还没播过时不标哪一步：第一步也没在放
  const started = playing || time > 0
  const wide = video.width > video.height
  /** 屏幕四角：外框的圆角减去边宽 */
  const screen = wide ? 'rounded-[10px]' : 'rounded-[32px]'
  const active = started ? steps.filter((s) => s.at <= time + 0.05).length - 1 : -1

  const play = () => {
    // 点得太快、被下一次操作打断时 play() 也会拒绝，不是错误，所以只认视频自己的 error。
    // 失败得比页面挂载还早（断网）时 onError 收不到，靠这里补上
    const el = ref.current
    el?.play().catch(() => {
      if (el.error) setFailed(true)
    })
  }
  const toggle = () => (playing ? ref.current?.pause() : play())
  const seek = (to: number) => {
    if (!ref.current) return
    ref.current.currentTime = to
    setTime(to)
  }
  const openStep = (s: VideoStep) => {
    const el = ref.current
    if (!el || failed) return
    seek(s.at)
    play()
    // 手机上步骤在视频下面：点了就把视频带回眼前；宽屏视频一直在旁边，不滚
    const r = el.getBoundingClientRect()
    if (r.top < 0 || r.bottom > window.innerHeight) stage.current?.scrollIntoView({ block: 'start', behavior: 'smooth' })
  }

  return (
    <section aria-label="操作演示" className={cn('mt-8 flex flex-col gap-8', !wide && 'min-[1180px]:flex-row min-[1180px]:gap-10')}>
      {/* 手机上按屏高收尺寸：这一步的名字、视频、进度条要同时露在底部导航上面 */}
      <div
        ref={stage}
        className={cn(
          'w-full shrink-0 scroll-mt-4',
          wide
            ? 'max-w-[clamp(320px,calc((100dvh-150px)*1.37),820px)]'
            : 'mx-auto max-w-[clamp(200px,calc((100dvh-220px)*0.46),290px)] self-start min-[1180px]:sticky min-[1180px]:top-6 min-[1180px]:mx-0 min-[1180px]:w-[270px] min-[1180px]:max-w-none',
        )}
      >
        <p className={cn('mb-3 truncate text-center text-label font-semibold', !wide && 'min-[1180px]:hidden')} aria-hidden="true">
          <span className="text-muted-foreground tabular-nums">
            {Math.max(active, 0) + 1} / {steps.length}
          </span>{' '}
          {steps[Math.max(active, 0)]?.title}
        </p>
        <div className={cn(css.device, 'relative overflow-hidden border-(--bezel) bg-(--bezel) shadow-[var(--lift)]', wide ? 'rounded-xl border-2' : 'rounded-[38px] border-[6px]')}>
          <video
            ref={ref}
            src={video.src}
            poster={video.poster}
            width={video.width}
            height={video.height}
            className={cn('block h-auto w-full', screen)}
            muted
            playsInline
            preload="metadata"
            aria-label="操作演示视频，没有声音，每一步的文字写在旁边"
            onPlay={() => setPlaying(true)}
            onPause={() => setPlaying(false)}
            onTimeUpdate={(e) => setTime(e.currentTarget.currentTime)}
            onError={() => setFailed(true)}
          />
          {!failed && (
            <button
              type="button"
              onClick={toggle}
              aria-label={playing ? '暂停演示' : '播放演示'}
              className={cn('group absolute inset-0 grid cursor-pointer place-items-center outline-none focus-visible:inset-ring-3 focus-visible:inset-ring-ring', screen)}
            >
              <span
                className={cn(
                  'grid size-16 place-items-center rounded-full bg-black/60 text-white transition-opacity duration-(--motion-dur-base)',
                  playing && 'opacity-0',
                )}
              >
                <svg viewBox="0 0 16 16" className="size-7" fill="currentColor" aria-hidden="true">
                  <path d="M5 3.2v9.6a.6.6 0 0 0 .9.5l7.6-4.8a.6.6 0 0 0 0-1L5.9 2.7a.6.6 0 0 0-.9.5Z" />
                </svg>
              </span>
            </button>
          )}
        </div>
        {failed ? (
          <p className="mt-3 text-center text-label text-muted-foreground">视频放不出来，照着步骤做也一样</p>
        ) : (
          <div className="mt-3 flex items-center gap-3 text-label text-muted-foreground tabular-nums">
            <input
              type="range"
              min={0}
              max={video.duration}
              step={0.1}
              value={time}
              onChange={(e) => seek(Number(e.target.value))}
              aria-label="演示进度"
              aria-valuetext={`${clock(time)}，共 ${clock(video.duration)}`}
              className="h-6 min-w-0 flex-1 cursor-pointer accent-brand"
            />
            <span className="shrink-0">
              {clock(time)} / {clock(video.duration)}
            </span>
          </div>
        )}
      </div>

      <ol className="min-w-0 flex-1">
        {steps.map((s, i) => {
          const end = steps[i + 1]?.at ?? video.duration
          const done = started ? Math.max(0, Math.min(1, (time - s.at) / (end - s.at))) : 0
          return (
            <li key={s.title} className="relative pb-6 last:pb-0">
              {i < steps.length - 1 && (
                <span aria-hidden="true" className="absolute top-9 bottom-1 left-[13px] w-0.5 overflow-hidden rounded-full bg-border">
                  <span className="block size-full origin-top bg-brand transition-transform duration-250 ease-linear" style={{ transform: `scaleY(${done})` }} />
                </span>
              )}
              <button
                type="button"
                onClick={() => openStep(s)}
                aria-current={i === active ? 'step' : undefined}
                className="group flex w-full cursor-pointer gap-3.5 rounded-lg text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
              >
                <span
                  aria-hidden="true"
                  className={cn(
                    'grid size-7 shrink-0 place-items-center rounded-full text-label font-semibold tabular-nums transition-colors',
                    i === active ? 'bg-brand text-primary-foreground' : 'bg-foreground/[0.07] group-hover:bg-foreground/[0.12]',
                  )}
                >
                  {i + 1}
                </span>
                <span className="min-w-0 flex-1 wrap-anywhere">
                  <b className="block text-body font-semibold">{s.title}</b>
                  <span className="mt-1 block text-label text-muted-foreground">
                    <PlainLine text={s.text} />
                  </span>
                </span>
              </button>
            </li>
          )
        })}
      </ol>
    </section>
  )
}

/** 一步的文字：App 里的按钮名只加粗，不画成按钮（一段里有四五个，画成按钮会把行撑断） */
export function PlainLine({ text }: { text: GuideText }) {
  if (typeof text === 'string') return <>{text}</>
  return (
    <>
      {text.map((part, i) =>
        typeof part === 'string' ? (
          <span key={i}>{part}</span>
        ) : (
          <span key={i}>
            <b className="font-semibold text-foreground">{part.button}</b>
            {part.note && `（${part.note}）`}
          </span>
        ),
      )}
    </>
  )
}
