import { Add01Icon, ArrowDown01Icon, ArrowUp01Icon, Delete02Icon } from '@hugeicons-pro/core-stroke-rounded'
import { useQuery } from '@tanstack/react-query'
import { useMemo, useRef } from 'react'
import { useSaveForm } from '../../../components/ui/save-scope'
import { useApi } from '../../../shell/runtime'
import { Button, Card, IconButton, Input, QueryView, Select } from '../../../ui'
import {
  DOWNLOAD_NAME_HINT,
  DOWNLOAD_PLATFORMS,
  DOWNLOADS_MAX,
  downloadsChange,
  validateDownloads,
  type DownloadDraft,
} from './downloads-form'
import { moveFaq } from './home-form'
import { useFailure, useInvalidateContent } from './queries'
import { downloadsSettingsSchema, type DownloadsSettings } from './schemas'
import css from './downloads.module.css'

function useDownloadsSettings() {
  const api = useApi()
  return useQuery({
    queryKey: ['admin', 'content', 'downloads'],
    queryFn: ({ signal }) => api.get('v1/settings/downloads', downloadsSettingsSchema, { signal }),
  })
}

/** 已保存的行按下标给 key：第一次改动时生成草稿，key 与渲染时一致，输入框不会因此重挂、丢焦点 */
function draftFromCurrent(apps: DownloadsSettings['apps']): DownloadDraft[] {
  return apps.map((a, i) => ({ key: `dl-saved-${i}`, ...a }))
}

export function DownloadsCard({ onInvalid }: { onInvalid: () => void }) {
  const settings = useDownloadsSettings()
  return (
    <Card title="客户端下载" subtitle="显示在用户端「添加到 App」里">
      <QueryView query={settings} shape="settings" rows={3} empty={null}>
        {(current) => <DownloadsForm current={current} onInvalid={onInvalid} />}
      </QueryView>
    </Card>
  )
}

function DownloadsForm({ current, onInvalid }: { current: DownloadsSettings; onInvalid: () => void }) {
  const api = useApi()
  const fail = useFailure()
  const invalidate = useInvalidateContent()
  const keyRef = useRef(0)
  const saved = useMemo(() => ({ apps: draftFromCurrent(current.apps) }), [current])
  const form = useSaveForm({
    saved,
    build: (f: { apps: DownloadDraft[] }) => {
      const body = downloadsChange(current, f.apps)
      if (body === null) return null
      const errors = validateDownloads(body.apps)
      return Object.keys(errors).length > 0 ? { errors } : { body }
    },
    send: async (body: DownloadsSettings) => {
      await api.post('v1/settings/downloads', downloadsSettingsSchema, { body })
      await invalidate('downloads')
    },
    fail,
    onInvalid,
  })
  const { busy: pending, errors } = form
  const list = form.form.apps
  // 增删、换位置后下标对不上旧错误，整组清掉
  const setList = (apps: DownloadDraft[]) => form.edit({ apps }, 'apps')
  const edit = (i: number, patch: Partial<DownloadDraft>) =>
    form.edit({ apps: list.map((row, j) => (j === i ? { ...row, ...patch } : row)) }, `apps.${i}.${Object.keys(patch)[0]}`)

  return (
    <div className={css.body}>
      <div className={css.head}>
        <span className={css.count}>
          {list.length} / {DOWNLOADS_MAX}
        </span>
      </div>
      {list.length === 0 ? (
        <p className={css.hint}>还没有下载地址。{DOWNLOAD_NAME_HINT}。</p>
      ) : (
        <ol className={css.list}>
          {list.map((item, i) => (
            <li key={item.key} className={css.item}>
              <div className={css.fields}>
                <Select
                  label={`系统 ${i + 1}`}
                  placeholder="选系统"
                  options={DOWNLOAD_PLATFORMS}
                  value={item.platform}
                  error={errors[`apps.${i}.platform`]}
                  disabled={pending}
                  onChange={(e) => edit(i, { platform: e.target.value })}
                />
                <Input
                  label={`App 名称 ${i + 1}`}
                  maxLength={40}
                  value={item.name}
                  error={errors[`apps.${i}.name`]}
                  disabled={pending}
                  onChange={(e) => edit(i, { name: e.target.value })}
                />
                <Input
                  label={`下载地址 ${i + 1}`}
                  placeholder="https://"
                  inputMode="url"
                  maxLength={500}
                  mono
                  value={item.url}
                  error={errors[`apps.${i}.url`]}
                  disabled={pending}
                  onChange={(e) => edit(i, { url: e.target.value })}
                />
              </div>
              <div className={css.tools}>
                <IconButton
                  label={`上移第 ${i + 1} 条`}
                  icon={ArrowUp01Icon}
                  size="sm"
                  disabled={pending || i === 0}
                  onClick={() => setList(moveFaq(list, i, -1))}
                />
                <IconButton
                  label={`下移第 ${i + 1} 条`}
                  icon={ArrowDown01Icon}
                  size="sm"
                  disabled={pending || i === list.length - 1}
                  onClick={() => setList(moveFaq(list, i, 1))}
                />
                <IconButton
                  label={`删除第 ${i + 1} 条`}
                  icon={Delete02Icon}
                  size="sm"
                  disabled={pending}
                  onClick={() => setList(list.filter((_, j) => j !== i))}
                />
              </div>
            </li>
          ))}
        </ol>
      )}
      {list.length > 0 && <p className={css.hint}>{DOWNLOAD_NAME_HINT}。</p>}
      {errors.apps && (
        <p className={css.error} role="alert">
          {errors.apps}
        </p>
      )}
      <div className={css.actions}>
        <Button
          size="sm"
          variant="secondary"
          icon={Add01Icon}
          disabled={pending || list.length >= DOWNLOADS_MAX}
          onClick={() => setList([...list, { key: `dl-new-${keyRef.current++}`, platform: '', name: '', url: '' }])}
        >
          添加一条
        </Button>
      </div>
    </div>
  )
}
