import { useState } from 'react'
import { Button, Modal } from '../../../ui'
import { CopyButton } from '../../kit'
import { useFailure } from '../../actions'
import { useTestProvider, type Provider } from '../billing/queries'
import { callbackSetup, providerTestText } from './providers'

/**
 * 建完渠道的收尾：复制回调地址、测试连通、开始收款放在一处，不用再回列表的「⋯」里逐个找。
 * 不做也行：渠道已经建好，关掉后在列表里照样能做。
 */
export function ProviderCreated({ provider, onStart, onClose }: { provider: Provider; onStart: (p: Provider) => Promise<boolean>; onClose: () => void }) {
  const testProvider = useTestProvider()
  const fail = useFailure()
  const [testing, setTesting] = useState(false)
  const [starting, setStarting] = useState(false)
  const [tested, setTested] = useState<ReturnType<typeof providerTestText> | null>(null)

  const test = async () => {
    setTesting(true)
    setTested(null)
    try {
      setTested(providerTestText(await testProvider(provider.code)))
    } catch (e) {
      fail(e)
    } finally {
      setTesting(false)
    }
  }
  const start = async () => {
    setStarting(true)
    if (await onStart(provider)) onClose()
    else setStarting(false)
  }

  return (
    <Modal
      open
      size={520}
      onClose={onClose}
      dismissible={!starting}
      title={`${provider.display_name} 已创建`}
      actions={
        <>
          <Button size="dialog" onClick={onClose} disabled={starting}>
            先不收款
          </Button>
          <Button size="dialog" variant="primary" busy={starting} onClick={() => void start()}>
            开始收款
          </Button>
        </>
      }
    >
      <div data-slot="provider-created" className="flex flex-col divide-y divide-border">
        <section className="flex flex-col gap-2 pb-4">
          <h3 className="text-body font-semibold text-foreground">回调地址</h3>
          <div className="flex items-start justify-between gap-2 rounded-lg bg-sunken px-3 py-2">
            <code className="min-w-0 font-mono text-label break-all">{provider.notify_url}</code>
            <CopyButton value={provider.notify_url} label="复制回调地址" />
          </div>
          <p className="text-label text-muted-foreground">{callbackSetup(provider.adapter)}</p>
        </section>
        <section className="flex flex-col gap-2 pt-4">
          <div className="flex items-center justify-between gap-3">
            <h3 className="text-body font-semibold text-foreground">测试连通</h3>
            <Button size="sm" busy={testing} disabled={starting} onClick={() => void test()}>
              {tested ? '再测一次' : '测试'}
            </Button>
          </div>
          <p role="status" className={tested ? (tested.tone === 'ok' ? 'text-label text-success' : 'text-label text-destructive') : 'text-label text-muted-foreground'}>
            {tested?.text ?? '只发查询，不产生订单'}
          </p>
        </section>
      </div>
    </Modal>
  )
}
