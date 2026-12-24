import { useEffect, useState } from 'react'
import { copyText } from '../../../core/clipboard'
import { formatDateTime } from '../../../core/format'
import { navigate } from '../../../core/router'
import { Button, Checkbox, Modal, Status, useToast } from '../../../ui'
import { useNow } from '../../kit'
import x from '../nodes/infra.module.css'
import { useInvalidateNodes, useServerInstances } from '../nodes/queries'
import { arrivedInstance } from './logic'
import type { ServerInstance } from './schemas'
import type { InstallSecret } from './server-actions'
import { installCommandWith } from './upgrade'

/** 等机器连上来时多久问一次面板 */
const POLL_MS = 3_000

/**
 * 接入弹窗：一条安装命令（含一次性令牌，脚本不再另要令牌；关掉就再也看不到），下面就地显示这台机器连上没有。
 * 参考 Cloudflare 建隧道那一步：命令与连接状态同屏，不用关掉弹窗回列表找。
 */
export function InstallModal({ secret, onClose }: { secret: InstallSecret; onClose: () => void }) {
  const toast = useToast()
  const invalidate = useInvalidateNodes()
  const now = useNow(POLL_MS)
  const [copied, setCopied] = useState(false)
  const [kernelDefense, setKernelDefense] = useState(false)
  // 打开弹窗时已有的机器：之后多出来的、或换了证书的主机器才算这条命令接上的
  const [before, setBefore] = useState<readonly ServerInstance[] | null>(null)
  const [arrived, setArrived] = useState<ServerInstance | null>(null)
  const expired = !arrived && now.getTime() >= new Date(secret.expiresAt).getTime()
  const instances = useServerInstances(secret.serverId, arrived || expired ? false : POLL_MS)
  const command = installCommandWith(secret.command, kernelDefense)

  // 只认打开之后取回来的，缓存里的旧名单可能漏了刚加进来的机器
  if (before === null && instances.isFetchedAfterMount && instances.data) setBefore(instances.data)
  const found = before && instances.data ? arrivedInstance(before, instances.data, secret.join) : null
  if (found && !arrived) setArrived(found)

  const connected = arrived !== null
  useEffect(() => {
    if (connected) void invalidate()
  }, [connected, invalidate])

  const copy = () =>
    void copyText(command).then((ok) => {
      if (!ok) return toast('浏览器不允许写剪贴板，请手动选中复制', 'danger')
      setCopied(true)
      toast('安装命令已复制')
    })

  const replacing = !secret.join && before?.some((i) => i.main && i.identity_status === 'active')

  return (
    <Modal
      open={true}
      onClose={onClose}
      size={560}
      title={secret.title}
      subtitle={
        secret.join
          ? '新机器和现有机器共用一份配置，用哪台由 DNS 或转发决定。'
          : replacing
            ? '重新接入只换主机器的证书；怀疑私钥泄露，要逐台吊销。'
            : undefined
      }
      actions={
        <>
          <Button size="dialog" variant={secret.join && connected ? 'primary' : 'text'} onClick={onClose}>
            {connected ? '完成' : '关闭'}
          </Button>
          {secret.join ? null : (
            <Button
              size="dialog"
              variant={connected ? 'primary' : 'secondary'}
              onClick={() => {
                onClose()
                navigate('/nodes/nodes', { query: { new: secret.serverId } })
              }}
            >
              新建节点
            </Button>
          )}
        </>
      }
    >
      <div className={x.install}>
        <span>登录机器，用 root 执行：</span>
        <code className={x.installCode}>{command}</code>
        <div className={x.installTools}>
          <Checkbox
            label="同时装内核层防御（可选）"
            checked={kernelDefense}
            onChange={(e) => {
              setKernelDefense(e.target.checked)
              setCopied(false)
            }}
          />
          <Button size="sm" variant={connected || copied ? 'secondary' : 'primary'} disabled={expired} onClick={copy}>
            {copied ? '已复制 ✓' : '复制命令'}
          </Button>
        </div>
        {kernelDefense ? <span className={x.installHint}>机器上要有 nft；以后可用 --uninstall-kernel-defense 卸掉。</span> : null}
        <div className={x.installState} role="status">
          {arrived ? (
            <>
              <Status tone="ok">已连上</Status>
              <span className={x.installHint}>{[arrived.hostname, arrived.remote_ip].filter(Boolean).join(' · ')}</span>
            </>
          ) : expired ? (
            <>
              <Status tone="warn">命令已过期</Status>
              <span className={x.installHint}>关掉后重新签发</span>
            </>
          ) : (
            <>
              <Status tone="progress">等机器连上来…</Status>
              <span className={x.installHint}>命令 {formatDateTime(secret.expiresAt)} 前有效，关闭后不再显示</span>
            </>
          )}
        </div>
      </div>
    </Modal>
  )
}
