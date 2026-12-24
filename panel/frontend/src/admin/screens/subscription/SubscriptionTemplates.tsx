import { useState } from 'react'
import { Table, Tag } from '../../../ui'
import { Fold } from '../../kit'
import { CLIENT_FORMATS } from './subscription'
import css from './subscription.module.css'

/** 哪个客户端拿到什么格式：只读对照表，查的时候才展开；与后端 render.DetectFormat 同口径（数据在 subscription.ts） */
export function SubscriptionTemplates() {
  const [open, setOpen] = useState(false)
  return (
    <Fold title="客户端与订阅格式对照" hint="按客户端自动识别，不用设置" open={open} onToggle={setOpen}>
      <Table
        label="客户端与订阅格式对照"
        rows={CLIENT_FORMATS}
        rowKey={(r) => r.clients}
        columns={[
          {
            key: 'clients',
            header: '客户端',
            render: (row) => (
              <span className={css.clients}>
                {row.clients}
                {row.fallback ? <Tag tone="neutral">默认</Tag> : null}
              </span>
            ),
          },
          {
            key: 'ua',
            hideOnMobile: true,
            header: 'UA 关键词',
            mono: true,
            render: (row) => (
              <span className={css.cell2} title={row.ua}>
                {row.ua}
              </span>
            ),
          },
          {
            key: 'format',
            header: '格式',
            render: (row) => <span className={css.cell2}>{row.format}</span>,
          },
        ]}
      />
    </Fold>
  )
}
