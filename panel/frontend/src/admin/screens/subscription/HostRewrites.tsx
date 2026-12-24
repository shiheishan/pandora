import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { Popover, PopoverContent, PopoverTrigger } from '../../../components/ui/popover'
import { RowMenu } from '../../../components/ui/row-menu'
import { useApi } from '../../../shell/runtime'
import { Button, Card, Checkbox, Input, Switch, Table, useToast } from '../../../ui'
import { IconChevronDown } from '../../../ui/icons'
import {
  NO_DOH_FORMATS,
  REWRITE_CLIENTS,
  checkRewriteForm,
  rewriteClientLabel,
  subscriptionExtrasSchema,
  type HostRewrite,
} from './subscription'
import { useFailure, useInvalidateSubscription } from './subscription-queries'
import css from './HostRewrites.module.css'

/** 节点地址替换映射：像查找替换，在选中的客户端的订阅里把某个节点地址换成另一个地址 */
export function HostRewrites({ list }: { list: HostRewrite[] }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateSubscription()
  const [find, setFind] = useState('')
  const [replace, setReplace] = useState('')
  const [formats, setFormats] = useState<string[]>([])
  const [error, setError] = useState<string | undefined>()

  // 整张表一起保存：后端按整张表校验、写审计
  const save = useMutation({
    mutationFn: (rules: HostRewrite[]) => api.post('v1/settings/subscription', subscriptionExtrasSchema, { body: { host_rewrites: rules } }),
    onSuccess: () => invalidate(),
  })
  const busy = save.isPending

  const submit = () => {
    const out = checkRewriteForm(find, replace, formats)
    if (!out.ok) {
      setError(out.error)
      return
    }
    setError(undefined)
    save.mutate([...list, out.rule], {
      onSuccess: () => {
        toast(`已添加：${out.rule.find} → ${out.rule.replace}，之后拉取的订阅生效，客户端要更新订阅`)
        setFind('')
        setReplace('')
        setFormats([])
      },
      onError: (e) => fail(e, (fields) => setError(fields.host_rewrites ?? '保存失败')),
    })
  }

  const setEnabled = (i: number, enabled: boolean) => {
    save.mutate(
      list.map((r, j) => (j === i ? { ...r, enabled } : r)),
      { onError: (e) => fail(e) },
    )
  }

  // 移除不再确认（第 3 批轻量化）：直接生效，toast 带「撤销」= 把移除前的整张表原样存回
  const removeNow = async (i: number) => {
    const before = list
    const gone = list[i]
    try {
      await save.mutateAsync(list.filter((_, j) => j !== i))
      toast(`已移除 ${gone?.find ?? ''} 的替换，客户端要更新订阅才会改回去`, 'ok', {
        action: {
          label: '撤销',
          onClick: () => save.mutate(before, { onSuccess: () => toast(`已撤销，${gone?.find ?? ''} 的替换恢复`), onError: (e) => fail(e) }),
        },
      })
    } catch (e) {
      fail(e)
    }
  }

  const onKey = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter') {
      e.preventDefault()
      submit()
    }
  }

  return (
    <Card title="替换映射" flush>
      <div className={css.addBox}>
        <div className={css.addRow}>
          <Input
            aria-label="查找"
            mono
            size="sm"
            placeholder="查找：节点地址，如 203.0.113.10 或 a.example.com"
            value={find}
            disabled={busy}
            fieldClassName={css.input}
            onChange={(e) => setFind(e.target.value)}
            onKeyDown={onKey}
          />
          <Input
            aria-label="替换成"
            mono
            size="sm"
            placeholder="替换成：IPv6 或域名，如 v6.example.com"
            value={replace}
            disabled={busy}
            fieldClassName={css.input}
            error={error}
            onChange={(e) => setReplace(e.target.value)}
            onKeyDown={onKey}
          />
          <ClientPicker value={formats} disabled={busy} onChange={setFormats} />
          <Button size="sm" disabled={busy} busy={busy} onClick={submit}>
            添加
          </Button>
        </div>
      </div>
      <Table
        label="替换映射"
        rows={list}
        rowKey={(r) => `${r.find}|${r.formats.join(',')}`}
        empty="还没有替换，订阅里写的是节点原来的地址。"
        columns={[
          {
            key: 'rule',
            header: '查找 → 替换成',
            mono: true,
            render: (r) => (
              <span className={css.wrap}>
                {r.find}
                <span className={css.arrow}>→</span>
                {r.replace}
              </span>
            ),
          },
          { key: 'clients', header: '适用客户端', fill: true, render: (r) => r.formats.map(rewriteClientLabel).join('、') },
          {
            key: 'enabled',
            header: '启用',
            render: (r) => {
              const i = list.indexOf(r)
              return <Switch aria-label={`启用 ${r.find} 的替换`} checked={r.enabled} disabled={busy} onChange={(e) => setEnabled(i, e.target.checked)} />
            },
          },
          {
            key: 'actions',
            header: '',
            align: 'right',
            render: (r) => (
              <RowMenu name={r.find} entries={[{ key: 'remove', label: '移除', danger: true, disabled: busy, onSelect: () => void removeNow(list.indexOf(r)) }]} />
            ),
          },
        ]}
      />
    </Card>
  )
}

/** 适用客户端：十一种收进一个下拉多选，按钮上写选了几种 */
function ClientPicker({ value, disabled, onChange }: { value: readonly string[]; disabled: boolean; onChange: (next: string[]) => void }) {
  const text = value.length === 0 ? '选客户端' : value.length === REWRITE_CLIENTS.length ? '全部客户端' : value.length === 1 ? rewriteClientLabel(value[0]!) : `${value.length} 种客户端`
  return (
    <Popover>
      <PopoverTrigger disabled={disabled} className={css.picker} aria-label={`适用客户端：${text}`}>
        <span className={css.pickerText}>{text}</span>
        <IconChevronDown />
      </PopoverTrigger>
      <PopoverContent align="end" aria-label="适用客户端">
        <div className={css.pickerQuick}>
          <Button size="xs" variant="text" onClick={() => onChange([...NO_DOH_FORMATS])}>
            不支持 DoH 的
          </Button>
          <Button size="xs" variant="text" onClick={() => onChange(REWRITE_CLIENTS.map((c) => c.value))}>
            全选
          </Button>
          <Button size="xs" variant="text" disabled={value.length === 0} onClick={() => onChange([])}>
            清空
          </Button>
        </div>
        {REWRITE_CLIENTS.map((c) => (
          <Checkbox
            key={c.value}
            small
            label={c.label}
            checked={value.includes(c.value)}
            onChange={(e) => onChange(e.target.checked ? [...value, c.value] : value.filter((x) => x !== c.value))}
          />
        ))}
      </PopoverContent>
    </Popover>
  )
}
