import { CheckmarkCircle02Icon } from '@hugeicons-pro/core-stroke-rounded'
import { HugeiconsIcon } from '@hugeicons/react'
import { useState } from 'react'
import { cn } from '@/lib/utils'
import { agoText, relativeTime } from '../../../core/format'
import { Status, Tag } from '../../../ui'
import { offlineNodeNames, useDashboardTasks } from '../../tasks'
import { useSystemStatus } from './queries'
import { BackupDrawer } from './BackupDrawer'
import { DiagnosticsDrawer } from './DiagnosticsDrawer'
import { CardError, Panel, PanelSkeleton, ROW_LINK, targetHref, TextAction } from './parts'
import { buildLabel, systemView, type SystemRow } from './system'

export function SystemStatus() {
  const q = useSystemStatus()
  const [backupOpen, setBackupOpen] = useState(false)
  const [diagnosticsOpen, setDiagnosticsOpen] = useState(false)
  // 缺省只列要关注的项（正常的十几行都写「正常」，说的是同一件事）；「显示正常的」再列全部
  const [showAll, setShowAll] = useState(false)
  const tasks = useDashboardTasks()
  const view = q.data ? systemView(q.data, offlineNodeNames(tasks.data?.items)) : null

  const build = buildLabel(q.data?.build)
  const updatedText = q.dataUpdatedAt ? agoText(relativeTime(new Date(q.dataUpdatedAt))) : ''

  const rows = view ? (showAll ? view.rows : view.shown) : []
  const healthy = view ? view.rows.length - view.attention : 0

  return (
    <Panel
      id="dash-system"
      title="系统状态"
      extra={
        view ? (
          <Tag tone={view.tone} title={`每分钟检查 · ${updatedText}`}>
            {view.label}
          </Tag>
        ) : undefined
      }
      footer={
        <>
          {healthy > 0 && (
            <TextAction aria-expanded={showAll} onClick={() => setShowAll((v) => !v)}>
              {showAll ? '只看要关注的' : `显示正常的 ${healthy} 项`}
            </TextAction>
          )}
          <TextAction onClick={() => setDiagnosticsOpen(true)} dialog>
            诊断摘要
          </TextAction>
          <TextAction onClick={() => setBackupOpen(true)} disabled={!q.data} dialog>
            备份详情
          </TextAction>
          {build && (
            <span className="ml-auto tabular-nums" title={build.title}>
              {build.text}
            </span>
          )}
        </>
      }
    >
      {q.isError && !view ? (
        <CardError what="系统状态" error={q.error} onRetry={() => void q.refetch()} />
      ) : !view ? (
        <PanelSkeleton rows={4} height={36} />
      ) : rows.length === 0 ? (
        <p className="flex items-center gap-2 px-(--space-16) py-4 text-body">
          <HugeiconsIcon className="flex-none text-success" icon={CheckmarkCircle02Icon} size={18} strokeWidth={1.8} aria-hidden="true" />
          {view.rows.length} 项检查全部正常
        </p>
      ) : (
        <div>
          {rows.map((row) => (
            <SystemRowItem key={row.key} row={row} onOpenBackup={() => setBackupOpen(true)} />
          ))}
        </div>
      )}

      <DiagnosticsDrawer open={diagnosticsOpen} onClose={() => setDiagnosticsOpen(false)} />
      {q.data && <BackupDrawer open={backupOpen} onClose={() => setBackupOpen(false)} backup={q.data.backup} />}
    </Panel>
  )
}

function SystemRowItem({ row, onOpenBackup }: { row: SystemRow; onOpenBackup: () => void }) {
  // 正常的行只占一行（说明都是「正常」），要关注的第二行写原因
  const rowClass = cn(
    'grid w-full grid-cols-[minmax(0,1fr)_auto] gap-x-3 border-b border-border px-(--space-16) py-2 text-left text-body last:border-b-0',
    row.action && ROW_LINK,
  )
  const inner = (
    <>
      <Status tone={row.tone}>{row.name}</Status>
      <span className="self-center text-right text-label text-muted-foreground tabular-nums">{row.metric}</span>
      {row.attention && <span className="col-span-2 pl-[15px] text-label text-muted-foreground">{row.why}</span>}
    </>
  )

  if (row.action?.kind === 'backup') {
    return (
      <button type="button" className={cn(rowClass, 'cursor-pointer')} aria-haspopup="dialog" onClick={onOpenBackup}>
        {inner}
      </button>
    )
  }
  if (row.action?.kind === 'go') {
    return (
      <a href={targetHref(row.action.target)} className={rowClass}>
        {inner}
      </a>
    )
  }
  return <div className={rowClass}>{inner}</div>
}
