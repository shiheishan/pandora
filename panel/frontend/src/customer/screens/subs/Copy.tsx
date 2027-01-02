import { href } from '../../../core/router'
import { Menu, Tag, useToast, type MenuEntry } from '../../../ui'
import { Btn, Chip, Hero, Icon, Meta, Row, cx } from '../../kit'
import {
  goneHelp,
  goneText,
  isExpiredNow,
  keepPriceNote,
  leakSources,
  lowTip,
  nextUsageText,
  noRenewNote,
  quickFix,
  expiryText,
  renewText,
  resetRow,
  boostRow,
  devicesText,
  trafficPace,
} from '../common/card-text'
import { copyText } from '../../../core/clipboard'
import { extraDownloads } from '../common/apps'
import { CLIENTS, detectDevice } from '../common/clients'
import { useClientDownloads } from '../common/downloads'
import { leftOf, type Naming } from '../common/purchase'
import { importGuardNote, useSubscriptionUsage, type Subscription, type SubscriptionLink } from '../common/subscriptions'
import css from './Copy.module.css'
import { Fact, Facts } from './Facts'
import { nameAction, usageAmount } from './logic'
import { TrafficMeter } from './Meter'
import { PausedNote } from './Paused'
import { Tiles } from './Tiles'

export interface CopyActions {
  onImport: (sub: Subscription) => void
  onRename: (sub: Subscription) => void
  onRotate: (sub: Subscription) => void
}

export function Copy(props: {
  sub: Subscription
  naming: Naming
  link: SubscriptionLink | undefined
  /** 链接还没读回来：先不说「用不了」 */
  linkPending?: boolean
  /** 站点时区（useSiteTimeZone()），日期按它写、与用量柱同一口径；还没读到时退回浏览器本地 */
  timeZone?: string
  actions: CopyActions
  /** 复制链接成功后的回调（页面接上开导入窗口；测试渲染不接） */
  onCopied?: (sub: Subscription) => void
  /** 多份时只显示选中的那份：其余的整块 hidden（浏览器测试靠 hidden 判断看不见） */
  hidden?: boolean
  /** 多份时由切换条控制：给了就加 role="tabpanel" aria-labelledby={tabId} */
  tabId?: string
  /** 多份时才有：把这一份排到页签的最前面 */
  onFront?: () => void
  /** 已经排在最前 */
  isFront?: boolean
}) {
  const { sub, naming, link, linkPending = false, timeZone: tz, actions, hidden, tabId, onCopied, onFront, isFront } = props
  const toast = useToast()
  const ownClients = useOwnClients()
  const now = new Date()
  // 订阅导入限时开着：不能自助换新链接（换链接会让已导入的节点全部失效，与防泄露冲突），复制链接时开导入窗口
  const guard = link !== undefined && link.import.mode !== 'off'
  const guardNote = guard ? importGuardNote(link.import) : null

  const expired = isExpiredNow(sub, now)
  const leak = leakSources(sub, link)
  const reset = resetRow(sub, now)
  const boost = boostRow(sub, now)
  const renewBtnText = renewText(sub, now, tz)
  // 本期流量用完：主按钮换成马上能恢复的那个办法（12-23 走查第 2 条），「添加到 App」退成次要
  const fix = !expired && leftOf(sub).left === 0 ? quickFix(sub, now) : null
  // 链接暂停时加进 App 也更新不到节点：「添加到 App」退成次要；自己能恢复的，主按钮是提示里的「恢复使用」
  const paused = Boolean(sub.paused_by)
  // 已到期、不能续也不能叠加时，「换个套餐」就是恢复使用的主按钮
  const changeMain = !renewBtnText && !(sub.plan_kind === 'one_time' && sub.stackable)
  const tail = naming.tail(sub)
  const expiry = expiryText(sub, now, tz)
  // 不常做的收进「管理」；换新链接会让所有设备断开，隔开放最后，后果在弹层里说
  const canRotate = !expired && Boolean(link?.url) && leak === null && !guard
  const entries: MenuEntry[] = [
    { key: 'name', label: nameAction(sub), icon: <Icon name="edit" size={16} />, onSelect: () => actions.onRename(sub) },
    ...(onFront && !isFront ? [{ key: 'front', label: '排到最前', icon: <Icon name="updown" size={16} />, onSelect: onFront }] : []),
    ...(canRotate
      ? [
          { kind: 'separator' as const, key: 'sep' },
          { key: 'rotate', label: '换新链接', icon: <Icon name="reset" size={16} />, danger: true, onSelect: () => actions.onRotate(sub) },
        ]
      : []),
  ]

  async function copy() {
    if (!link?.url) return
    const ok = await copyText(link.url)
    if (ok) {
      onCopied?.(sub)
    }
    toast(
      ok ? `已复制「${naming.sn(sub)}」的链接（····${tail}）` : '复制失败，请稍后再试',
      ok ? 'ok' : 'danger',
    )
  }

  const head = (
    <div data-slot="copy-head" className="flex items-start gap-3">
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <h2 className="text-heading font-semibold wrap-anywhere">{naming.sn(sub)}</h2>
          {expired && <Tag tone="danger">已到期</Tag>}
          {sub.is_trial && <Chip>试用</Chip>}
          {/* 几份都没起名时分不清是谁的，直接露在名字旁边 */}
          {naming.multi && !sub.label && (
            <button
              type="button"
              className="-my-2 inline-flex h-10 cursor-pointer items-center gap-1 rounded-lg px-2 text-label font-semibold text-(--link) outline-none focus-visible:ring-2 focus-visible:ring-ring"
              onClick={() => actions.onRename(sub)}
            >
              <Icon name="edit" size={16} />
              起名字
            </button>
          )}
        </div>
        {sub.label && <p className="mt-1 text-label text-muted-foreground">{sub.plan_name}</p>}
      </div>
      <Menu
        label={`「${naming.sn(sub)}」的管理`}
        entries={entries}
        triggerClassName="-my-2 h-10 flex-none rounded-lg px-3 text-label font-semibold text-muted-foreground hover:bg-sunken hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
        trigger={
          <>
            管理
            <Icon name="chev" size={14} className="rotate-90" />
          </>
        }
      />
    </div>
  )
  const linkFact = (
    <Fact label="链接">
      {link?.url ? (
        <span className="inline-flex items-center gap-1">
          <code className={css.tail}>····{tail}</code>
          <button type="button" className={css.copyBtn} onClick={() => void copy()}>
            复制链接
          </button>
        </span>
      ) : linkPending ? (
        '正在加载…'
      ) : (
        '还没有链接'
      )}
    </Fact>
  )

  return (
    <article
      className={css.copy}
      id={`copy-${sub.id}`}
      data-sub={sub.id}
      hidden={hidden}
      {...(tabId ? { role: 'tabpanel', 'aria-labelledby': tabId } : {})}
    >
      {!expired ? (
        /* A. 生效中的那份 */
        <Hero tone="live">
          {head}
          {/* 电脑上按钮和大数字同一行、靠右；手机上依次往下排，按钮在有效期那几项前面，不被底部的浮条盖住 */}
          <div data-slot="copy-main" className="mt-6 grid grid-cols-1 gap-y-6">
            <div className="min-w-0 min-[960px]:col-start-1 min-[960px]:row-start-1">
              <TrafficMeter sub={sub} pace={trafficPace(sub, now)} />
              {(() => {
                const next = nextUsageText(sub)
                return next ? <Meta size="sm" className={css.nextUsage}>{next}</Meta> : null
              })()}
              {(() => {
                const note = noRenewNote(sub, now) ?? keepPriceNote(sub, now, tz)
                return note ? <p className={css.note}>{note}</p> : null
              })()}
              {/* 提示块都排在流量下面：换一种状态，流量数字不挪位 */}
              {sub.paused_by && <PausedNote sub={sub} />}
              {(() => {
                const tip = lowTip(sub, now, tz)
                if (!tip) return null
                return (
                  <div className={css.lowTip} role="status">
                    <span className={css.tipText}>
                      <b>{tip.title}</b>
                      {tip.text}
                    </span>
                    {reset?.open && fix !== 'reset' && (
                      <Btn tone="soft" size="sm" href={href('/checkout', { reset: sub.id })}>
                        重置 · {reset.price}
                      </Btn>
                    )}
                    {boost && fix !== 'boost' && (
                      <Btn tone="soft" size="sm" href={href('/checkout', { boost: sub.id })}>
                        加油包 · {boost.price}
                      </Btn>
                    )}
                    {sub.changeable && fix !== 'change' && (
                      <a className={css.tipGo} href={href(`/subs/${sub.id}/change`)}>
                        换更大的 ›
                      </a>
                    )}
                  </div>
                )
              })()}
              {leak !== null && (
                <div className={css.leak}>
                  <span>
                    近 24 小时有 {leak} 个地方在用，超过 {sub.device_limit} 台的上限，可能泄露了。
                    {guard && <>如需换新链接，请到<a href={href('/tickets')}>工单支持</a>联系我们。</>}
                  </span>
                  {!guard && (
                    <Btn tone="danger" size="sm" onClick={() => actions.onRotate(sub)}>
                      换新链接
                    </Btn>
                  )}
                </div>
              )}
              {!link?.url && !linkPending && (
                <p className={css.note} role="status">
                  这一份的链接暂时用不了，请到<a href={href('/tickets')}>工单支持</a>告诉我们。
                </p>
              )}
            </div>
            <div className={css.heroActs}>
              {fix === 'reset' && reset && (
                <Btn tone="hot" grow href={href('/checkout', { reset: sub.id })}>
                  重置本期流量，马上恢复 · {reset.price}
                </Btn>
              )}
              {fix === 'boost' && boost && (
                <Btn tone="hot" grow href={href('/checkout', { boost: sub.id })}>
                  加流量，马上恢复 · {boost.price}
                </Btn>
              )}
              {fix === 'change' && (
                <Btn tone="hot" grow href={href(`/subs/${sub.id}/change`)}>
                  换更大的，马上恢复
                </Btn>
              )}
              <Btn tone={fix || paused ? 'soft' : 'hot'} grow={!fix} disabled={!link?.url} onClick={() => actions.onImport(sub)}>
                添加到 App
              </Btn>
              {renewBtnText && (
                <Btn tone="soft" href={href('/checkout', { renew: sub.id })}>
                  {renewBtnText}
                </Btn>
              )}
              {sub.plan_kind === 'one_time' && sub.stackable && (
                <Btn tone="soft" href={href('/checkout', { stack: sub.id })}>
                  再买同款，叠加上去
                </Btn>
              )}
            </div>
            <Facts>
              <Fact label="有效期" note={expiry.sub} warn={expiry.tone !== 'ok'}>
                {expiry.main}
              </Fact>
              <Fact label="在线设备">{devicesText(sub)}</Fact>
              {linkFact}
            </Facts>
          </div>
        </Hero>
      ) : (
        /* B. 已到期的那份 */
        <Hero tone="off">
          {head}
          <div className="mt-6">
            <div className={css.gone}>{goneText(sub, now, tz)}</div>
            <Meta className={css.scope}>{goneHelp(sub)}</Meta>
            {(() => {
              const note = keepPriceNote(sub, now, tz)
              return note ? <p className={css.note}>{note}</p> : null
            })()}
          </div>
          <div className={css.heroFoot}>
            {renewBtnText && (
              <Btn tone="hot" grow href={href('/checkout', { renew: sub.id })}>
                {renewBtnText}
              </Btn>
            )}
            {sub.plan_kind === 'one_time' && sub.stackable && (
              <Btn
                tone={renewBtnText ? 'soft' : 'hot'}
                grow={!renewBtnText}
                href={href('/checkout', { stack: sub.id })}
              >
                再买同款，叠加上去
              </Btn>
            )}
            {sub.changeable && (
              <Btn
                tone={changeMain ? 'hot' : 'soft'}
                grow={changeMain}
                href={href(`/subs/${sub.id}/change`)}
                className={cx(css.twoLine, changeMain && css.twoLineMain)}
              >
                <span>换个套餐</span>
                <small>换成别的，马上恢复</small>
              </Btn>
            )}
            <Btn tone="soft" href={href('/subs/new')}>
              另买一份
            </Btn>
          </div>
          <div className="mt-6">
            <Facts>{linkFact}</Facts>
          </div>
        </Hero>
      )}

      <Tiles>
        {!expired &&
          ownClients.map((x) => (
            <Row key={x.name} icon="download" title={`下载 ${x.name}`} sub="装好后点上面的「添加到 App」" href={x.url} />
          ))}
        <UsageRow sub={sub} live={!expired} />
        {!expired && sub.changeable && <Row icon="swap" title="换个套餐" href={href(`/subs/${sub.id}/change`)} />}
        {boost !== null && (
          <Row icon="plus" title={boost.title} sub={boost.sub} value={boost.price} valueTone="num" href={href('/checkout', { boost: sub.id })} />
        )}
        {reset !== null &&
          (reset.open ? (
            <Row icon="reset" title={reset.title} sub={reset.sub} value={reset.price} valueTone="num" href={href('/checkout', { reset: sub.id })} />
          ) : (
            <Row icon="reset" title={reset.title} sub={reset.sub} value={reset.price} valueTone="num" chevron={false} />
          ))}
      </Tiles>
      {!expired && guardNote && <p className={css.aside}>{guardNote}</p>}
      {expired && sub.renewable && sub.reset_price !== null && (
        <p className={css.aside}>重置流量要在用着的套餐上办，先续费就能接着用。</p>
      )}
    </article>
  )
}

/** 「节点和每天用量」行：在用的写今天与日均（和那一页同一个查询），还没读到时占着这一行，不跳 */
function UsageRow({ sub, live }: { sub: Subscription; live: boolean }) {
  const { data } = useSubscriptionUsage(sub.id)
  const text = data ? `今天 ${usageAmount(data.today_bytes)} · 日均 ${usageAmount(data.avg_daily_bytes)}` : '看每天用了多少'
  return <Row icon="chart" title="节点和每天用量" sub={live ? text : undefined} href={href(`/subs/${sub.id}/detail`)} />
}

/** 后台「客户端下载」里推荐名单以外的 App（机场自家的专属客户端）：按这台设备直接列在卡片上，不用先点「添加到 App」再找 */
function useOwnClients() {
  const list = useClientDownloads().data ?? []
  const device = detectDevice(navigator.userAgent, navigator.maxTouchPoints)
  return extraDownloads(list, device, [...CLIENTS[device].top, ...CLIENTS[device].rest].map((a) => a.name))
}
