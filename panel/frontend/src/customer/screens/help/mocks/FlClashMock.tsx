import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { Glyph, Hit, PhoneFrame, Screen } from './frame'
import css from './mocks.module.css'
import { OursScreen } from './OursScreen'

// FlClash v0.9.7 安卓版（Material 3，默认主题色）：底部四个页签「仪表盘 / 代理 / 配置 / 工具」，文字照它的中文界面

type Tab = '仪表盘' | '代理' | '配置' | '工具'
const TABS: readonly Tab[] = ['仪表盘', '代理', '配置', '工具']

export function FlClashMock({ screen }: { screen: string }) {
  const on = screen === 'dashboard-on'
  return (
    <PhoneFrame os="android" theme={css.flclash!} vpn={on}>
      <Body key={screen} screen={screen} />
    </PhoneFrame>
  )
}

function Body({ screen }: { screen: string }) {
  switch (screen) {
    case 'ours':
      return <OursScreen />
    case 'profiles-empty':
      return <EmptyProfiles />
    case 'add-menu':
      return <EmptyProfiles menu />
    case 'link-form':
      return (
        <>
          <EmptyProfiles />
          <LinkDialog />
        </>
      )
    case 'profiles':
      return <Profiles />
    case 'proxies':
      return <Proxies />
    default:
      return <Dashboard running={screen === 'dashboard-on'} />
  }
}

function Page({ title, tab, actions, children }: { title: string; tab: Tab; actions?: ReactNode; children: ReactNode }) {
  return (
    <Screen>
      <div className="flex h-14 shrink-0 items-center justify-between px-4">
        <span className="text-[22px] font-medium">{title}</span>
        <span className="flex items-center gap-4 text-(--m-text-2)">{actions}</span>
      </div>
      <div className="relative min-h-0 flex-1 overflow-hidden px-3">{children}</div>
      <nav className="flex h-[68px] shrink-0 items-start justify-around bg-(--m-surface-2) pt-2.5">
        {TABS.map((t) => (
          <span key={t} className="flex w-16 flex-col items-center gap-1 text-[11px] font-medium">
            <span className={cn('flex h-7 w-14 items-center justify-center rounded-full', t === tab ? 'bg-(--m-container) text-(--m-on-container)' : 'text-(--m-text-2)')}>
              <TabGlyph tab={t} />
            </span>
            <span className={t === tab ? 'text-(--m-text)' : 'text-(--m-text-2)'}>{t}</span>
          </span>
        ))}
      </nav>
    </Screen>
  )
}

function EmptyProfiles({ menu }: { menu?: boolean }) {
  return (
    <Page title="配置" tab="配置">
      <div className="flex h-full flex-col items-center justify-center gap-2 pb-28 text-center">
        <span className="mb-3 grid size-24 place-items-center rounded-[28px] bg-(--m-surface-3) text-(--m-primary)">
          <span className="h-10 w-12 rounded-lg border-[3px] border-current" />
        </span>
        <span className="text-[17px] font-medium">暂无配置</span>
        <span className="text-[13px] text-(--m-text-2)">添加一个配置文件后即可开始使用</span>
        <div className="relative mt-4">
          <Hit id="add" className="rounded-full">
            <span className="flex h-11 items-center gap-2 rounded-full bg-(--m-container) px-6 text-[14px] font-medium text-(--m-on-container)">
              {Glyph.plus()}添加配置
            </span>
          </Hit>
          {menu && (
            <div className="absolute top-12 left-1/2 z-10 w-44 -translate-x-1/2 rounded-xl bg-(--m-surface-2) py-1.5 text-left text-[14px] shadow-[0_6px_20px_-6px_var(--m-scrim)]">
              {['二维码', '文件'].map((l) => (
                <MenuRow key={l}>{l}</MenuRow>
              ))}
              <Hit id="link">
                <MenuRow>链接</MenuRow>
              </Hit>
              <div className="my-1 h-px bg-(--m-line)" />
              <MenuRow>自定义</MenuRow>
            </div>
          )}
        </div>
      </div>
    </Page>
  )
}

function MenuRow({ children }: { children: ReactNode }) {
  return (
    <span className="flex h-10 items-center gap-3 px-4">
      <span className="size-4 rounded-[4px] border-2 border-(--m-text-2)" />
      {children}
    </span>
  )
}

function LinkDialog() {
  return (
    <div className="absolute inset-0 z-10 flex items-center justify-center bg-(--m-scrim) px-5">
      <div className="w-full rounded-[28px] bg-(--m-surface) p-6">
        <div className="text-[20px]">从链接导入</div>
        <div className="mt-5 rounded-[4px] border-2 border-(--m-primary) px-3 pt-1.5 pb-2.5">
          <div className="text-[11px] text-(--m-primary)">链接</div>
          <div className="truncate text-[14px]">https://sub.example.com/s/··a3f9</div>
        </div>
        <div className="mt-3 rounded-[4px] border border-(--m-line) px-3 py-2.5 text-[14px] text-(--m-text-2)">名称</div>
        <div className="mt-6 flex justify-end gap-2 text-[14px] font-medium text-(--m-primary)">
          <span className="px-3 py-2">取消</span>
          <Hit id="submit" className="rounded-full">
            <span className="block px-3 py-2">提交</span>
          </Hit>
        </div>
      </div>
    </div>
  )
}

function Profiles() {
  return (
    <Page title="配置" tab="配置" actions={<>{Glyph.refresh('size-5')}{Glyph.plus('size-5')}</>}>
      <Hit id="card" className="mt-1 rounded-2xl">
        <div className="rounded-2xl border-2 border-(--m-primary) bg-(--m-surface-2) p-4">
          <div className="flex items-center justify-between">
            <span className="text-[15px] font-medium">我的套餐 · 标准版</span>
            <span className="grid size-5 place-items-center rounded-full border-2 border-(--m-primary)">
              <span className="size-2.5 rounded-full bg-(--m-primary)" />
            </span>
          </div>
          <div className="mt-1 text-[12px] text-(--m-text-2)">更新于 刚刚</div>
          <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-(--m-surface-3)">
            <div className="h-full w-[7%] rounded-full bg-(--m-primary)" />
          </div>
          <div className="mt-2 flex justify-between text-[12px] text-(--m-text-2) tabular-nums">
            <span>已用 12.4 GB / 200 GB</span>
            <span>剩余 31 天</span>
          </div>
        </div>
      </Hit>
    </Page>
  )
}

const NODES = [
  ['香港 01', '86ms'],
  ['香港 02', '92ms'],
  ['日本 01', '128ms'],
  ['新加坡 01', '141ms'],
  ['美国 01', '196ms'],
  ['台湾 01', '108ms'],
] as const

function Proxies() {
  return (
    <Page title="代理" tab="代理">
      <div className="mb-3 flex gap-5 border-b border-(--m-line) px-1 text-[14px] font-medium">
        <span className="border-b-2 border-(--m-primary) pb-2 text-(--m-primary)">节点选择</span>
        <span className="pb-2 text-(--m-text-2)">自动选择</span>
        <span className="pb-2 text-(--m-text-2)">全球直连</span>
      </div>
      <div className="grid grid-cols-2 gap-2">
        {NODES.map(([name, delay], i) => {
          const card = (
            <div className={cn('rounded-xl p-3', i === 0 ? 'bg-(--m-container) text-(--m-on-container)' : 'bg-(--m-surface-2)')}>
              <div className="text-[13px] font-medium">{name}</div>
              <div className="mt-2 flex justify-between text-[11px] text-(--m-text-2)">
                <span>Vless</span>
                <span className="text-(--m-ok) tabular-nums">{delay}</span>
              </div>
            </div>
          )
          return i === 0 ? (
            <Hit key={name} id="node" className="rounded-xl">
              {card}
            </Hit>
          ) : (
            <div key={name}>{card}</div>
          )
        })}
      </div>
      <span className="absolute right-3 bottom-3 grid size-14 place-items-center rounded-2xl bg-(--m-container) text-(--m-on-container) shadow-[0_4px_10px_-4px_var(--m-scrim)]">{Glyph.bolt('size-6')}</span>
    </Page>
  )
}

function Dashboard({ running }: { running: boolean }) {
  return (
    <Page title="仪表盘" tab="仪表盘">
      <div className="flex flex-col gap-2.5">
        <div className="flex items-center gap-3 rounded-2xl bg-(--m-surface-2) p-4">
          <div className="min-w-0 flex-1">
            <div className="text-[12px] text-(--m-text-2)">当前出站</div>
            <div className="mt-0.5 text-[15px] font-medium">香港 01</div>
            <div className={cn('mt-1 text-[12px] tabular-nums', running ? 'text-(--m-ok)' : 'text-(--m-text-2)')}>{running ? '运行中 · 00:00:12' : '未运行'}</div>
          </div>
          <Hit id="start" className="rounded-full">
            <span className="grid size-14 place-items-center rounded-full bg-(--m-primary) text-(--m-on-primary)">{running ? Glyph.pause('size-6') : Glyph.play('size-6')}</span>
          </Hit>
        </div>
        <div className="rounded-2xl bg-(--m-surface-2) p-4">
          <div className="text-[12px] text-(--m-text-2)">出站模式</div>
          <div className="mt-2 grid grid-cols-3 overflow-hidden rounded-full border border-(--m-line) text-center text-[13px]">
            <span className="bg-(--m-container) py-1.5 font-medium text-(--m-on-container)">规则</span>
            <span className="border-l border-(--m-line) py-1.5">全局</span>
            <span className="border-l border-(--m-line) py-1.5">直连</span>
          </div>
        </div>
        <div className="grid grid-cols-2 gap-2.5">
          <div className="rounded-2xl bg-(--m-surface-2) p-4">
            <div className="text-[12px] text-(--m-text-2)">网络速度</div>
            <div className="mt-1 text-[14px] font-medium tabular-nums">{running ? '↓ 2.4 MB/s' : '↓ 0 B/s'}</div>
          </div>
          <div className="rounded-2xl bg-(--m-surface-2) p-4">
            <div className="text-[12px] text-(--m-text-2)">流量统计</div>
            <div className="mt-1 text-[14px] font-medium tabular-nums">{running ? '18.2 MB' : '0 B'}</div>
          </div>
        </div>
      </div>
    </Page>
  )
}

function TabGlyph({ tab }: { tab: Tab }) {
  if (tab === '仪表盘') return <span className="size-4 rounded-[4px] border-2 border-current" />
  if (tab === '代理') return Glyph.bolt()
  if (tab === '配置') return <span className="h-3.5 w-4 rounded-[3px] border-2 border-current" />
  return <span className="size-4 rounded-full border-2 border-current" />
}
