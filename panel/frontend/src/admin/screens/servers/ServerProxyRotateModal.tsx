import { useQuery } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useApi } from '../../../shell/runtime'
import { Button, Checkbox, HoldButton, Modal, Select } from '../../../ui'
import { Callout } from '../../kit'
import css from '../nodes/nodes.module.css'
import { serverPublicIp } from './logic'
import {
  DEFAULT_PROXY_ROTATION_GRACE,
  PROXY_ROTATION_GRACE_OPTIONS,
  PROXY_ROTATION_MAX_SERVERS,
  parseProxyRotationGraceHours,
  proxyRotationGraceHint,
  proxyRotationPreviewText,
  type ProxyRotationGraceValue,
} from './proxy-rotation'
import { proxyRotationResponse, type Server } from './schemas'
import { useRotateServerProxyIdentities } from './server-actions'

export function ServerProxyRotateModal({
  servers,
  initialServerIds,
  onClose,
}: {
  servers: readonly Server[]
  initialServerIds: readonly string[]
  onClose: () => void
}) {
  const api = useApi()
  const [picked, setPicked] = useState<Set<string>>(
    () => new Set(initialServerIds.filter((id) => servers.some((s) => s.id === id)).slice(0, PROXY_ROTATION_MAX_SERVERS)),
  )
  const [graceValue, setGraceValue] = useState<ProxyRotationGraceValue>(DEFAULT_PROXY_ROTATION_GRACE)
  const rotate = useRotateServerProxyIdentities(onClose)

  const selectedIds = useMemo(() => [...picked].sort(), [picked])
  const graceHours = parseProxyRotationGraceHours(graceValue)

  const preview = useQuery({
    queryKey: ['admin', 'servers', 'rotate-proxy-identities', 'preview', selectedIds],
    enabled: selectedIds.length > 0 && selectedIds.length <= PROXY_ROTATION_MAX_SERVERS,
    queryFn: () =>
      api.post('v1/servers/rotate-proxy-identities', proxyRotationResponse, {
        body: { server_ids: selectedIds, dry_run: true, grace_hours: 0 },
      }),
  })

  const toggle = (id: string, on: boolean) => {
    setPicked((prev) => {
      const next = new Set(prev)
      if (on) {
        if (next.size < PROXY_ROTATION_MAX_SERVERS) next.add(id)
      } else {
        next.delete(id)
      }
      return next
    })
  }

  const submit = async () => {
    if (selectedIds.length === 0 || selectedIds.length > PROXY_ROTATION_MAX_SERVERS) {
      throw new Error('invalid server selection')
    }
    await rotate.mutateAsync({ serverIds: selectedIds, graceHours })
  }

  return (
    <Modal open onClose={onClose} size="md" title="按服务器换身份" dismissible={!rotate.isPending}>
      <div className={css.stack}>
        <div className={css.faint}>
          节点机疑似泄露用户名单时，为可能出现在所选服务器名单上的全部订阅（含已过期、流量用完与有过独立节点授权的）更换新的代理凭据；订阅链接不变。
        </div>

        <Select
          label="旧凭据宽限期"
          options={PROXY_ROTATION_GRACE_OPTIONS}
          value={graceValue}
          disabled={rotate.isPending}
          hint={proxyRotationGraceHint(graceHours)}
          onChange={(e) => setGraceValue(e.target.value as ProxyRotationGraceValue)}
        />

        {servers.length > 1 ? (
          <div className={css.stack}>
            <div className={css.sectionTitle}>
              涉事服务器（已选 {selectedIds.length} / {PROXY_ROTATION_MAX_SERVERS} 台）
            </div>
            {servers.map((s) => {
              const checked = picked.has(s.id)
              const full = !checked && selectedIds.length >= PROXY_ROTATION_MAX_SERVERS
              const ip = serverPublicIp(s)
              return (
                <Checkbox
                  key={s.id}
                  checked={checked}
                  disabled={rotate.isPending || full}
                  title={full ? `一次最多选 ${PROXY_ROTATION_MAX_SERVERS} 台服务器` : undefined}
                  label={ip ? `${s.name}（${ip}）` : s.name}
                  onChange={(e) => toggle(s.id, e.target.checked)}
                />
              )
            })}
          </div>
        ) : null}

        {selectedIds.length === 0 ? (
          <div className={css.error}>请至少选择 1 台涉事服务器。</div>
        ) : preview.isError ? (
          <div className={css.error}>预览受影响订阅数失败，请稍后重试。</div>
        ) : preview.data ? (
          <Callout>{proxyRotationPreviewText(preview.data)}</Callout>
        ) : (
          <div className={css.faint}>正在统计受影响订阅范围…</div>
        )}

        <div className={css.formActions}>
          <Button size="dialog" variant="text" disabled={rotate.isPending} onClick={onClose}>
            取消
          </Button>
          <HoldButton
            size="dialog"
            variant="primary"
            busy={rotate.isPending}
            disabled={selectedIds.length === 0 || preview.isError}
            onConfirm={submit}
          >
            按住更换身份
          </HoldButton>
        </div>
      </div>
    </Modal>
  )
}
