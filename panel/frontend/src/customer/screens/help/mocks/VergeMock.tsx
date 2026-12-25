import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { DesktopFrame, Glyph, Hit, Screen } from './frame'
import css from './mocks.module.css'
import { OursScreen } from './OursScreen'

// Clash Verge Rev 2.x（MUI 浅色默认主题）：左边导航「首 页 / 代 理 / 订 阅 / 连 接 / 规 则 / 日 志 / 测 试 / 设 置」（它的中文界面字间带空格）

const NAV = ['首 页', '代 理', '订 阅', '连 接', '规 则', '日 志', '测 试', '设 置'] as const
type Nav = (typeof NAV)[number]

export function VergeMock({ screen, mac }: { screen: string; mac: boolean }) {
  return (
    <DesktopFrame mac={mac} theme={css.verge!}>
      <Body key={screen} screen={screen} />
    </DesktopFrame>
  )
}

function Body({ screen }: { screen: string }) {
  switch (screen) {
    case 'ours':
      return <OursScreen wide />
    case 'profiles-empty':
      return <Profiles />
    case 'profiles':
      return <Profiles added />
    case 'proxies':
      return <Proxies />
    case 'settings':
      return <Settings />
    default:
      return <Home />
  }
}

function Layout({ nav, title, actions, children }: { nav: Nav; title: string; actions?: ReactNode; children: ReactNode }) {
  return (
    <Screen className="flex-row">
      <aside className="flex w-[150px] shrink-0 flex-col bg-(--m-surface-2) px-2.5 pt-2">
        <div className="mb-4 px-2 text-[15px] font-bold tracking-tight text-(--m-primary)">Clash Verge</div>
        {NAV.map((n) => (
          <span key={n} className={cn('mb-0.5 flex h-8 items-center gap-2.5 rounded-full px-3 text-[13px]', n === nav ? 'bg-(--m-container) font-semibold text-(--m-primary)' : 'text-(--m-text-2)')}>
            <span className="size-3.5 rounded-[4px] border-[1.5px] border-current" />
            {n}
          </span>
        ))}
        <div className="mt-auto mb-3 px-2 text-[11px] text-(--m-text-2) tabular-nums">
          <div>↑ 12 KB/s</div>
          <div>↓ 1.8 MB/s</div>
        </div>
      </aside>
      <main className="flex min-w-0 flex-1 flex-col">
        <div className="flex h-12 shrink-0 items-center justify-between px-5">
          <span className="text-[18px] font-semibold">{title}</span>
          <span className="flex items-center gap-2">{actions}</span>
        </div>
        <div className="min-h-0 flex-1 overflow-hidden px-5 pb-4">{children}</div>
      </main>
    </Screen>
  )
}

const Btn = ({ solid, children }: { solid?: boolean; children: ReactNode }) => (
  <span className={cn('inline-flex h-8 items-center rounded-md px-4 text-[13px] font-medium', solid ? 'bg-(--m-primary) text-(--m-on-primary)' : 'border border-(--m-primary) text-(--m-primary)')}>{children}</span>
)

function Profiles({ added }: { added?: boolean }) {
  return (
    <Layout nav="订 阅" title="订阅" actions={Glyph.refresh('size-4 text-(--m-text-2)')}>
      <div className="flex items-center gap-2">
        <div className="flex h-9 flex-1 items-center justify-between rounded-md border border-(--m-line) px-3 text-[13px]">
          {added ? <span className="text-(--m-text-2)">订阅文件链接</span> : <span className="truncate">https://sub.example.com/s/··a3f9</span>}
          <span className="text-[12px] text-(--m-text-2)">粘贴</span>
        </div>
        <Hit id="import" className="rounded-md">
          <Btn solid>导入</Btn>
        </Hit>
        <Btn>新建</Btn>
      </div>
      {added ? (
        <div className="mt-4 grid grid-cols-2 gap-3">
          <Hit id="card" className="rounded-lg">
            <div className="rounded-lg border-2 border-(--m-primary) bg-(--m-container) p-3">
              <div className="flex items-center justify-between">
                <span className="text-[14px] font-semibold">我的套餐 · 标准版</span>
                {Glyph.refresh('size-4 text-(--m-text-2)')}
              </div>
              <div className="mt-1 text-[11px] text-(--m-text-2)">刚刚</div>
              <div className="mt-3 h-1 overflow-hidden rounded-full bg-(--m-surface-3)">
                <div className="h-full w-[7%] bg-(--m-primary)" />
              </div>
              <div className="mt-1.5 flex justify-between text-[11px] text-(--m-text-2) tabular-nums">
                <span>12.4GB / 200GB</span>
                <span>2027-01-25</span>
              </div>
            </div>
          </Hit>
        </div>
      ) : (
        <div className="mt-16 text-center text-[13px] text-(--m-text-2)">还没有订阅</div>
      )}
    </Layout>
  )
}

const NODES = [
  ['香港 01', '86'],
  ['香港 02', '92'],
  ['日本 01', '128'],
  ['新加坡 01', '141'],
  ['台湾 01', '108'],
  ['美国 01', '196'],
] as const

function Modes() {
  return (
    <span className="flex overflow-hidden rounded-md border border-(--m-primary) text-[12px]">
      <span className="bg-(--m-primary) px-3 py-1 text-(--m-on-primary)">规则</span>
      <span className="px-3 py-1 text-(--m-primary)">全局</span>
      <span className="border-l border-(--m-primary) px-3 py-1 text-(--m-primary)">直连</span>
    </span>
  )
}

function Proxies() {
  return (
    <Layout nav="代 理" title="代理组" actions={<Modes />}>
      <div className="flex items-center justify-between rounded-lg bg-(--m-surface-2) px-3 py-2.5">
        <div>
          <div className="text-[14px] font-semibold">节点选择</div>
          <div className="text-[11px] text-(--m-text-2)">Selector · 香港 01</div>
        </div>
        <span className="flex items-center gap-1 text-[12px] text-(--m-primary)">{Glyph.bolt()}延迟测试</span>
      </div>
      <div className="mt-2 grid grid-cols-3 gap-2">
        {NODES.map(([name, ms], i) => {
          const card = (
            <div className={cn('rounded-lg border p-2.5', i === 0 ? 'border-(--m-primary) bg-(--m-container)' : 'border-(--m-line)')}>
              <div className="text-[13px] font-medium">{name}</div>
              <div className="mt-1.5 flex justify-between text-[11px] text-(--m-text-2)">
                <span>vless</span>
                <span className="text-(--m-ok) tabular-nums">{ms}ms</span>
              </div>
            </div>
          )
          return i === 0 ? (
            <Hit key={name} id="node" className="rounded-lg">
              {card}
            </Hit>
          ) : (
            <div key={name}>{card}</div>
          )
        })}
      </div>
      <div className="mt-2 rounded-lg bg-(--m-surface-2) px-3 py-2.5 text-[14px] font-semibold">自动选择</div>
    </Layout>
  )
}

function Switch({ on }: { on: boolean }) {
  return (
    <span className={cn('flex h-5 w-9 items-center rounded-full p-0.5', on ? 'justify-end bg-(--m-primary)' : 'bg-(--m-surface-3)')}>
      <span className="size-4 rounded-full bg-(--m-surface) shadow-[0_1px_2px_var(--m-scrim)]" />
    </span>
  )
}

function Row({ id, label, on }: { id?: string; label: string; on?: boolean }) {
  const row = (
    <div className="flex h-10 items-center justify-between px-3 text-[13px]">
      <span>{label}</span>
      {on === undefined ? Glyph.chev('size-3.5 text-(--m-text-2)') : <Switch on={on} />}
    </div>
  )
  return id ? (
    <Hit id={id} className="rounded-md">
      {row}
    </Hit>
  ) : (
    row
  )
}

function Settings() {
  return (
    <Layout nav="设 置" title="设置">
      <div className="grid grid-cols-2 gap-3">
        <section className="rounded-lg border border-(--m-line) py-1">
          <div className="px-3 pt-2 pb-1 text-[12px] font-semibold text-(--m-text-2)">系统设置</div>
          <Row id="tun" label="虚拟网卡模式" on={false} />
          <Row id="sysproxy" label="系统代理" on />
          <Row label="开机自启" on={false} />
          <Row label="静默启动" on={false} />
        </section>
        <section className="rounded-lg border border-(--m-line) py-1">
          <div className="px-3 pt-2 pb-1 text-[12px] font-semibold text-(--m-text-2)">Clash 设置</div>
          <Row label="局域网连接" on={false} />
          <Row label="DNS 覆写" on={false} />
          <Row label="IPv6" on={false} />
          <Row label="统一延迟" on />
          <Row label="日志等级" />
        </section>
      </div>
    </Layout>
  )
}

function Home() {
  return (
    <Layout nav="首 页" title="首页">
      <div className="grid grid-cols-2 gap-3">
        <Hit id="current" className="rounded-lg">
          <div className="rounded-lg border border-(--m-line) p-3">
            <div className="text-[12px] text-(--m-text-2)">当前节点</div>
            <div className="mt-1 flex items-baseline justify-between">
              <span className="text-[16px] font-semibold">香港 01</span>
              <span className="text-[12px] text-(--m-ok) tabular-nums">86ms</span>
            </div>
            <div className="mt-1 text-[11px] text-(--m-text-2)">节点选择</div>
          </div>
        </Hit>
        <div className="rounded-lg border border-(--m-line) p-3">
          <div className="text-[12px] text-(--m-text-2)">代理模式</div>
          <div className="mt-2">
            <Modes />
          </div>
        </div>
        <div className="rounded-lg border border-(--m-line) py-1">
          <Row label="系统代理" on />
          <Row label="虚拟网卡模式" on={false} />
        </div>
        <div className="rounded-lg border border-(--m-line) p-3 tabular-nums">
          <div className="text-[12px] text-(--m-text-2)">流量统计</div>
          <div className="mt-1 flex gap-3 text-[13px]">
            <span>↑ 12 KB/s</span>
            <span>↓ 1.8 MB/s</span>
          </div>
          <div className="mt-2 flex h-8 items-end gap-0.5">
            {[3, 5, 4, 7, 6, 9, 8, 12, 10, 14, 11, 16].map((h, i) => (
              <span key={i} className="w-full rounded-t-sm bg-(--m-container)" style={{ height: h * 2 }} />
            ))}
          </div>
        </div>
      </div>
    </Layout>
  )
}
