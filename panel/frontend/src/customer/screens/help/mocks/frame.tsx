import { createContext, useContext, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { cn } from '@/lib/utils'
import css from './mocks.module.css'

// ---------------------------------------------------------------------------
// 教程示意图的共用件：手机与电脑窗口的外框、按容器宽度整体缩放、这一步要点的地方（Hit）。
// 示意图是一张「图」：整块 aria-hidden，步骤文字另在页面上写全。
// ---------------------------------------------------------------------------

/** 这一屏圈哪个按钮；playing 时再画按下去的圆点 */
const HitContext = createContext<{ hit?: string; playing: boolean }>({ playing: false })

export function MockProvider({ hit, playing, children }: { hit?: string; playing: boolean; children: ReactNode }) {
  return <HitContext.Provider value={{ hit, playing }}>{children}</HitContext.Provider>
}

/** 一块可能被圈出来的界面：id 与这一步的 hit 相同时加高亮圈 */
export function Hit({ id, className, children }: { id: string; className?: string; children?: ReactNode }) {
  const { hit, playing } = useContext(HitContext)
  const on = hit === id
  return (
    <div className={cn(className, on && css.hit)}>
      {children}
      {on && playing && <span className={css.tap} />}
    </div>
  )
}

/** 按固定的设计尺寸画，再整体缩到容器宽度（不放大）；高度跟着缩，不留空白 */
function Scaled({ width, height, children }: { width: number; height: number; children: ReactNode }) {
  const outer = useRef<HTMLDivElement>(null)
  const [scale, setScale] = useState(1)
  useLayoutEffect(() => {
    const el = outer.current
    if (!el) return
    const fit = () => setScale(Math.min(1, el.clientWidth / width))
    fit()
    const ro = new ResizeObserver(fit)
    ro.observe(el)
    return () => ro.disconnect()
  }, [width])
  return (
    <div ref={outer} className="w-full" style={{ height: height * scale }}>
      <div className="origin-top-left" style={{ width, height, transform: `scale(${scale})` }}>
        {children}
      </div>
    </div>
  )
}

const PHONE = { w: 300, h: 620 }
const DESKTOP = { w: 760, h: 470 }

/** 手机外框：状态栏（时间、信号、电量；vpn 时带钥匙或 VPN 标） */
export function PhoneFrame({ os, theme, vpn, children }: { os: 'android' | 'ios'; theme: string; vpn?: boolean; children: ReactNode }) {
  return (
    <div className="mx-auto w-full max-w-[300px]" aria-hidden="true">
      <Scaled width={PHONE.w} height={PHONE.h}>
        <div className={cn(css.device, theme, 'flex size-full flex-col overflow-hidden rounded-[38px] border-[7px] border-(--m-bezel) bg-(--m-surface) font-sans text-(--m-text)')}>
          <div className="relative flex h-8 shrink-0 items-center justify-between px-5 text-[12px] font-semibold tabular-nums">
            <span>9:41</span>
            {os === 'ios' ? <span className="absolute top-1.5 left-1/2 h-5 w-20 -translate-x-1/2 rounded-full bg-(--m-bezel)" /> : <span className="absolute top-2 left-1/2 size-3 -translate-x-1/2 rounded-full bg-(--m-bezel)" />}
            <span className="flex items-center gap-1">
              {vpn && (os === 'ios' ? <span className="rounded-[3px] bg-(--m-text) px-0.5 text-[8px] leading-[11px] text-(--m-surface)">VPN</span> : <KeyGlyph />)}
              <Bars />
              <span className="h-2.5 w-5 rounded-[3px] border border-current p-px">
                <span className="block h-full w-3/4 rounded-[1px] bg-current" />
              </span>
            </span>
          </div>
          <div className="relative min-h-0 flex-1">{children}</div>
        </div>
      </Scaled>
    </div>
  )
}

/** 电脑窗口：Mac 左上三个圆点，Windows 右上最小化、最大化、关闭 */
export function DesktopFrame({ mac, theme, children }: { mac: boolean; theme: string; children: ReactNode }) {
  return (
    <div className="w-full" aria-hidden="true">
      <Scaled width={DESKTOP.w} height={DESKTOP.h}>
        <div className={cn(css.device, theme, 'flex size-full flex-col overflow-hidden rounded-xl bg-(--m-surface) font-sans text-(--m-text) shadow-[0_0_0_1px_var(--m-line),0_12px_32px_-12px_var(--m-scrim)]')}>
          <div className={cn('flex h-8 shrink-0 items-center bg-(--m-surface-2) px-3', mac ? 'justify-start gap-2' : 'justify-end gap-5 text-(--m-text-2)')}>
            {mac ? (
              <>
                <span className="size-3 rounded-full bg-(--m-mac-red)" />
                <span className="size-3 rounded-full bg-(--m-mac-yellow)" />
                <span className="size-3 rounded-full bg-(--m-mac-green)" />
              </>
            ) : (
              <>
                <span className="h-px w-2.5 bg-current" />
                <span className="size-2.5 border border-current" />
                <span className="text-[13px] leading-none">✕</span>
              </>
            )}
          </div>
          <div className="relative min-h-0 flex-1">{children}</div>
        </div>
      </Scaled>
    </div>
  )
}

/** 换一屏时的淡入：用 key 重挂 */
export function Screen({ className, children }: { className?: string; children: ReactNode }) {
  return <div className={cn(css.screen, 'absolute inset-0 flex flex-col', className)}>{children}</div>
}

function Bars() {
  return (
    <span className="flex h-2.5 items-end gap-px">
      {[4, 6, 8, 10].map((h) => (
        <span key={h} className="w-[3px] rounded-[1px] bg-current" style={{ height: h }} />
      ))}
    </span>
  )
}

function KeyGlyph() {
  return (
    <svg viewBox="0 0 16 16" className="size-3" fill="currentColor">
      <circle cx="5" cy="8" r="3.2" fill="none" stroke="currentColor" strokeWidth="1.8" />
      <rect x="7.5" y="7.1" width="7" height="1.8" rx="0.9" />
      <rect x="12" y="7.5" width="1.8" height="3.5" rx="0.9" />
    </svg>
  )
}

/** 示意图里的几个小图形（自己画的简单形状，不抄 App 的图标） */
export const Glyph = {
  plus: (cls = 'size-4') => (
    <svg viewBox="0 0 16 16" className={cls} fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
      <path d="M8 3v10M3 8h10" />
    </svg>
  ),
  play: (cls = 'size-5') => (
    <svg viewBox="0 0 16 16" className={cls} fill="currentColor">
      <path d="M5 3.2v9.6a.6.6 0 0 0 .9.5l7.6-4.8a.6.6 0 0 0 0-1L5.9 2.7a.6.6 0 0 0-.9.5Z" />
    </svg>
  ),
  pause: (cls = 'size-5') => (
    <svg viewBox="0 0 16 16" className={cls} fill="currentColor">
      <rect x="4" y="3" width="2.8" height="10" rx="1" />
      <rect x="9.2" y="3" width="2.8" height="10" rx="1" />
    </svg>
  ),
  bolt: (cls = 'size-4') => (
    <svg viewBox="0 0 16 16" className={cls} fill="currentColor">
      <path d="M9.2 1.5 3.5 9h3.8l-.7 5.5L12.5 7H8.6l.6-5.5Z" />
    </svg>
  ),
  check: (cls = 'size-4') => (
    <svg viewBox="0 0 16 16" className={cls} fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="m3.5 8.5 3 3 6-7" />
    </svg>
  ),
  chev: (cls = 'size-3.5') => (
    <svg viewBox="0 0 16 16" className={cls} fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
      <path d="m6 3.5 4.5 4.5L6 12.5" />
    </svg>
  ),
  refresh: (cls = 'size-4') => (
    <svg viewBox="0 0 16 16" className={cls} fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round">
      <path d="M13 8a5 5 0 1 1-1.6-3.7M13 2.5v2.8h-2.8" />
    </svg>
  ),
}
