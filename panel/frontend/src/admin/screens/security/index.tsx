import type { AdminScreenProps } from '../index'
import { AccessTab } from './AccessTab'
import { AuditTab } from './AuditTab'
import { RiskTab } from './RiskTab'
import { SwitchesTab } from './SwitchesTab'
import { TraceTab } from './TraceTab'

export default function Security({ tab }: AdminScreenProps) {
  switch (tab) {
    case 'access':
      return <AccessTab />
    case 'trace':
      return <TraceTab />
    case 'audit':
      return <AuditTab />
    case 'switches':
      return <SwitchesTab />
    default:
      return <RiskTab />
  }
}
