import { useId, useState } from 'react'
import { useSaveForm } from '../../../components/ui/save-scope'
import { SettingLine, SettingLines } from '../../../components/ui/setting-line'
import { useApi } from '../../../shell/runtime'
import { Card, Input, QueryView, Select, Switch, TextArea } from '../../../ui'
import { Fold } from '../../kit'
import type { SiteSettings } from '../../site'
import { timezoneOptions } from './logic'
import { useFailure, useInvalidateContent, useSiteSettings } from './queries'
import { siteSettingsSchema } from './schemas'
import { seoConfigured, siteBody, siteFormFrom, type SiteBody } from './site-form'

/** 站点设置：名称、时区，下面接搜索收录（SEO，配一次基本不动）的折叠组 */
export function SiteCard() {
  const site = useSiteSettings()
  return (
    <Card data-focus="site" title="站点设置">
      <QueryView query={site} shape="settings" rows={2} empty={null}>
        {(saved) => <SiteForm saved={saved} />}
      </QueryView>
    </Card>
  )
}

const SEO_KEYS = ['seo_keywords', 'seo_description', 'allow_indexing'] as const

function SiteForm({ saved }: { saved: SiteSettings }) {
  const api = useApi()
  const fail = useFailure()
  const invalidate = useInvalidateContent()
  const id = useId()
  const savedForm = siteFormFrom(saved)
  const form = useSaveForm({
    saved: savedForm,
    build: siteBody,
    send: async (body: SiteBody) => {
      await api.post('v1/settings/site', siteSettingsSchema, { body })
      await invalidate('site')
    },
    fail,
  })
  // 有已配置的内容时首次进来就展开；有校验错误时强制展开、不让合上
  const [seoOpen, setSeoOpen] = useState(() => seoConfigured(savedForm))
  const seoError = SEO_KEYS.some((k) => form.errors[k])

  return (
    <div className="flex flex-col gap-4">
      <SettingLines>
        <SettingLine label="站点名" htmlFor={`${id}-name`}>
          <Input id={`${id}-name`} maxLength={40} {...form.text('name')} />
        </SettingLine>
        <SettingLine label="时区" hint="只影响之后的数据">
          <Select aria-label="时区" options={timezoneOptions(saved.timezone)} {...form.text('timezone')} />
        </SettingLine>
      </SettingLines>
      <Fold title="搜索收录" hint="关键词、描述、是否收录" open={seoOpen || seoError} onToggle={(next) => !seoError && setSeoOpen(next)}>
        <SettingLines>
          <SettingLine label="搜索关键词" htmlFor={`${id}-kw`}>
            <Input id={`${id}-kw`} placeholder="用英文逗号分隔" maxLength={200} {...form.text('seo_keywords')} />
          </SettingLine>
          <SettingLine label="站点描述" hint="搜索结果里的简介" htmlFor={`${id}-desc`}>
            <TextArea id={`${id}-desc`} rows={2} maxLength={160} {...form.text('seo_description')} />
          </SettingLine>
          <SettingLine toggle label="允许搜索引擎收录首页">
            <Switch aria-label="允许搜索引擎收录首页" {...form.toggle('allow_indexing')} />
          </SettingLine>
        </SettingLines>
      </Fold>
    </div>
  )
}
