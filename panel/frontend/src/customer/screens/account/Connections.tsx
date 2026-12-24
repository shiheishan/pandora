import { useState } from 'react'
import { SkeletonOf } from '@/components/ui/skeleton-of'
import { cn } from '@/lib/utils'
import { isApiError } from '../../../core/api-error'
import { failureText } from '../../../core/error-ref'
import { ConfirmModal, QueryView, Switch, useToast } from '../../../ui'
import { Btn, Icon, Row, Rows } from '../../kit'
import { PREF_CHANNELS, PREF_ROWS, type PrefChannel } from './logic'
import { usePreferences, useSetPreference, useTelegram, useUnbindTelegram } from './queries'
import { TelegramSheet, useTelegramBind } from './TelegramSheet'

/** 讨论群链接只渲染 https 的 */
const httpsLink = (link: string | null | undefined) => (link?.startsWith('https://') ? link : null)

/**
 * 通知：上面是 Telegram 绑没绑，下面是每类提醒发到哪。
 * Telegram 收不到（没绑，或站点没开、暂停）时不画那一列开关：原因就在上面那一行，不用一列灰的再配一句说明
 */
export function NotificationsCard() {
  const telegram = useTelegram()
  const t = telegram.data
  const channels = PREF_CHANNELS.filter((c) => c === 'email' || (t?.enabled === true && t.bound))
  const discuss = httpsLink(t?.discuss_link)

  return (
    <Rows>
      <TelegramRow />
      {/* 列数要等 Telegram 的状态，先画占位，不先出一列再多一列 */}
      {telegram.isPending ? <PrefSkeleton /> : <PrefTable channels={channels} />}
      {discuss && (
        <a
          data-slot="discuss"
          href={discuss}
          target="_blank"
          rel="noopener noreferrer"
          className="flex min-h-15.5 items-center gap-3 border-t border-border px-4 py-2 transition-colors hover:bg-muted min-[960px]:px-6"
        >
          <span className="min-w-0 flex-1">
            <span className="block text-body">加入用户讨论群</span>
            <span className="block text-label text-muted-foreground">可能要先绑定 Telegram，并有在用的套餐</span>
          </span>
          <Icon name="chev" size={18} className="flex-none text-muted-foreground" />
        </a>
      )}
    </Rows>
  )
}

function TelegramRow() {
  const toast = useToast()
  const telegram = useTelegram()
  const unbind = useUnbindTelegram()
  const bind = useTelegramBind()
  const [open, setOpen] = useState(false)
  const [asking, setAsking] = useState(false)

  return (
    <>
      {telegram.isPending ? (
        <SkeletonOf label="Telegram 状态加载中">
          <Row icon="send" title="Telegram" sub="绑定后也能在 Telegram 收提醒" />
        </SkeletonOf>
      ) : (
        <QueryView query={telegram} isEmpty={() => false} empty={null}>
          {(t) => {
            // username 可能没有（Telegram 账号没设用户名）
            const bound = t.username ? `已绑定 @${t.username}` : '已绑定'
            return (
              <Row
                icon="send"
                title="Telegram"
                sub={t.bound ? (t.enabled ? bound : `${bound}，站点暂停了推送`) : t.enabled ? '绑定后也能在 Telegram 收提醒' : '站点未启用 Telegram 通知'}
                end={
                  t.bound ? (
                    <button
                      type="button"
                      data-slot="unbind"
                      className="cursor-pointer rounded-md p-2 text-label text-muted-foreground outline-none transition-colors hover:text-destructive focus-visible:ring-3 focus-visible:ring-ring/50"
                      onClick={() => setAsking(true)}
                    >
                      解除绑定
                    </button>
                  ) : (
                    t.enabled && (
                      <Btn
                        tone="soft"
                        size="sm"
                        busy={bind.pending && !open}
                        onClick={() => {
                          setOpen(true)
                          bind.request()
                        }}
                      >
                        绑定
                      </Btn>
                    )
                  )
                }
              />
            )
          }}
        </QueryView>
      )}

      <TelegramSheet open={open} onClose={() => setOpen(false)} bind={bind} />

      <ConfirmModal
        open={asking}
        title="解除绑定 Telegram？"
        body="将不再收到 Telegram 推送，之后可以重新绑定。"
        confirmLabel="解除绑定"
        cancelLabel="再想想"
        tone="danger"
        onCancel={() => setAsking(false)}
        onConfirm={async () => {
          try {
            await unbind.mutateAsync()
            toast('已解除绑定')
          } catch (e) {
            if (!isApiError(e, 'not_found')) toast(failureText(e, '解除绑定失败，请稍后重试'), 'danger')
          }
          setAsking(false)
        }}
      />
    </>
  )
}

const CHANNEL_LABEL: Record<PrefChannel, string> = { email: '邮件', telegram: 'Telegram' }

type Pref = NonNullable<ReturnType<typeof usePreferences>['data']>[number]
type SetPref = (row: (typeof PREF_ROWS)[number], channel: PrefChannel, enabled: boolean) => void

function PrefTable({ channels }: { channels: readonly PrefChannel[] }) {
  const toast = useToast()
  const prefs = usePreferences()
  const set = useSetPreference()
  if (prefs.isPending) return <PrefSkeleton channels={channels} />
  return (
    <QueryView query={prefs} isEmpty={(d) => d.length === 0} empty={null}>
      {(list) => (
        <PrefRows
          channels={channels}
          list={list}
          onSet={(row, channel, enabled) =>
            set.mutate({ category: row.category, channel, enabled }, { onError: (err) => toast(failureText(err, '保存失败，已恢复原设置'), 'danger') })
          }
        />
      )}
    </QueryView>
  )
}

/** 占位照真的那张表画：行高、列数一样，数据回来时下面的不挪 */
function PrefSkeleton({ channels = ['email'] }: { channels?: readonly PrefChannel[] }) {
  const list = PREF_ROWS.flatMap((row) => channels.map((channel) => ({ category: row.category, channel, enabled: true, locked: false }) as Pref))
  return (
    <SkeletonOf label="提醒设置加载中">
      <PrefRows channels={channels} list={list} onSet={() => {}} />
    </SkeletonOf>
  )
}

/** 3 类提醒 × 能收到的渠道；活动与群发只发邮件，Telegram 那格留空 */
function PrefRows({ channels, list, onSet }: { channels: readonly PrefChannel[]; list: readonly Pref[]; onSet: SetPref }) {
  const cols = channels.length > 1 ? 'grid-cols-[minmax(0,1fr)_3.5rem_4.5rem]' : 'grid-cols-[minmax(0,1fr)_3.5rem]'
  const line = cn('grid items-center gap-x-2 border-t border-border px-4 min-[960px]:px-6', cols)

  return (
    <div data-slot="notification-prefs">
      <div role="presentation" className={cn(line, 'py-2 text-label text-muted-foreground')}>
        <span>提醒</span>
        {channels.map((c) => (
          <span key={c} className="text-center">
            {CHANNEL_LABEL[c]}
          </span>
        ))}
      </div>
      {PREF_ROWS.map((row) => (
        <div key={row.category} className={cn(line, 'min-h-15.5 py-2')}>
          <span className="min-w-0">
            <span className="block text-body">{row.label}</span>
            <span className="block text-label text-muted-foreground">{row.hint}</span>
          </span>
          {channels.map((channel) => {
            const p = row.channels.includes(channel) ? list.find((x) => x.category === row.category && x.channel === channel) : undefined
            return (
              <span key={channel} className="flex justify-center">
                {p && (
                  <Switch
                    aria-label={`${row.label} · ${CHANNEL_LABEL[channel]}`}
                    checked={p.enabled}
                    disabled={p.locked}
                    onChange={(e) => onSet(row, channel, e.target.checked)}
                  />
                )}
              </span>
            )
          })}
        </div>
      ))}
    </div>
  )
}
