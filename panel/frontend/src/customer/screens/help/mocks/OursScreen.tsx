import { Hit, Screen } from './frame'

/** 第一步「复制你的链接」：我们自己的「我的套餐」卡（照 LinkBox 的样子缩画），在哪台设备上都一样 */
export function OursScreen({ wide }: { wide?: boolean }) {
  return (
    <Screen className={wide ? 'items-center justify-center bg-background p-5' : 'bg-background px-4 pt-6'}>
      <div className={wide ? 'w-[420px]' : 'w-full'}>
        <div className="mb-3 text-[20px] font-semibold text-foreground">我的套餐</div>
        <div className="rounded-2xl bg-card p-4 text-foreground shadow-[var(--lift)]">
          <div className="text-[12px] text-muted-foreground">标准版</div>
          <div className="mt-1 flex items-baseline gap-1 font-semibold tabular-nums">
            <span className="text-[28px] leading-none">187.6</span>
            <span className="text-[13px] text-muted-foreground">GB 剩余</span>
          </div>
          <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-muted">
            <div className="h-full w-[18%] rounded-full bg-brand" />
          </div>
          <div className="mt-4 flex items-center gap-2 rounded-xl bg-muted px-2.5 py-2 text-[12px]">
            {wide && <span className="shrink-0 text-muted-foreground">链接</span>}
            <span className="min-w-0 flex-1 font-semibold whitespace-nowrap tabular-nums">····a3f9</span>
            <Hit id="copy" className="shrink-0 rounded-lg">
              <span className="block rounded-lg bg-card px-3 py-1 text-[12px] font-semibold whitespace-nowrap shadow-[0_0_0_1px_var(--border)]">复制</span>
            </Hit>
            <span className="shrink-0 rounded-lg bg-primary px-2.5 py-1 whitespace-nowrap text-[12px] font-semibold text-primary-foreground">添加到 App</span>
          </div>
        </div>
      </div>
    </Screen>
  )
}
