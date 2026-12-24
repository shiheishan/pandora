import { Add01Icon, ArrowDown01Icon, ArrowUp01Icon, Delete02Icon } from '@hugeicons-pro/core-stroke-rounded'
import { useQuery } from '@tanstack/react-query'
import { useId, useMemo, useRef } from 'react'
import { useSaveForm } from '../../../components/ui/save-scope'
import { SettingLine, SettingLines } from '../../../components/ui/setting-line'
import { useApi } from '../../../shell/runtime'
import { Button, Card, IconButton, Input, QueryView, Switch, TextArea } from '../../../ui'
import {
  HOME_FAQ_MAX,
  homeChanges,
  moveFaq,
  validateHome,
  type FaqDraft,
} from './home-form'
import { useFailure, useInvalidateContent } from './queries'
import { homeSettingsSchema, type HomeSettings } from './schemas'
import css from './home.module.css'

function useHomeSettings() {
  const api = useApi()
  return useQuery({
    queryKey: ['admin', 'content', 'home'],
    queryFn: ({ signal }) => api.get('v1/settings/home', homeSettingsSchema, { signal }),
  })
}

/** 已保存的问答按下标给 key：第一次改动时生成草稿，key 与渲染时一致，输入框不会因此重挂、丢焦点 */
function faqDraftFromCurrent(faq: readonly { q: string; a: string }[]): FaqDraft[] {
  return faq.map((item, i) => ({ key: `faq-saved-${i}`, q: item.q, a: item.a }))
}

export function HomeCard({ onInvalid }: { onInvalid: () => void }) {
  const home = useHomeSettings()
  return (
    <Card title="首页">
      <QueryView query={home} shape="settings" rows={3} empty={null}>
        {(current) => <HomeForm current={current} onInvalid={onInvalid} />}
      </QueryView>
    </Card>
  )
}

interface HomeFormValue {
  enabled: boolean
  intro: string
  faq: FaqDraft[]
}

function HomeForm({ current, onInvalid }: { current: HomeSettings; onInvalid: () => void }) {
  const api = useApi()
  const fail = useFailure()
  const invalidate = useInvalidateContent()
  const keyRef = useRef(0)
  const id = useId()
  const saved = useMemo<HomeFormValue>(() => ({ enabled: current.enabled, intro: current.intro, faq: faqDraftFromCurrent(current.faq) }), [current])
  const form = useSaveForm({
    saved,
    build: (f: HomeFormValue) => {
      const body = homeChanges(current, f)
      if (Object.keys(body).length === 0) return null
      const errors = validateHome(body)
      return Object.keys(errors).length > 0 ? { errors } : { body }
    },
    send: async (body: Partial<HomeSettings>) => {
      await api.post('v1/settings/home', homeSettingsSchema, { body })
      await invalidate('home')
    },
    fail,
    onInvalid,
  })
  const { busy: pending, errors } = form
  const faqList = form.form.faq
  // 增删、换位置后下标对不上旧错误，整组清掉
  const setFaq = (faq: FaqDraft[]) => form.edit({ faq }, 'faq')
  const editFaq = (i: number, field: 'q' | 'a', value: string) =>
    form.edit({ faq: faqList.map((row, j) => (j === i ? { ...row, [field]: value } : row)) }, `faq.${i}.${field}`)

  return (
    <div className={css.body}>
      <SettingLines>
        <SettingLine toggle label="在用户端根地址显示首页">
          <Switch aria-label="在用户端根地址显示首页" {...form.toggle('enabled')} />
        </SettingLine>
        <SettingLine label="介绍" htmlFor={`${id}-intro`}>
          <TextArea id={`${id}-intro`} rows={3} maxLength={500} {...form.text('intro')} />
        </SettingLine>
      </SettingLines>
      <div className={css.faqHead}>
        <h3 className={css.faqTitle}>常见问题</h3>
        <span className={css.faqCount}>{faqList.length} / {HOME_FAQ_MAX}</span>
      </div>
      {faqList.length === 0 ? (
        <p className={css.hint}>还没有常见问题。</p>
      ) : (
        <ol className={css.faqList}>
          {faqList.map((item, i) => (
            <li key={item.key} className={css.faqItem}>
              <div className={css.faqTools}>
                <IconButton
                  label={`上移第 ${i + 1} 条`}
                  icon={ArrowUp01Icon}
                  size="sm"
                  disabled={pending || i === 0}
                  onClick={() => setFaq(moveFaq(faqList, i, -1))}
                />
                <IconButton
                  label={`下移第 ${i + 1} 条`}
                  icon={ArrowDown01Icon}
                  size="sm"
                  disabled={pending || i === faqList.length - 1}
                  onClick={() => setFaq(moveFaq(faqList, i, 1))}
                />
                <IconButton
                  label={`删除第 ${i + 1} 条`}
                  icon={Delete02Icon}
                  size="sm"
                  disabled={pending}
                  onClick={() => setFaq(faqList.filter((_, j) => j !== i))}
                />
              </div>
              <Input
                label={`问题 ${i + 1}`}
                maxLength={100}
                value={item.q}
                error={errors[`faq.${i}.q`]}
                disabled={pending}
                onChange={(e) => editFaq(i, 'q', e.target.value)}
              />
              <TextArea
                label="回答"
                rows={3}
                maxLength={500}
                value={item.a}
                error={errors[`faq.${i}.a`]}
                disabled={pending}
                onChange={(e) => editFaq(i, 'a', e.target.value)}
              />
            </li>
          ))}
        </ol>
      )}
      {errors.faq && (
        <p className={css.error} role="alert">
          {errors.faq}
        </p>
      )}
      <div className={css.actions}>
        <Button
          size="sm"
          variant="secondary"
          icon={Add01Icon}
          disabled={pending || faqList.length >= HOME_FAQ_MAX}
          onClick={() => setFaq([...faqList, { key: `faq-new-${keyRef.current++}`, q: '', a: '' }])}
        >
          添加一条
        </Button>
      </div>
    </div>
  )
}
