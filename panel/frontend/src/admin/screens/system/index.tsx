import type { AdminScreenProps } from '../index'
import { SiteTab } from '../content/SiteTab'
import { ThemeTab } from '../content/ThemeTab'
import { ChannelsTab } from './ChannelsTab'
import { HooksTab } from './HooksTab'
import { TemplatesTab } from './TemplatesTab'

export default function System({ tab }: AdminScreenProps) {
  switch (tab) {
    case 'notify':
      return <ChannelsTab />
    case 'templates':
      return <TemplatesTab />
    case 'hooks':
      return <HooksTab />
    case 'theme':
      return <ThemeTab />
    default:
      return <SiteTab />
  }
}
