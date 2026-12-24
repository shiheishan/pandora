import { useState } from 'react'
import { href } from '../../../core/router'
import { Card, QueryView } from '../../../ui'
import { Fold, Row, RowList, SectionTitle, Status } from '../../kit'
import { itemPath, itemTone, progressText, setupDone, setupGroups, STATE_LABEL } from './logic'
import { useSetupChecklist } from './queries'
import type { SetupItem } from './schemas'
import css from './setup.module.css'

// 上线清单：还没做的在前，点一下去对应页；配好的收在最下面。无页签，不读 tab 与 rest，所以不声明参数；页头（标题）由外框画。
export default function Setup() {
  const checklist = useSetupChecklist()
  const [showDone, setShowDone] = useState(false)

  return (
    <div className={css.page}>
      <QueryView query={checklist} rows={6} isEmpty={(d) => d.items.length === 0} empty={<div className={css.quiet}>没有可检查的项。</div>}>
        {(list) => {
          const done = setupDone(list)
          return (
            <>
              <p className={css.progress}>{progressText(list)}</p>
              {setupGroups(list).map((g) => (
                <section key={g.level} aria-label={g.title}>
                  <SectionTitle hint={g.sub}>{g.title}</SectionTitle>
                  <Items label={g.title} items={g.items} />
                </section>
              ))}
              {done.length > 0 && (
                <Fold title={`已配好 ${done.length} 项`} open={showDone} onToggle={setShowDone}>
                  <Items label="已配好" items={done} />
                </Fold>
              )}
            </>
          )
        }}
      </QueryView>
    </div>
  )
}

function Items({ label, items }: { label: string; items: SetupItem[] }) {
  return (
    <Card flush>
      <RowList label={label}>
        {items.map((item) => {
          const path = itemPath(item)
          return (
            <Row
              key={item.key}
              lead={<Status tone={itemTone(item)}>{STATE_LABEL[item.state]}</Status>}
              title={item.title}
              meta={item.hint === '' ? undefined : item.hint}
              actions={
                path === null ? undefined : (
                  <a className={css.go} href={href(path)}>
                    {item.state === 'done' ? '查看' : '去设置'}
                  </a>
                )
              }
              align="start"
            />
          )
        })}
      </RowList>
    </Card>
  )
}
