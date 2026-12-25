import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { Glyph, Hit, PhoneFrame, Screen } from './frame'
import css from './mocks.module.css'
import { OursScreen } from './OursScreen'

// Stash（iOS 浅色）：底部四个页签「首页 / 策略组 / 工具 / 设置」，导入路径「设置 → 配置文件 → 从 URL 下载」

type Tab = '首页' | '策略组' | '工具' | '设置'
const TABS: readonly Tab[] = ['首页', '策略组', '工具', '设置']
const MINE = '我的套餐 · 标准版'

export function StashMock({ screen }: { screen: string }) {
  return (
    <PhoneFrame os="ios" theme={css.stash!} vpn={screen === 'home-on'}>
      <Body key={screen} screen={screen} />
    </PhoneFrame>
  )
}

function Body({ screen }: { screen: string }) {
  switch (screen) {
    case 'ours':
      return <OursScreen />
    case 'settings':
      return <SettingsPage />
    case 'profile-list':
      return <ProfileList />
    case 'download':
      return (
        <>
          <ProfileList />
          <DownloadAlert />
        </>
      )
    case 'profile-list-new':
      return <ProfileList added />
    case 'policy':
      return <Policy />
    default:
      return <Home running={screen === 'home-on'} />
  }
}

function Page({ tab, title, back, children }: { tab: Tab; title?: string; back?: string; children: ReactNode }) {
  return (
    <Screen>
      {back && <div className="flex h-9 shrink-0 items-center px-3 text-[15px] text-(--m-primary)">‹ {back}</div>}
      {title && <div className={cn('shrink-0 px-4 font-bold', back ? 'pb-2 text-[22px]' : 'pt-2 pb-3 text-[28px]')}>{title}</div>}
      <div className="relative min-h-0 flex-1 overflow-hidden px-4">{children}</div>
      <nav className="flex h-[62px] shrink-0 justify-around border-t border-(--m-line) bg-(--m-surface-2) pt-1.5">
        {TABS.map((t) => (
          <span key={t} className={cn('flex w-14 flex-col items-center gap-0.5 text-[10px]', t === tab ? 'text-(--m-primary)' : 'text-(--m-text-2)')}>
            <span className="size-5 rounded-[6px] border-2 border-current" />
            {t}
          </span>
        ))}
      </nav>
    </Screen>
  )
}

function Group({ label, children }: { label?: string; children: ReactNode }) {
  return (
    <div className="mb-4">
      {label && <div className="mb-1 px-3 text-[12px] text-(--m-text-2)">{label}</div>}
      <div className="overflow-hidden rounded-xl bg-(--m-surface-2)">{children}</div>
    </div>
  )
}

function Cell({ children, end, sub, blue, last }: { children: ReactNode; end?: ReactNode; sub?: string; blue?: boolean; last?: boolean }) {
  return (
    <div className={cn('flex min-h-11 items-center gap-2 px-3 py-1.5 text-[15px]', !last && 'border-b border-(--m-line)')}>
      <span className="min-w-0 flex-1">
        <span className={cn('block', blue && 'text-(--m-primary)')}>{children}</span>
        {sub && <span className="block text-[11px] text-(--m-text-2)">{sub}</span>}
      </span>
      {end}
    </div>
  )
}

const chev = Glyph.chev('size-3.5 text-(--m-text-2)')

function SettingsPage() {
  return (
    <Page tab="设置" title="设置">
      <Group label="配置文件">
        <Hit id="profiles">
          <Cell last end={<span className="flex items-center gap-1 text-[14px] text-(--m-text-2)">Default {chev}</span>}>
            配置文件
          </Cell>
        </Hit>
      </Group>
      <Group>
        <Cell end={chev}>外观</Cell>
        <Cell end={chev}>按需连接</Cell>
        <Cell last end={chev}>
          网络设置
        </Cell>
      </Group>
    </Page>
  )
}

function ProfileList({ added }: { added?: boolean }) {
  const check = Glyph.check('size-4 text-(--m-primary)')
  return (
    <Page tab="设置" back="设置" title="配置列表">
      <Group>
        <Cell last={!added} sub="最后更新：3 天前" end={added ? null : check}>
          Default
        </Cell>
        {added && (
          <Hit id="new">
            <Cell last sub="最后更新：刚刚" end={check}>
              {MINE}
            </Cell>
          </Hit>
        )}
      </Group>
      <Group label="导入">
        <Hit id="url">
          <Cell blue>从 URL 下载</Cell>
        </Hit>
        <Cell blue>扫描 QRcode 下载</Cell>
        <Cell blue last>
          从文件中导入
        </Cell>
      </Group>
    </Page>
  )
}

function DownloadAlert() {
  return (
    <div className="absolute inset-0 z-10 flex items-center justify-center bg-(--m-scrim) px-10">
      <div className="w-full overflow-hidden rounded-2xl bg-(--m-surface-2) text-center">
        <div className="px-4 pt-4 text-[16px] font-semibold">下载配置文件</div>
        <div className="mt-0.5 px-4 text-[12px]">请输入配置文件地址</div>
        <div className="mx-4 mt-3 mb-4 truncate rounded-md border border-(--m-line) bg-(--m-surface) px-2 py-1.5 text-left text-[12px]">https://sub.example.com/s/··a3f9</div>
        <div className="flex border-t border-(--m-line) text-[16px] text-(--m-primary)">
          <span className="flex-1 border-r border-(--m-line) py-2.5">取消</span>
          <Hit id="download" className="flex-1">
            <span className="block py-2.5 font-semibold">下载</span>
          </Hit>
        </div>
      </div>
    </div>
  )
}

const NODES = [
  ['香港 01', '86 ms'],
  ['香港 02', '92 ms'],
  ['日本 01', '128 ms'],
  ['新加坡 01', '141 ms'],
  ['美国 01', '196 ms'],
] as const

function Policy() {
  return (
    <Page tab="策略组" title="策略组">
      <Group>
        <Cell end={<span className="text-(--m-primary)">{Glyph.bolt()}</span>} sub="香港 01">
          <b className="font-semibold">节点选择</b>
        </Cell>
        {NODES.map(([name, ms], i) => {
          const cell = (
            <Cell
              key={name}
              last={i === NODES.length - 1}
              end={<span className="text-[12px] text-(--m-ok) tabular-nums">{ms}</span>}
            >
              <span className={cn('flex items-center gap-2', i === 0 && 'text-(--m-primary)')}>
                <span className="w-4">{i === 0 && Glyph.check()}</span>
                {name}
              </span>
            </Cell>
          )
          return i === 0 ? (
            <Hit key={name} id="node">
              {cell}
            </Hit>
          ) : (
            cell
          )
        })}
      </Group>
      <Group>
        <Cell last end={chev} sub="自动">
          <b className="font-semibold">自动选择</b>
        </Cell>
      </Group>
    </Page>
  )
}

function Home({ running }: { running: boolean }) {
  return (
    <Page tab="首页">
      <div className="flex items-center justify-between pt-2 pb-4">
        <span className="text-[17px] font-bold">{MINE} ⌄</span>
        <Hit id="start" className="rounded-full">
          <span className={cn('block rounded-full px-4 py-1.5 text-[14px] font-semibold text-(--m-on-primary)', running ? 'bg-(--m-ok)' : 'bg-(--m-primary)')}>{running ? '断开' : '启动'}</span>
        </Hit>
      </div>
      <Group label="出站">
        <Cell last end={<span className="flex items-center gap-1 text-[14px] text-(--m-text-2)">规则模式 {chev}</span>}>
          出站模式
        </Cell>
      </Group>
      <Group label="配置">
        <div className="grid grid-cols-2 gap-px bg-(--m-line)">
          {['覆写', '重写', 'MitM', '脚本'].map((l) => (
            <span key={l} className="flex items-center justify-between bg-(--m-surface-2) px-3 py-2.5 text-[14px]">
              {l}
              <span className="h-4 w-7 rounded-full bg-(--m-surface-3)" />
            </span>
          ))}
        </div>
      </Group>
      <Group label="统计">
        <Cell last sub={running ? '已连接 00:00:12' : '未连接'} end={<span className="text-[13px] text-(--m-text-2) tabular-nums">{running ? '↓ 2.4 MB/s' : '—'}</span>}>
          流量
        </Cell>
      </Group>
    </Page>
  )
}
