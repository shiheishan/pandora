import css from './Adjust.module.css'

/** 弹窗里就地写「现在 → 改成」：一步提交的改动不再另开预览，靠这一行看清改了什么；warning 写会当场断网这类后果 */
export function ChangeLine({ label, before, after, warning }: { label: string; before: string; after: string; warning?: string | null }) {
  return (
    <p className={css.change} role="status">
      <span className={css.changeLabel}>{label}</span> {before} → <strong>{after}</strong>
      {warning && <span className={css.changeWarning}>{warning}</span>}
    </p>
  )
}
