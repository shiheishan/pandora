import { useState } from 'react'
import { useSaveForm } from '../../../components/ui/save-scope'
import { useApi } from '../../../shell/runtime'
import { Button, QueryView, TextArea } from '../../../ui'
import { Fold } from '../../kit'
import { clashMetaDNSError, subscriptionExtrasSchema, type SubscriptionExtras } from './subscription'
import { useFailure, useInvalidateSubscription, useSubscriptionExtras } from './subscription-queries'
import css from './subscription.module.css'

const PLACEHOLDER = `enhanced-mode: fake-ip
fake-ip-range: 198.18.0.1/16
default-nameserver: [223.5.5.5, 119.29.29.29]
nameserver: ["https://223.5.5.5/dns-query#DIRECT", "https://1.12.12.12/dns-query#DIRECT"]
fallback: ["https://1.1.1.1/dns-query#节点选择", "https://8.8.8.8/dns-query#节点选择"]
fallback-filter:
  geoip: true
  geoip-code: CN
proxy-server-nameserver: ["https://223.5.5.5/dns-query#DIRECT"]`

/** 模板与域名页的「Clash Meta 自定义 DNS」：填了就整段替换 Clash Meta 订阅的 dns 段，清空用内置模板，保存后下一次拉取生效 */
export function ClashMetaDNS() {
  const settings = useSubscriptionExtras()
  return (
    <QueryView query={settings} rows={1} empty={null}>
      {(saved) => <ClashMetaDNSForm saved={saved} />}
    </QueryView>
  )
}

function ClashMetaDNSForm({ saved }: { saved: SubscriptionExtras }) {
  const api = useApi()
  const fail = useFailure()
  const invalidate = useInvalidateSubscription()
  const custom = saved.clash_meta_dns !== ''
  const [open, setOpen] = useState(custom)
  const form = useSaveForm({
    saved: { text: saved.clash_meta_dns },
    build: ({ text }) => {
      if (text === saved.clash_meta_dns) return null
      const msg = clashMetaDNSError(text)
      return msg ? { errors: { clash_meta_dns: msg } } : { body: { clash_meta_dns: text } }
    },
    send: async (body: { clash_meta_dns: string }) => {
      await api.post('v1/settings/subscription', subscriptionExtrasSchema, { body })
      await invalidate()
      return body.clash_meta_dns.trim() === '' ? '已恢复内置 DNS，下一次拉取订阅生效' : '自定义 DNS 已保存，下一次拉取订阅生效'
    },
    fail,
    onInvalid: () => setOpen(true),
  })

  return (
    <Fold title="Clash Meta 自定义 DNS" hint={custom ? '正在用自定义内容' : '正在用内置模板'} open={open} onToggle={setOpen}>
      <div className={css.dns}>
        <TextArea
          label="dns 段内容"
          hint="只写 dns: 下面的键"
          mono
          rows={14}
          spellCheck={false}
          placeholder={PLACEHOLDER}
          {...form.text('text', 'clash_meta_dns')}
        />
        {form.form.text !== '' && (
          <Button size="sm" disabled={form.busy} onClick={() => form.edit({ text: '' }, 'clash_meta_dns')}>
            清空，改用内置模板
          </Button>
        )}
      </div>
    </Fold>
  )
}
