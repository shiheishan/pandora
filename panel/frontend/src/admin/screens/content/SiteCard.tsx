import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { useApi } from '../../../shell/runtime'
import { Button, Input, QueryView, Select, Skeleton, Switch, TextArea, useToast } from '../../../ui'
import { useAutoSave } from '../../kit'
import type { SiteSettings } from '../../site'
import { timezoneOptions } from './logic'
import { useFailure, useInvalidateContent, useSiteSettings } from './queries'
import { siteSettingsSchema } from './schemas'
import { siteBody, siteFormFrom, type SiteBody } from './siteForm'
import css from './theme.module.css'

/** 站点设置：名称、时区、SEO 改完即存；主域名要重新认证，保留保存按钮 */
export function SiteCard() {
  const site = useSiteSettings()
  if (site.isPending) return <Skeleton height={32} />
  if (site.isError)
    return (
      <QueryView query={site} empty={null}>
        {() => null}
      </QueryView>
    )
  return <SiteForm saved={site.data} />
}

function SiteForm({ saved }: { saved: SiteSettings }) {
  const api = useApi()
  const fail = useFailure()
  const invalidate = useInvalidateContent()
  const savedForm = siteFormFrom(saved)
  const auto = useAutoSave({
    saved: () => savedForm,
    build: siteBody,
    send: async (body: SiteBody) => {
      await api.post('v1/settings/site', siteSettingsSchema, { body })
      await invalidate('site')
    },
    fail,
  })
  const indexingStatus = auto.statusOf('allow_indexing')

  return (
    <>
      <div className={css.siteRow}>
        <Input label="站点名" maxLength={40} {...auto.text('name')} />
        <Select label="时区" options={timezoneOptions(saved.timezone)} {...auto.pick('timezone')} />
      </div>
      <p className={css.hint}>
        站点名用在浏览器标题、邮件和订阅配置名里；用户端用量图按天统计、后台收入趋势都按这个时区切日；修改只影响之后的数据，已记下的按日用量不重算。
      </p>
      <DomainField saved={saved} />
      <div className={css.siteSeo}>
        <Input
          label="搜索关键词"
          hint="用英文逗号分隔，写进用户端首页的 keywords；留空不写。最多 200 字"
          maxLength={200}
          {...auto.text('seo_keywords')}
        />
        <TextArea
          label="站点描述"
          hint="搜索结果与分享卡片里的简介；留空时用主题标语。最多 160 字"
          rows={2}
          maxLength={160}
          {...auto.text('seo_description')}
        />
        <Switch
          label={indexingStatus ? `允许搜索引擎收录用户端首页 · ${indexingStatus}` : '允许搜索引擎收录用户端首页'}
          {...auto.toggle('allow_indexing')}
        />
        <p className={css.hint}>
          关着时用户端首页带 noindex、robots.txt 整站不许抓；开了也只放行首页，登录后的页面、后台与订阅链接始终不收录。
        </p>
      </div>
    </>
  )
}

/** 主域名影响邮件、支付回调、订阅链接，要重新认证：保留「保存」按钮，不自动保存 */
function DomainField({ saved }: { saved: SiteSettings }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateContent()
  const [draft, setDraft] = useState<string | null>(null)
  const [error, setError] = useState('')
  const value = draft ?? saved.url ?? ''
  const dirty = draft !== null && draft.trim() !== (saved.url ?? '')
  const fallback = saved.url_fallback ?? ''

  const save = useMutation({
    mutationFn: (url: string) => api.post('v1/settings/site', siteSettingsSchema, { body: { url } }),
    onSuccess: (r) => {
      toast(r.url ? `主域名已改为 ${r.url}` : '主域名已恢复为安装时的地址')
      setDraft(null)
      setError('')
      void invalidate('site')
    },
    // 主域名的格式与连通都由服务端核对（开发环境也收 http），不通的 422 fields.url 显示在这一栏下面
    onError: (e) => fail(e, { fields: (f) => setError(f.url ?? '') }),
  })

  return (
    <div className={css.siteSeo}>
      <Input
        label="主域名"
        mono
        placeholder={fallback || 'https://panel.example.com'}
        hint={`只影响链接：邮件里的链接、支付回调与付完回跳、订阅链接、Telegram 机器人。nginx 和证书不会跟着变，要先把新域名配好；节点连面板的地址也不变。留空就用安装时的地址${fallback ? ` ${fallback}` : ''}。保存前会检查新地址能不能打开本面板`}
        value={value}
        maxLength={200}
        inputMode="url"
        autoComplete="off"
        spellCheck={false}
        error={error}
        disabled={save.isPending}
        onChange={(e) => {
          setDraft(e.target.value)
          setError('')
        }}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && dirty) save.mutate(value.trim())
        }}
      />
      <Button className={css.siteSave} size="sm" disabled={!dirty} busy={save.isPending} onClick={() => save.mutate(value.trim())}>
        保存主域名
      </Button>
    </div>
  )
}
