import { useState } from 'react'
import { useApi } from '../../../shell/runtime'
import { Card, ConfirmModal, QueryView, Segmented, Tag, useToast } from '../../../ui'
import { Callout, SaveBar } from '../../kit'
import { changeLines, effectiveMode, formOf, LEVELS, MODE_LABEL, MODE_OPTIONS, sameForm, settingsBody, weakens, type LevelDef, type SettingsForm } from './logic'
import { useDefenseSettings, useFailure, useIntentKey, useInvalidateDefense } from './queries'
import { settingsResponse, type DefenseMode, type DefenseSettings } from './schemas'
import { formatDateTime } from '../../../core/format'
import css from './defense.module.css'

export function SettingsTab() {
  const settings = useDefenseSettings()
  return (
    <QueryView query={settings} rows={5} isEmpty={() => false} empty={null}>
      {(s) => <SettingsEditor key={s.revision} saved={s} />}
    </QueryView>
  )
}

function SettingsEditor({ saved }: { saved: DefenseSettings }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateDefense()
  const base = formOf(saved)
  const [form, setForm] = useState<SettingsForm>(base)
  const [confirming, setConfirming] = useState(false)
  const dirty = !sameForm(form, base)
  const set = <K extends keyof SettingsForm>(key: K, value: DefenseMode) => setForm((f) => ({ ...f, [key]: value }))

  const submit = async () => {
    const body = settingsBody(form)
    try {
      await api.put('v1/node-defense/settings', settingsResponse, { body, idempotencyKey: intent.keyFor(body) })
      intent.reset()
      toast('防御开关已保存，在线节点会很快应用')
      setConfirming(false)
    } catch (e) {
      setConfirming(false)
      fail(e, { intent })
    } finally {
      void invalidate()
    }
  }

  const lines = changeLines(base, form)
  const weaker = weakens(base, form)

  return (
    <div className={css.stack}>
      <Callout>
        开关由面板保存并下发给在线节点；节点本地 defense.json 里把总开关设为「关闭」时永远优先，面板无法覆盖。多个面板共用一个节点时，节点取各面板中最保守的那一档。
      </Callout>

      <Card
        flush
        title="总开关"
        subtitle={`第 ${saved.revision} 版 · 更新于 ${formatDateTime(saved.updated_at)}`}
        extra={<Tag tone={form.mode === 'enforce' ? 'ok' : form.mode === 'monitor' ? 'info' : 'neutral'}>{MODE_LABEL[form.mode]}</Tag>}
      >
        <div className={css.row}>
          <div className={css.rowMain}>
            <div className={css.rowTitle}>节点防御引擎</div>
            <div className={css.rowDesc}>各级的上限：关闭 = 节点只管收集，不做任何处置；仅观察 = 各级只记账（会写“如果执行会怎样”的计数），不动连接；强制执行 = 各级按自己的档位运行。</div>
          </div>
          <Segmented label="总开关" options={MODE_OPTIONS} value={form.mode} onChange={(v) => set('mode', v)} />
        </div>
      </Card>

      <Card title="分级处置" subtitle="实际生效取该级与总开关里较低的一档" flush>
        {LEVELS.map((l) => (
          <LevelRow key={l.key} level={l} value={form[l.key]} effective={effectiveMode(form, l.key)} onChange={(v) => set(l.key, v)} />
        ))}
      </Card>

      <SaveBar dirty={dirty} onSave={() => setConfirming(true)} onReset={() => setForm(base)} saveLabel="保存并下发" />

      <ConfirmModal
        open={confirming}
        tone={weaker ? 'danger' : 'primary'}
        title={weaker ? '调低防御档位？' : '保存防御开关？'}
        body={
          <ul className={css.changes}>
            {lines.map((l) => (
              <li key={l}>{l}</li>
            ))}
            <li className={css.changesNote}>{weaker ? '调低后，对应的处置会在节点上立即减弱。' : '在线节点会很快应用；离线节点上线后补发。'}保存需要二次认证，并写入审计。</li>
          </ul>
        }
        confirmLabel="保存并下发"
        onCancel={() => setConfirming(false)}
        onConfirm={submit}
      />
    </div>
  )
}

function LevelRow({ level, value, effective, onChange }: { level: LevelDef; value: DefenseMode; effective: DefenseMode; onChange: (v: DefenseMode) => void }) {
  const capped = effective !== value
  return (
    <div className={css.row}>
      <div className={css.rowMain}>
        <div className={css.rowHead}>
          <span className={css.rowTitle}>{level.name}</span>
          {level.planned && <Tag tone="neutral">引擎尚未实现</Tag>}
          {capped && <Tag tone="warn">受总开关限制，实际{MODE_LABEL[effective]}</Tag>}
        </div>
        <div className={css.rowDesc}>{level.desc}</div>
        {level.planned && <div className={css.rowNote}>现在设置会保存并下发，但节点还没有这一级的动作；该级上线时按这里的档位启用。</div>}
      </div>
      <Segmented label={level.name} options={MODE_OPTIONS} value={value} onChange={onChange} />
    </div>
  )
}
