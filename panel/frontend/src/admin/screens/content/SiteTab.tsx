import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { useApi } from '../../../shell/runtime'
import { Button, Card, Input, QueryView, Select, Skeleton, Switch, TextArea, useToast } from '../../../ui'
import type { SiteSettings } from '../../site'
import { timezoneOptions } from './logic'
import { useFailure, useInvalidateContent, useSiteSettings } from './queries'
import { siteSettingsSchema } from './schemas'
import { DownloadsCard } from './DownloadsCard'
import { DomainsCard } from './DomainsCard'
import { HomeCard } from './HomeCard'
import css from './theme.module.css'

/** 「站点设置」页签：站点名、时区、主域名与搜索收录，用户端首页，客户端下载入口 */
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


// ---------------------------------------------------------------------------
// 站点设置：站点名 + 时区 + SEO，只提交改了的键
// ---------------------------------------------------------------------------
// 与 Go 的 unicode.IsControl 同口径（C0、DEL、C1）
// eslint-disable-next-line no-control-regex
const SEO_CONTROL = /[\u0000-\u001f\u007f-\u009f]/

function SiteCard() {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateContent()
  const site = useSiteSettings()
  const [name, setName] = useState<string | null>(null)
  const [picked, setPicked] = useState<string | null>(null)
  const [keywords, setKeywords] = useState<string | null>(null)
  const [description, setDescription] = useState<string | null>(null)
  const [indexing, setIndexing] = useState<boolean | null>(null)
  const [url, setURL] = useState<string | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const current = site.data
  const nameValue = name ?? current?.name ?? ''
  const tzValue = picked ?? current?.timezone ?? ''
  const keywordsValue = keywords ?? current?.seo_keywords ?? ''
  const descriptionValue = description ?? current?.seo_description ?? ''
  const indexingValue = indexing ?? current?.allow_indexing ?? false
  const urlValue = url ?? current?.url ?? ''
  const urlFallback = current?.url_fallback ?? ''

  const dirty =
    (name !== null && name.trim() !== current?.name) ||
    (picked !== null && picked !== current?.timezone) ||
    (keywords !== null && keywords.trim() !== (current?.seo_keywords ?? '')) ||
    (description !== null && description.trim() !== (current?.seo_description ?? '')) ||
    (indexing !== null && indexing !== (current?.allow_indexing ?? false)) ||
    (url !== null && url.trim() !== (current?.url ?? ''))

  const save = useMutation({
    mutationFn: (body: Partial<Omit<SiteSettings, 'url_fallback'>>) => api.post('v1/settings/site', siteSettingsSchema, { body }),
    onSuccess: (r, vars) => {
      const changed = Object.keys(vars)
      if (changed.length >= 2) {
        toast('站点设置已保存')
      } else if (changed.length === 1) {
        const k = changed[0]
        if (k === 'name') toast(`站点名已改为「${r.name}」`)
        else if (k === 'timezone') toast(`站点时区已改为 ${r.timezone}`)
        else if (k === 'seo_keywords') toast('关键词已保存')
        else if (k === 'seo_description') toast('站点描述已保存')
        else if (k === 'allow_indexing') toast(r.allow_indexing ? '已允许搜索引擎收录用户端首页' : '已关闭搜索引擎收录')
        else if (k === 'url') toast(r.url ? `主域名已改为 ${r.url}` : '主域名已恢复为安装时的地址')
      }
      setName(null)
      setPicked(null)
      setKeywords(null)
      setDescription(null)
      setIndexing(null)
      setURL(null)
      setErrors({})
      void invalidate('site')
    },
    onError: (error) => fail(error, { fields: setErrors }),
  })

  const submit = () => {
    const nameTrimmed = nameValue.trim()
    const keywordsTrimmed = keywordsValue.trim()
    const descriptionTrimmed = descriptionValue.trim()
    const nameChanged = name !== null && name.trim() !== current?.name
    const tzChanged = picked !== null && picked !== current?.timezone
    const keywordsChanged = keywords !== null && keywords.trim() !== (current?.seo_keywords ?? '')
    const descriptionChanged = description !== null && description.trim() !== (current?.seo_description ?? '')
    const indexingChanged = indexing !== null && indexing !== (current?.allow_indexing ?? false)
    const urlTrimmed = urlValue.trim()
    const urlChanged = url !== null && urlTrimmed !== (current?.url ?? '')

    const errs: Record<string, string> = {}
    if (nameChanged) {
      if (!nameTrimmed) {
        errs.name = '站点名必填'
      } else if ([...nameTrimmed].length > 40) {
        errs.name = '站点名最多 40 个字'
      }
    }
    if (keywordsChanged) {
      if ([...keywordsTrimmed].length > 200) {
        errs.seo_keywords = '关键词最多 200 个字'
      } else if (SEO_CONTROL.test(keywordsTrimmed)) {
        errs.seo_keywords = '关键词不能包含换行或控制字符'
      }
    }
    if (descriptionChanged) {
      if ([...descriptionTrimmed].length > 160) {
        errs.seo_description = '站点描述最多 160 个字'
      } else if (SEO_CONTROL.test(descriptionTrimmed)) {
        errs.seo_description = '站点描述不能包含换行或控制字符'
      }
    }
    if (Object.keys(errs).length > 0) {
      setErrors((prev) => ({ ...prev, ...errs }))
      return
    }

    const body: Partial<Omit<SiteSettings, 'url_fallback'>> = {}
    if (nameChanged) body.name = nameTrimmed
    if (tzChanged) body.timezone = picked!
    if (keywordsChanged) body.seo_keywords = keywordsTrimmed
    if (descriptionChanged) body.seo_description = descriptionTrimmed
    if (indexingChanged) body.allow_indexing = indexing!
    // 主域名的格式与连通都由服务端核对（开发环境也收 http），不通的 422 fields.url 显示在这一栏下面
    if (urlChanged) body.url = urlTrimmed
    save.mutate(body)
  }

  if (site.isPending) return <Skeleton height={32} />
  if (site.isError)
    return (
      <QueryView query={site} empty={null}>
        {() => null}
      </QueryView>
    )
  return (
    <>
      <div className={css.siteRow}>
        <Input
          label="站点名"
          value={nameValue}
          maxLength={40}
          error={errors.name}
          disabled={save.isPending}
          onChange={(e) => {
            setName(e.target.value)
            if (errors.name) setErrors((prev) => ({ ...prev, name: '' }))
          }}
        />
        <Select
          label="时区"
          value={tzValue}
          error={errors.timezone}
          disabled={save.isPending}
          options={timezoneOptions(current?.timezone)}
          onChange={(e) => {
            setPicked(e.target.value)
            if (errors.timezone) setErrors((prev) => ({ ...prev, timezone: '' }))
          }}
        />
      </div>
      <p className={css.hint}>
        站点名用在浏览器标题、邮件和订阅配置名里；用户端用量图按天统计、后台收入趋势都按这个时区切日；修改只影响之后的数据，已记下的按日用量不重算。
      </p>
      <div className={css.siteSeo}>
        <Input
          label="主域名"
          mono
          placeholder={urlFallback || 'https://panel.example.com'}
          hint={`只影响链接：邮件里的链接、支付回调与付完回跳、订阅链接、Telegram 机器人。nginx 和证书不会跟着变，要先把新域名配好；节点连面板的域名在下面的「域名分工」里单独设。留空就用安装时的地址${urlFallback ? ` ${urlFallback}` : ''}。保存前会检查新地址能不能打开本面板`}
          value={urlValue}
          maxLength={200}
          inputMode="url"
          autoComplete="off"
          spellCheck={false}
          error={errors.url}
          disabled={save.isPending}
          onChange={(e) => {
            setURL(e.target.value)
            if (errors.url) setErrors((prev) => ({ ...prev, url: '' }))
          }}
        />
      </div>
      <div className={css.siteSeo}>
        <Input
          label="搜索关键词"
          hint="用英文逗号分隔，写进用户端首页的 keywords；留空不写。最多 200 字"
          value={keywordsValue}
          maxLength={200}
          error={errors.seo_keywords}
          disabled={save.isPending}
          onChange={(e) => {
            setKeywords(e.target.value)
            if (errors.seo_keywords) setErrors((prev) => ({ ...prev, seo_keywords: '' }))
          }}
        />
        <TextArea
          label="站点描述"
          hint="搜索结果与分享卡片里的简介；留空时用主题标语。最多 160 字"
          value={descriptionValue}
          rows={2}
          maxLength={160}
          error={errors.seo_description}
          disabled={save.isPending}
          onChange={(e) => {
            setDescription(e.target.value)
            if (errors.seo_description) setErrors((prev) => ({ ...prev, seo_description: '' }))
          }}
        />
        <Switch
          label="允许搜索引擎收录用户端首页"
          checked={indexingValue}
          disabled={save.isPending}
          onChange={(e) => {
            setIndexing(e.target.checked)
          }}
        />
        <p className={css.hint}>
          关着时用户端首页带 noindex、robots.txt 整站不许抓；开了也只放行首页，登录后的页面、后台与订阅链接始终不收录。
        </p>
        <Button className={css.siteSave} size="sm" disabled={!dirty} busy={save.isPending} onClick={submit}>
          保存
        </Button>
      </div>
    </>
  )
}
