import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { href } from '../../../core/router'
import { useApi } from '../../../shell/runtime'
import { Button, Card, Input, QueryView, useToast } from '../../../ui'
import { useSiteSettings } from '../../site'
import { domainRoles, domainsSchema, hostOf, nodeUrlProblem, subscriptionHosts, subscriptionHostsSchema } from './domainsModel'
import { useFailure } from './queries'
import css from './theme.module.css'

const DOMAINS_KEY = ['admin', 'content', 'domains'] as const

/** 「域名分工」：官网、订阅、通信三类域名各管各的，通信域名在这里改，另两类只读并链到各自的页面 */
export function DomainsCard() {
  const api = useApi()
  const site = useSiteSettings()
  const domains = useQuery({
    queryKey: DOMAINS_KEY,
    queryFn: ({ signal }) => api.get('v1/settings/domains', domainsSchema, { signal }),
  })
  const subs = useQuery({
    queryKey: ['admin', 'content', 'domains', 'subscription'],
    queryFn: ({ signal }) => api.get('v1/subscription-domains', subscriptionHostsSchema, { signal }),
  })
  return (
    <Card title="域名分工" subtitle="每类域名只做自己的事，用错域名的请求一律 404">
      <QueryView query={domains} rows={3} empty={null}>
        {(d) => <DomainsBody stored={d.node.stored} fallback={d.node.fallback} siteUrl={site.data ? site.data.url || site.data.url_fallback : ''} subHosts={subscriptionHosts(subs.data?.groups ?? [])} />}
      </QueryView>
    </Card>
  )
}

function DomainsBody({ stored, fallback, siteUrl, subHosts }: { stored: string; fallback: string; siteUrl: string; subHosts: string[] }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const qc = useQueryClient()
  const [draft, setDraft] = useState<string | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})
  const value = draft ?? stored
  const effective = value.trim() || fallback
  const roles = domainRoles(siteUrl, subHosts, effective)
  const dirty = draft !== null && draft.trim() !== stored

  const save = useMutation({
    mutationFn: (nodeUrl: string) => api.post('v1/settings/domains', domainsSchema, { body: { node_url: nodeUrl } }),
    onSuccess: (r) => {
      toast(r.node.stored ? `通信域名已改为 ${hostOf(r.node.url)}，新签发的安装命令用它` : '通信域名已恢复为安装时的地址')
      setDraft(null)
      setErrors({})
      void qc.invalidateQueries({ queryKey: DOMAINS_KEY })
    },
    onError: (e) => fail(e, (f) => setErrors(f.url ? { url: f.url } : f)),
  })

  const submit = () => {
    const msg = nodeUrlProblem(value)
    if (msg) {
      setErrors({ url: msg })
      return
    }
    setErrors({})
    save.mutate(value.trim())
  }

  return (
    <div className={css.stack}>
      <div className={css.hint}>
        官网域名只开放用户端和后台，订阅域名只开放订阅链接与导入页，通信域名只开放节点一键安装与节点连接。
        {roles.same ? '现在三类用的是同一个域名，所以没有区别；分开以后，用错域名的请求直接 404。' : '三类域名已经分开，用错域名的请求直接 404。'}
      </div>
      <dl className={css.facts}>
        <dt>官网域名</dt>
        <dd>
          <code>{roles.site || '未设置'}</code>
          <span className={css.faint}>用户端、后台、支付回调。在上面的「主域名」里改。</span>
        </dd>
        <dt>订阅域名</dt>
        <dd>
          <code>{subHosts.length > 0 ? subHosts.join('、') : `${roles.site || '官网域名'}（沿用官网域名）`}</code>
          <span className={css.faint}>
            订阅链接与一键导入页。到 <a href={href('/nodes/subscription')}>节点与服务器 › 订阅下发</a> 添加，可按用户组分配。
          </span>
        </dd>
      </dl>
      <Input
        label="通信域名"
        placeholder={fallback || 'https://node.example.com'}
        hint={`节点一键安装命令里的下载地址与连接地址用它，安装脚本只在它上面开放。留空就用安装时的地址${fallback ? ` ${fallback}` : ''}。已装好的节点继续用原来的地址，不受影响；新域名要先解析到本机并配好证书。`}
        value={value}
        inputMode="url"
        spellCheck={false}
        error={errors.url}
        disabled={save.isPending}
        onChange={(e) => {
          setDraft(e.target.value)
          if (errors.url) setErrors({})
        }}
      />
      <div>
        <Button variant="primary" size="sm" disabled={!dirty} busy={save.isPending} onClick={submit}>
          保存通信域名
        </Button>
      </div>
    </div>
  )
}
