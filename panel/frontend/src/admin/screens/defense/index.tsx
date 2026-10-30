import type { AdminScreenProps } from '../index'
import { OverviewTab } from './OverviewTab'
import { SettingsTab } from './SettingsTab'

export default function Defense({ tab }: AdminScreenProps) {
  return tab === 'settings' ? <SettingsTab /> : <OverviewTab />
}
