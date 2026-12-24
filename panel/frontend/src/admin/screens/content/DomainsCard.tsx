import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useId } from 'react'
import { useSaveForm } from '../../../components/ui/save-scope'
import { SettingLine, SettingLines } from '../../../components/ui/setting-line'
import { href } from '../../../core/router'
import { useApi } from '../../../shell/runtime'
import { Card, Input, QueryView, Select } from '../../../ui'
import {
  domainsSchema,
  hostOf,
  NODE_TRANSPORTS,
  type NodeTransport,
  nodeUrlProblem,
  paymentBaseSchema,
  simpleSubscription,
  subscriptionHosts,
  subscriptionHostsSchema,
  subscriptionSaveBody,
  transportOrderWithPrimary,
  type SubscriptionGroups,
} from './domains-model'
import { useFailure, useSiteSettings } from './queries'
import { siteSettingsSchema } from './schemas'

const DOMAINS_KEY = ['admin', 'content', 'domains'] as const
const SUBS_KEY = ['admin', 'content', 'domains', 'subscription'] as const
const PAY_KEY = ['admin', 'content', 'domains', 'payment'] as const

/** 「域名分工」：官网、订阅、通信、支付四类域名各管各的，四类都能在这里改 */
export function DomainsCard() {
  const api = useApi()
  const site = useSiteSettings()
  const domains = useQuery({
    queryKey: DOMAINS_KEY,
    queryFn: ({ signal }) => api.get('v1/settings/domains', domainsSchema, { signal }),
  })
  const subs = useQuery({
    queryKey: SUBS_KEY,
    queryFn: ({ signal }) => api.get('v1/subscription-domains', subscriptionHostsSchema, { signal }),
  })
  const pay = useQuery({
    queryKey: PAY_KEY,
    queryFn: ({ signal }) => api.get('v1/payment-settings', paymentBaseSchema, { signal }),
  })
  return (
    <Card data-focus="domains" title="域名分工">
      <QueryView query={domains} shape="settings" rows={5} empty={null}>
        {(d) => (
          <DomainsBody
            node={d.node}
            transport={d.transport_order}
            site={site.data ? { stored: site.data.url, fallback: site.data.url_fallback } : null}
            groups={subs.data?.groups ?? null}
            payment={pay.data ? { stored: pay.data.notify_base_url, effective: pay.data.effective_base } : null}
          />
        )}
      </QueryView>
    </Card>
  )
}

interface BodyProps {
  node: { stored: string; fallback: string }
  transport: NodeTransport[]
  site: { stored: string; fallback: string } | null
  groups: SubscriptionGroups | null
  payment: { stored: string; effective: string } | null
}

function DomainsBody({ node, transport, site, groups, payment }: BodyProps) {
  const api = useApi()
  const qc = useQueryClient()
  const refresh = () => qc.invalidateQueries({ queryKey: ['admin'] })
  const siteUrl = site ? site.stored || site.fallback : ''
  const subHosts = subscriptionHosts(groups ?? [])
  const sub = groups ? simpleSubscription(groups) : null

  return (
    <SettingLines>
      {site && (
        <DomainEditor
          label="官网域名"
          hint="用户端、后台与邮件链接用它"
          saved={site.stored}
          placeholder={site.fallback || 'https://www.example.com'}
          save={(v) => api.post('v1/settings/site', siteSettingsSchema, { body: { url: v } })}
          after={refresh}
        />
      )}

      {sub && groups && sub.editable && (
        <DomainEditor
          label="订阅域名"
          hint="订阅链接与导入页用它"
          saved={sub.baseUrl}
          placeholder={siteUrl || 'https://sub.example.com'}
          save={(v) => api.put('v1/subscription-domains', subscriptionHostsSchema, { body: subscriptionSaveBody(groups, v) })}
          next={(v) => (v ? `订阅域名已改为 ${hostOf(v)}；还要登记到 PANDORA_SUB_DOMAINS 并配证书` : undefined)}
          after={refresh}
        />
      )}
      {sub && !sub.editable && (
        <SettingLine label="订阅域名" hint="订阅链接与导入页用它">
          <span className="text-body wrap-anywhere">{subHosts.join('、')}</span>
          <a className="mt-0.5 block text-label text-(--link) hover:text-(--link-hover)" href={href('/subscription/templates')}>
            到「模板与域名」管理
          </a>
        </SettingLine>
      )}

      <DomainEditor
        label="通信域名"
        hint="节点安装命令的下载地址用它"
        saved={node.stored}
        placeholder={node.fallback || 'https://node.example.com'}
        save={(v) => api.post('v1/settings/domains', domainsSchema, { body: { node_url: v } })}
        after={refresh}
      />

      <TransportPicker order={transport} after={refresh} />

      {payment && (
        <DomainEditor
          label="支付域名"
          hint="支付渠道的异步通知打到这里"
          saved={payment.stored}
          placeholder={siteUrl || 'https://pay.example.com'}
          save={(v) => api.put('v1/payment-settings', paymentBaseSchema, { body: { notify_base_url: v } })}
          next={(v) => (v ? `支付域名已改为 ${hostOf(v)}；渠道后台登记的回调地址要同步改，原地址先别停` : '支付域名已清掉，回调沿用官网域名；渠道后台登记的地址要同步改')}
          after={refresh}
        />
      )}
    </SettingLines>
  )
}

/** 节点通道的主用传输：其余两条按缺省顺序兜底，节点下一次建流（重连）时按新顺序走 */
function TransportPicker({ order, after }: { order: NodeTransport[]; after: () => Promise<unknown> }) {
  const api = useApi()
  const fail = useFailure()
  const labelOf = (v: NodeTransport) => NODE_TRANSPORTS.find((t) => t.value === v)?.label ?? v
  const form = useSaveForm({
    saved: { primary: order[0] ?? 'grpc' },
    build: (f: { primary: NodeTransport }, saved) => (f.primary === saved.primary ? null : { body: f.primary }),
    send: async (primary: NodeTransport) => {
      await api.post('v1/settings/domains', domainsSchema, { body: { transport_order: transportOrderWithPrimary(primary) } })
      await after()
      return `节点主用通道已改为 ${labelOf(primary)}，各节点重连后生效`
    },
    fail,
  })
  const picked = NODE_TRANSPORTS.find((t) => t.value === form.form.primary)
  return (
    <SettingLine label="节点主用通道" hint={`${picked?.hint ?? ''}。不通时自动换另外两条`}>
      <Select aria-label="节点主用通道" options={NODE_TRANSPORTS.map((t) => ({ value: t.value, label: t.label }))} {...form.text('primary', 'transport_order')} />
    </SettingLine>
  )
}

interface EditorProps {
  label: string
  hint: string
  /** 后台存的值；空 = 用缺省 */
  saved: string
  placeholder: string
  save: (value: string) => Promise<unknown>
  /** 存成后管理员还要接着做的事；没有就不写 */
  next?: (value: string) => string | undefined
  after: () => Promise<unknown>
}

/** 一类域名：各自一个接口，所以各登记一块；本地先校验格式，服务端的字段错误显示在输入框下面 */
function DomainEditor({ label, hint, saved, placeholder, save, next, after }: EditorProps) {
  const fail = useFailure()
  const id = useId()
  const form = useSaveForm({
    saved: { url: saved },
    build: (f, was) => {
      const url = f.url.trim()
      if (url === was.url) return null
      const problem = nodeUrlProblem(url)
      return problem ? { errors: { url: problem } } : { body: url }
    },
    send: async (url: string) => {
      await save(url)
      await after()
      return next?.(url)
    },
    fail,
  })
  // 四个接口的字段名不同（url / node_url / notify_base_url / base_url），这一行只有一个输入框，取第一条
  const error = Object.values(form.errors).find((v) => v !== '')
  return (
    <SettingLine label={label} hint={hint} htmlFor={id}>
      <Input
        id={id}
        placeholder={placeholder}
        value={form.form.url}
        inputMode="url"
        spellCheck={false}
        error={error}
        disabled={form.busy}
        onChange={(e) => {
          form.edit({ url: e.target.value })
          form.clearErrors()
        }}
      />
    </SettingLine>
  )
}
