import type { AdminScreenProps } from '../index'
import { ExemptTab } from './ExemptTab'
import { OverviewTab } from './OverviewTab'
import { RulesTab } from './RulesTab'
import { SettingsTab } from './SettingsTab'

export default function Defense({ tab }: AdminScreenProps) {
  if (tab === 'settings') return <SettingsTab />
  if (tab === 'rules') return <RulesTab />
  return tab === 'exempt' ? <ExemptTab /> : <OverviewTab />
}
