import { cx } from './cx'
import css from './NodeChip.module.css'
import { Tag } from './Tag'

// ---------------------------------------------------------------------------
// 节点标签（显示规范）：固定为「名称 · 协议」。档位或权限组是单独的标签（tier），不拼进文字里。
// 协议写法由调用方给：后台的对照表只有一份（admin/screens/nodes/logic.ts 的 protocolLabel，取自后端
// 协议 schema），ui 不能反向依赖页面，所以这里只收已经翻好的显示名。名称去首尾空白、合并连续空格。
// ---------------------------------------------------------------------------
export interface NodeChipProps {
  name: string
  /** 协议显示名，如 VLESS、Hysteria2 */
  protocol: string
  /** 档位或权限组：单独一个标签 */
  tier?: string
  className?: string
}

export function NodeChip({ name, protocol, tier, className }: NodeChipProps) {
  return (
    <span className={cx(css.chip, className)}>
      <span className={css.name}>{name.trim().replace(/\s+/g, ' ')}</span>
      <span className={css.sep} aria-hidden="true">
        ·
      </span>
      <span className={css.protocol}>{protocol}</span>
      {tier && <Tag tone="neutral">{tier}</Tag>}
    </span>
  )
}
