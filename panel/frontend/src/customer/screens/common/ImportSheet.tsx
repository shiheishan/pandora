import { useEffect, useState } from 'react'
import { Segmented } from '@/components/ui/segmented'
import { cn } from '@/lib/utils'
import { useToast } from '../../../ui'
import { Btn, LinkChip, Sheet } from '../../kit'
import { copyText } from '../../../core/clipboard'
import { appLink, CLIENTS, DEVICE_SAY, DEVICES, detectDevice, guessDeviceFromName, shareMessage, type ClientApp, type Device } from './clients'
import { downloadFor, extraDownloads, useClientDownloads } from './downloads'
import { Chips, More } from './Flow'
import { LinkBox } from './LinkBox'
import { SHEET_END } from './PayMethodPicker'
import type { Naming } from './purchase'
import { QrCode } from './qr'
import { importGuardNote, useOpenImport, useReportLinkCopied, useSubscriptionLinks, type Subscription } from './subscriptions'

// ---------------------------------------------------------------------------
// 「添加到 App」：直接列出这台设备（按 UA 猜系统）能用的 App，点一下就添加；要给别的设备时切过去，
// 按备注名猜系统，主按钮是「复制链接和说明，发给对方」，扫码收进「对方就在你旁边？」。
// 我的套餐里是弹层（ImportSheet）；买好、兑换好、换好新链接的完成页直接摆在页面上（AddToApp）。
// ---------------------------------------------------------------------------
type Where = 'here' | 'other'

const WHERE: readonly { value: Where; label: string }[] = [
  { value: 'here', label: '这台设备' },
  { value: 'other', label: '别的设备' },
]

const MUTED = 'my-0 text-label text-muted-foreground'
const LINK = 'cursor-pointer rounded-sm text-label font-medium text-brand outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring/50'

export interface ImportTarget {
  sub: Subscription
  url: string
}

const useGuardNote = (subId: string) => importGuardNote(useSubscriptionLinks().data?.find((l) => l.subscription_id === subId)?.import)

export function ImportSheet({ target, naming, onClose }: { target: ImportTarget | null; naming: Naming; onClose: () => void }) {
  return (
    <Sheet open={target !== null} onClose={onClose} title={target ? `把${naming.multi ? `「${naming.sn(target.sub)}」` : '这份'}添加到 App` : ''}>
      {target && <SheetBody key={target.sub.id} target={target} naming={naming} onClose={onClose} />}
    </Sheet>
  )
}

function SheetBody({ target, naming, onClose }: { target: ImportTarget; naming: Naming; onClose: () => void }) {
  const { sub, url } = target
  // 订阅导入限时：打开弹层就开这一份的导入窗口（弹层里的一键导入、复制、扫码都在窗口内）
  const openImport = useOpenImport()
  useEffect(() => openImport(sub.id), [sub.id]) // eslint-disable-line react-hooks/exhaustive-deps -- 每次打开只开一次
  const guardNote = useGuardNote(sub.id)
  return (
    <div className={SHEET_END}>
      {guardNote && (
        <p className={cn(MUTED, 'pb-4')} role="note">
          {guardNote}
        </p>
      )}
      <ImportPanel sub={sub} url={url} naming={naming} onAdded={onClose} />
    </div>
  )
}

/**
 * 完成页上的「添加到 App」。订阅导入限时开着时不直接列 App：窗口要用户点了才开，一打开页面就开会白白耗掉时限，
 * 点「添加」时才开又赶不上 App 马上来取；这时照旧给链接框，点「添加到 App」开弹层。
 */
export function AddToApp({ sub, url, naming, title }: { sub: Subscription; url: string | undefined; naming: Naming; title: string }) {
  const [sheet, setSheet] = useState(false)
  const guarded = useGuardNote(sub.id) !== null
  return (
    <>
      <h3 className="text-heading">{title}</h3>
      {url && !guarded ? <ImportPanel sub={sub} url={url} naming={naming} /> : <LinkBox sub={sub} url={url} naming={naming} label="新链接" onImport={() => setSheet(true)} />}
      <ImportSheet target={sheet && url ? { sub, url } : null} naming={naming} onClose={() => setSheet(false)} />
    </>
  )
}

function ImportPanel({ sub, url, naming, onAdded }: { sub: Subscription; url: string; naming: Naming; onAdded?: () => void }) {
  const [where, setWhere] = useState<Where>('here')
  return (
    <div data-slot="add-to-app" className="space-y-4 text-foreground">
      <Segmented label="添加到哪台设备" options={WHERE} value={where} onChange={setWhere} className="flex w-full [&>button]:flex-1" />
      {/* 两边叠在同一格里，一样高：手机弹层贴着屏幕底，一高一矮会让刚点的分段跳走 */}
      <div className="grid *:[grid-area:1/1]">
        {WHERE.map(({ value }) => (
          <div key={value} inert={value !== where} className={cn('min-w-0 space-y-4', value === where ? 'animate-enter' : 'invisible')}>
            {value === 'here' ? <Here sub={sub} url={url} tail={naming.tail(sub)} onAdded={onAdded} /> : <Other sub={sub} url={url} />}
          </div>
        ))}
      </div>
    </div>
  )
}

function Here({ sub, url, tail, onAdded }: { sub: Subscription; url: string; tail: string; onAdded?: () => void }) {
  const toast = useToast()
  const reportCopied = useReportLinkCopied()
  const [guess] = useState<Device>(() => detectDevice(navigator.userAgent, navigator.maxTouchPoints))
  const [device, setDevice] = useState<Device | null>(null)
  const [picking, setPicking] = useState(false)
  const dev = device ?? guess
  const apps = CLIENTS[dev]
  const downloads = useClientDownloads().data ?? []
  const extras = extraDownloads(downloads, dev, [...apps.top, ...apps.rest].map((a) => a.name))

  async function copy(app?: ClientApp) {
    const ok = await copyText(url)
    if (ok) reportCopied(sub.id)
    toast(ok ? (app ? `已复制链接，打开 ${app.name}，在添加配置的地方粘贴` : '已复制链接，打开 App 粘贴就能添加') : '复制失败，请长按链接手动复制', ok ? 'ok' : 'danger')
  }

  const row = (app: ClientApp, main = false, download: string | null = downloadFor(downloads, dev, app.name)) => {
    const link = appLink(app.name, url, sub.client_name, dev)
    return (
      <li key={app.name} className="flex items-center gap-3 py-3">
        <span className="grid size-9 flex-none place-items-center rounded-lg bg-sunken text-label font-semibold text-muted-foreground" aria-hidden="true">
          {app.name[0]}
        </span>
        <span className="min-w-0 flex-1">
          <span className="block text-body">{app.name}</span>
          {app.note && <span className={cn('block', MUTED)}>{app.note}</span>}
          {download && (
            <a className={cn(LINK, 'max-[959px]:inline-flex max-[959px]:min-h-11 max-[959px]:items-center')} href={download} target="_blank" rel="noopener noreferrer" aria-label={`去下载 ${app.name}`}>
              还没装？去下载
            </a>
          )}
        </span>
        {link ? (
          <Btn
            size="sm"
            tone={main ? 'primary' : 'soft'}
            href={link}
            onClick={() => {
              toast(`正在打开 ${app.name}，会添加「${sub.client_name}」`)
              onAdded?.()
            }}
          >
            添加
          </Btn>
        ) : (
          <Btn size="sm" tone="soft" onClick={() => void copy(app)}>
            复制链接
          </Btn>
        )}
      </li>
    )
  }

  return (
    <>
      <div>
        {picking ? (
          <Chips
            label="这台是"
            selected={dev}
            onSelect={(k) => {
              setDevice(k as Device)
              setPicking(false)
            }}
            items={DEVICES.map((d) => ({ key: d, label: DEVICE_SAY[d] }))}
          />
        ) : (
          <p className={MUTED}>
            这台是{dev === 'android' ? '' : ' '}
            {DEVICE_SAY[dev]}。不对？
            <button type="button" className={LINK} onClick={() => setPicking(true)}>
              换一个
            </button>
          </p>
        )}
        <ul className="mt-1 divide-y divide-border">{apps.top.map((a, i) => row(a, i === 0))}</ul>
        <More className="border-t border-border pt-1" label={`其他 App（${apps.rest.length + extras.length} 个）`}>
          <ul className="divide-y divide-border">
            {apps.rest.map((a) => row(a))}
            {extras.map((x) => row({ name: x.name, note: '装好后复制链接，手动粘贴' }, false, x.url))}
          </ul>
        </More>
      </div>
      <div className="space-y-2">
        <LinkChip
          label="手动添加"
          code={`····${tail}`}
          action={
            <button type="button" onClick={() => void copy()}>
              复制
            </button>
          }
        />
        <p className={cn(MUTED, 'wrap-anywhere')}>App 里显示为「{sub.client_name}」</p>
      </div>
    </>
  )
}

function Other({ sub, url }: { sub: Subscription; url: string }) {
  const toast = useToast()
  const reportCopied = useReportLinkCopied()
  const [device, setDevice] = useState<Device>(() => guessDeviceFromName(sub.label))
  const [copied, setCopied] = useState(false)
  const downloads = useClientDownloads().data ?? []
  const app = CLIENTS[device].top[0]!.name
  const message = shareMessage(device, url, downloadFor(downloads, device, app))

  async function copy(again: boolean) {
    const ok = await copyText(message)
    if (ok) {
      setCopied(true)
      reportCopied(sub.id)
    }
    toast(ok ? (again ? '已复制这段话' : '已复制链接和说明') : '复制失败，请长按下面的文字手动复制', ok ? 'ok' : 'danger')
  }

  return (
    <>
      <Chips
        label="对方的设备"
        selected={device}
        onSelect={(k) => {
          setDevice(k as Device)
          setCopied(false)
        }}
        items={DEVICES.map((d) => ({ key: d, label: DEVICE_SAY[d] }))}
      />
      {copied && (
        <div className="animate-enter rounded-xl bg-sunken px-4 py-3 text-label" id="share-msg">
          <p className="my-0 text-muted-foreground">已复制，直接转发给对方这段话：</p>
          <p className="my-0 pt-1 wrap-anywhere whitespace-pre-line">{message}</p>
        </div>
      )}
      <Btn full tone={copied ? 'soft' : 'primary'} onClick={() => void copy(copied)}>
        {copied ? '再复制一次这段话' : '复制链接和说明，发给对方'}
      </Btn>
      <p className="rounded-xl bg-warn-soft px-4 py-3 text-label text-warn">这条链接谁拿到谁能用，只发给本人。发错了可以在我的套餐里「换新链接」。</p>
      <More label="对方就在你旁边？让他扫码">
        <div className="flex flex-col items-center gap-3 pt-2 text-center">
          <QrCode value={url} label={`「${sub.client_name}」的链接二维码`} className="size-48 rounded-xl border border-border" />
          <p className={MUTED}>用对方设备的相机或 {app} 扫</p>
        </div>
      </More>
    </>
  )
}
