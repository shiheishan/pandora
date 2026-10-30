import type { AdminScreenProps } from '../index'
import { ExemptTab } from './ExemptTab'
import { OverviewTab } from './OverviewTab'
import { SettingsTab } from './SettingsTab'

export default function Defense({ tab }: AdminScreenProps) {
  if (tab === 'settings') return <SettingsTab />
  return tab === 'exempt' ? <ExemptTab /> : <OverviewTab />
}
