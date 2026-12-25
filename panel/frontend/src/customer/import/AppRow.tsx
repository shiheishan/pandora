import type { ReactNode } from 'react'
// 直接引组件文件：订阅导入页是单页内联构建，经 kit/index 会把用不上的东西一起带进来
import { Btn } from '../kit/Btn'
import { Icon } from '../kit/Icon'
import { Row, Rows } from '../kit/List'
import { appInfo, intelMacUrl } from '../screens/common/apps'
import type { ClientApp, Device } from '../screens/common/clients'
import { isPhone } from './logic'
import css from './AppRow.module.css'

// ---------------------------------------------------------------------------
// 一个 App 一行：官方图标、名字（底下至多一句要紧的说明）、「下载」、行尾的添加或复制。
// 订阅导入页与用户端「添加到 App」共用这一种行；颜色只走令牌：导入页是固定的白蓝，用户端跟站点主题。
// ---------------------------------------------------------------------------
const ICONS = import.meta.glob<string>('./icons/*.webp', { eager: true, query: '?url', import: 'default' })

/** App 的官方图标地址（icons/<代号>.webp，代号在 apps.ts）；后台自己加的 App 没有，返回 null */
export function appIcon(app: string): string | null {
  const code = appInfo(app)?.code
  return code ? (ICONS[`./icons/${code}.webp`] ?? null) : null
}

/** 行尾按钮的样子：一样宽，「复制」变「已复制」时不变宽、旁边的「下载」不挪 */
export const appActionClass = css.action

/** 一组 App 行。card：kit 的白卡（导入页，放在页面底色上）；plain：不另套卡，行间一条细线（弹层本身就是白底） */
export function AppRows({ variant, label, children }: { variant: 'card' | 'plain'; label: string; children: ReactNode }) {
  if (variant === 'card') return <Rows aria-label={label}>{children}</Rows>
  return (
    <div className={css.plain} aria-label={label}>
      {children}
    </div>
  )
}

export function AppRow({ app, device, download, action }: { app: ClientApp; device: Device; download: string | null; action: ReactNode }) {
  const icon = appIcon(app.name)
  const intel = intelMacUrl(device, app.name)
  return (
    <Row
      lead={
        icon ? (
          <img className={css.icon} src={icon} alt="" />
        ) : (
          // 后台自己加的 App 没有官方图标：按设备画一个中性的
          <span className={css.blank} aria-hidden="true">
            <Icon name={isPhone(device) ? 'phone' : 'desk'} size={20} />
          </span>
        )
      }
      title={app.name}
      sub={
        intel ? (
          <span className={css.intel}>
            {app.note}
            <a href={intel} target="_blank" rel="noopener noreferrer">
              Intel 芯片下载
            </a>
          </span>
        ) : (
          app.note || undefined
        )
      }
      end={
        <span className={css.actions}>
          {download && (
            <Btn size="sm" tone="text" className={css.download} href={download} target="_blank" rel="noopener noreferrer" aria-label={`下载 ${app.name}`}>
              下载
            </Btn>
          )}
          {action}
        </span>
      }
    />
  )
}
