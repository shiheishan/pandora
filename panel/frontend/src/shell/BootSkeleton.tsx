/** 后台外框剪影，与 admin/index.html 里静态放的那份同形（样式在 styles/boot.css）；门户里这个节点不显示。 */
export function BootSkeleton({ label }: { label: string }) {
  return (
    <div className="boot-skel" data-on="" role="status" aria-label={label}>
      <div className="boot-side" aria-hidden="true">
        {Array.from({ length: 7 }, (_, i) => (
          <i key={i} className="boot-line" />
        ))}
      </div>
      <div className="boot-main" aria-hidden="true">
        <div className="boot-top" />
        <div className="boot-body">
          {Array.from({ length: 4 }, (_, i) => (
            <i key={i} className="boot-card" />
          ))}
        </div>
      </div>
    </div>
  )
}
