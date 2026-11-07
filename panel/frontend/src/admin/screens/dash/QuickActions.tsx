import { HugeiconsIcon } from '@hugeicons/react'
import { Card } from '../../../ui'
import { NAV_ICONS } from '../../nav-icons'
import css from './Dash.module.css'
import { QUICK_ACTIONS } from './model'
import { Section, targetHref } from './parts'

/** 常用操作：纯导航，不请求数据，所以不会加载中或失败 */
export function QuickActions() {
  return (
    <Section id="dash-quick" title="常用操作">
      <Card flush>
        <div className={css.quick}>
          {QUICK_ACTIONS.map((action) => (
            <a key={action.key} className={css.qa} href={targetHref(action.target)}>
              <span className={css.qaIcon}>
                <HugeiconsIcon icon={NAV_ICONS[action.target.module]} size={18} strokeWidth={1.6} aria-hidden="true" />
              </span>
              <span className={css.qaText}>
                <span className={css.qaTitle}>{action.title}</span>
                <span className={css.qaHint}>{action.hint}</span>
              </span>
            </a>
          ))}
        </div>
      </Card>
    </Section>
  )
}
