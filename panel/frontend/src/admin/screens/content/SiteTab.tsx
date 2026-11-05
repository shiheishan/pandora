import { Card } from '../../../ui'
import { SiteCard } from './SiteCard'
import { DownloadsCard } from './DownloadsCard'
import { DomainsCard } from './DomainsCard'
import { HomeCard } from './HomeCard'
import css from './theme.module.css'

/** 「站点设置」页签：站点名、时区与搜索收录，用户端首页，客户端下载入口 */
export function SiteTab() {
  return (
    <div className={css.stack}>
      <Card title="站点设置">
        <SiteCard />
      </Card>

      <DomainsCard />

      <HomeCard />

      <DownloadsCard />
    </div>
  )
}
