import { useState } from 'react'
import { copyText } from '../../../core/clipboard'
import { HoldButton, useToast } from '../../../ui'
import { Btn, Meta, Sheet } from '../../kit'
import { useChangeDomain, type useDomain } from './queries'
import css from './Reseller.module.css'
import g from './Gift.module.css'

const labels = { none: '', pending: '待验证', issuing: '证书签发中', active: '已启用', failed: '未能启用' }

function CopyLine({ label, value }: { label: string; value: string }) {
  const toast = useToast()
  async function copy() {
    if (await copyText(value)) toast(`已复制${label}`)
    else toast('请手动选中复制', 'danger')
  }
  return (
    <div className={g.line}>
      <div className={g.main}>
        <Meta>{label}</Meta>
        <span className={g.mono}>{value}</span>
      </div>
      <Btn size="sm" tone="soft" aria-label={`复制${label}`} onClick={() => void copy()}>复制</Btn>
    </div>
  )
}

export function GiftDomain({ active, url, platform, query }: { active: boolean; url: string; platform: string; query: ReturnType<typeof useDomain> }) {
  const domain = query.data
  const change = useChangeDomain()
  const [open, setOpen] = useState(false)
  const toast = useToast()
  const bound = domain && domain.status !== 'none'
  const verify = domain?.status === 'pending' || domain?.status === 'failed'
  function close() {
    setOpen(false)
    change.reset()
  }
  async function remove() {
    await change.mutateAsync('remove')
    close()
    toast('已解绑，改用平台地址')
  }
  return (
    <section className={g.stack} aria-label="兑换入口">
      {url ? <CopyLine label={url === platform ? '兑换地址' : '本店管理的兑换码地址'} value={url} /> : <Meta>暂时没有可用的兑换地址</Meta>}
      {platform && platform !== url && <CopyLine label="平台备用地址（密码卡只能用此地址）" value={platform} />}
      {/* 生产的分销订阅域名挂着 CDN 代理，店铺域名签不出证书，不再开放新绑定；已绑定的只能管理或解绑 */}
      {(bound || query.isError) && <div className={g.line}>
        <Meta>{bound ? `${domain.host} · ${labels[domain.status]}` : '域名信息加载失败'}</Meta>
        {query.isError ? <Btn tone="text" size="sm" onClick={() => void query.refetch()}>重新加载域名</Btn> :
          <Btn tone="text" size="sm" disabled={!active} onClick={() => setOpen(true)}>管理域名</Btn>}
      </div>}
      {bound && <Sheet open={open} onClose={close} title="管理域名" dismissible={!change.isPending} actions={<>
          <HoldButton variant="danger" disabled={change.isPending} onConfirm={remove} confirmAgainLabel="再点一次确认解绑" doneLabel="已解绑">按住解绑</HoldButton>
          {verify ? <Btn busy={change.isPending} onClick={() => change.mutate('verify')}>验证域名</Btn> : <Btn onClick={close} disabled={change.isPending}>好了</Btn>}
        </>
      }>
        <div className={g.stack}>
          <b className={g.mono}>{domain.host} · {labels[domain.status]}</b>
          {verify && <p className={css.p}>在域名服务商处添加以下两条 DNS 记录，等解析生效后再验证。</p>}
          {domain.status === 'issuing' && <p className={css.p}>证书签发后自动启用。现在请先发平台地址。</p>}
          {domain.txt_name && <CopyLine label="TXT 名称" value={domain.txt_name} />}
          {domain.txt_value && <CopyLine label="TXT 值" value={domain.txt_value} />}
          {domain.target && <CopyLine label={`CNAME 目标（${domain.host}）`} value={domain.target} />}
          <p className={css.warn}>解绑后这个域名不能再兑换，请把平台地址发给买家。</p>
          {change.error && <p className={css.error} role="alert">{change.error.message}</p>}
        </div>
      </Sheet>}
    </section>
  )
}
