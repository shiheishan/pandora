import { cx } from '../ui/cx'
import { customerBranding } from './appearance'
import { useAppearance } from './queries'
import css from './SiteBrand.module.css'

/** href：给了就把字标做成链接（登录前的页面链到站点落地页）；标语不在链接里 */
export function SiteBrand({ size, className, withTagline = false, href }: { size: number; className?: string; withTagline?: boolean; href?: string }) {
  const b = customerBranding(useAppearance().data)
  const word = b.siteName ?? 'pandora'
  const inner = (
    <>
      <span className={css.word}>{word}</span>
      <span className={css.dot} aria-hidden="true" />
    </>
  )
  const mark = href ? (
    <a href={href} className={cx(css.brand, css.link, className)} style={{ fontSize: size }} aria-label={`${word} 首页`}>
      {inner}
    </a>
  ) : (
    <span className={cx(css.brand, className)} style={{ fontSize: size }}>
      {inner}
    </span>
  )
  if (!withTagline) return mark
  return (
    <span className={css.stack}>
      {mark}
      {/* 标语随外观接口回来：先占一行，下面的卡片不被推下去 */}
      <span className={css.tagline}>{b.tagline || '\u00a0'}</span>
    </span>
  )
}
