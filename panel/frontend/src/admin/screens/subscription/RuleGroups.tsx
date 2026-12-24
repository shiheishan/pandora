import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { RowMenu } from '../../../components/ui/row-menu'
import type { SaveResult } from '../../../components/ui/save-scope-logic'
import { useSaveSection } from '../../../components/ui/save-scope'
import { useApi } from '../../../shell/runtime'
import { Button, Card, Input, QueryView, Switch, Tag, TextArea } from '../../../ui'
import { IconChevronDown } from '../../../ui/icons'
import {
  MAX_RULE_GROUPS,
  RULE_TYPES,
  checkDrafts,
  draftFrom,
  draftChanges,
  groupFrom,
  groupSummary,
  newDraft,
  presetNote,
  ruleGroupsResponseSchema,
  type RuleGroup,
  type RuleGroupDraft,
} from './rule-groups'
import { SUB_KEY, useFailure, useInvalidateSubscription } from './subscription-queries'
import css from './RuleGroups.module.css'

const PATH = 'v1/settings/subscription/rule-groups'

/** 订阅下发页的「分流规则」：每组收成一行（开关、几条规则），点开改组名、国家与规则；整份从保存条提交 */
export function RuleGroups() {
  const api = useApi()
  const query = useQuery({
    queryKey: [...SUB_KEY, 'rule-groups'],
    queryFn: ({ signal }) => api.get(PATH, ruleGroupsResponseSchema, { signal }),
  })
  return (
    <QueryView query={query} rows={4} empty={null}>
      {(data) => <RuleGroupsForm key={JSON.stringify(data.rule_groups)} saved={data.rule_groups} />}
    </QueryView>
  )
}

function RuleGroupsForm({ saved }: { saved: RuleGroup[] }) {
  const api = useApi()
  const fail = useFailure()
  const invalidate = useInvalidateSubscription()
  const [drafts, setDrafts] = useState<RuleGroupDraft[]>(() => saved.map(draftFrom))
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set())
  const [busy, setBusy] = useState(false)

  const update = (key: string, patch: Partial<RuleGroupDraft>) => setDrafts((cur) => cur.map((d) => (d.key === key ? { ...d, ...patch } : d)))
  const toggle = (key: string) =>
    setOpen((cur) => {
      const next = new Set(cur)
      if (!next.delete(key)) next.add(key)
      return next
    })
  const add = () => {
    const draft = newDraft()
    setDrafts((cur) => [...cur, draft])
    toggle(draft.key)
  }
  /** 标错并展开出错的组：收着的组看不到错在哪 */
  const reject = (fields: Record<string, string>) => {
    setErrors(fields)
    setOpen((cur) => new Set([...cur, ...drafts.filter((_, i) => Object.keys(fields).some((k) => k.startsWith(`rule_groups.${i}.`))).map((d) => d.key)]))
  }

  const save = async (): Promise<SaveResult> => {
    const local = checkDrafts(drafts)
    if (Object.keys(local).length > 0) {
      reject(local)
      return false
    }
    setErrors({})
    setBusy(true)
    try {
      await api.post(PATH, ruleGroupsResponseSchema, { body: { rule_groups: drafts.map(groupFrom) } })
      await invalidate()
      return '分流规则已保存，客户端下次更新订阅后生效'
    } catch (e) {
      fail(e, reject)
      return false
    } finally {
      setBusy(false)
    }
  }
  useSaveSection({
    count: draftChanges(drafts, saved),
    save,
    reset: () => {
      setDrafts(saved.map(draftFrom))
      setErrors({})
    },
  })

  const field = (i: number, name: string) => errors[`rule_groups.${i}.${name}`]

  return (
    <Card
      title="分流规则"
      subtitle="只对 Clash 系、sing-box、Surge、Surfboard 生效"
      flush
      aria-label="分流规则"
      extra={
        <Button size="sm" disabled={busy || drafts.length >= MAX_RULE_GROUPS} onClick={add}>
          新加一组
        </Button>
      }
    >
      {errors.rule_groups && (
        <p className={css.error} role="alert">
          {errors.rule_groups}
        </p>
      )}
      {drafts.length === 0 && <p className={css.empty}>没有分流组，订阅里不带分流规则。</p>}
      {drafts.map((d, i) => {
        const note = presetNote(d.preset)
        const expanded = open.has(d.key)
        const name = d.name.trim() || '未命名的组'
        return (
          <section key={d.key} className={css.group} aria-label={`分流组 ${name}`}>
            <div className={css.head}>
              <button type="button" className={css.toggle} aria-expanded={expanded} onClick={() => toggle(d.key)}>
                <IconChevronDown className={css.chevron} />
                <span className={css.name}>{name}</span>
                {d.preset !== '' && <Tag tone="neutral">预置</Tag>}
                <span className={css.summary}>{groupSummary(d)}</span>
              </button>
              <Switch aria-label={`启用 ${name}`} checked={d.enabled} disabled={busy} onChange={(e) => update(d.key, { enabled: e.target.checked })} />
              <RowMenu
                name={name}
                entries={[{ key: 'remove', label: '删除', danger: true, disabled: busy, onSelect: () => setDrafts((cur) => cur.filter((x) => x.key !== d.key)) }]}
              />
            </div>
            {expanded && (
              <div className={css.body}>
                <div className={css.fields}>
                  <Input
                    label="组名"
                    value={d.name}
                    maxLength={64}
                    disabled={busy}
                    error={field(i, 'name') ?? field(i, 'preset')}
                    onChange={(e) => update(d.key, { name: e.target.value })}
                  />
                  <Input
                    label="排除的落地国家"
                    placeholder="JP,US"
                    mono
                    value={d.countries}
                    disabled={busy}
                    error={field(i, 'exclude_countries')}
                    onChange={(e) => update(d.key, { countries: e.target.value })}
                  />
                </div>
                <TextArea
                  label="规则（一行一条）"
                  mono
                  rows={10}
                  value={d.rules}
                  disabled={busy}
                  placeholder={`DOMAIN-SUFFIX,example.com\nIP-CIDR,198.51.100.0/24\n可用类型：${RULE_TYPES.join(' ')}`}
                  error={field(i, 'rules')}
                  onChange={(e) => update(d.key, { rules: e.target.value })}
                />
                {note && <p className={css.note}>{note}</p>}
              </div>
            )}
          </section>
        )
      })}
    </Card>
  )
}
