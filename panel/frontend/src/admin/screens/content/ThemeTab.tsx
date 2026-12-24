import { Add01Icon } from '@hugeicons-pro/core-stroke-rounded'
import { useId, useRef, useState } from 'react'
import { RowMenu } from '../../../components/ui/row-menu'
import { SaveScopeProvider, useSaveForm } from '../../../components/ui/save-scope'
import { Row, RowList } from '../../kit'
import { useApi } from '../../../shell/runtime'
import { Button, Card, ConfirmModal, Empty, QueryView, Switch, Tag, TextArea, useToast } from '../../../ui'
import { droppedMessage } from './logic'
import { useFailure, useIntentKey, useInvalidateContent, useSlots, useThemes } from './queries'
import { slotSaved, themeActivated, themeDeleted, type Slot, type Theme } from './schemas'
import { activatedToast, previousActive, themeSwatches, themeTagline, type ThemeTarget } from './theme'
import { ThemeEditor } from './ThemeEditor'
import css from './theme.module.css'

export function ThemeTab() {
  const themes = useThemes()
  const slots = useSlots()
  const [editing, setEditing] = useState<ThemeTarget | null>(null)
  const activate = useActivateTheme()
  const [deleting, setDeleting] = useState<Theme | null>(null)

  return (
    <div className={css.sections}>
      <Card
        data-focus="theme"
        flush
        title="主题"
        extra={
          <Button size="sm" icon={Add01Icon} onClick={() => setEditing({ kind: 'create', from: null })}>
            新建
          </Button>
        }
      >
        <QueryView query={themes} rows={2} empty={<Empty bare title="还没有主题" />}>
          {(list) => (
            <RowList label="主题列表">
              {list.map((t) => (
                <ThemeRow
                  key={t.id}
                  theme={t}
                  onCopy={() => setEditing({ kind: 'create', from: t })}
                  onEdit={() => setEditing({ kind: 'edit', theme: t })}
                  onActivate={() => activate(t, previousActive(list, t))}
                  onDelete={() => setDeleting(t)}
                />
              ))}
            </RowList>
          )}
        </QueryView>
      </Card>

      <SaveScopeProvider>
        <Card flush title="前端插槽" subtitle="在用户端固定位置插入文本或 HTML">
          <QueryView
            query={slots}
            rows={4}
            empty={<Empty bare title="没有可用的插槽位" description="插槽位由用户端代码定义，升级后会出现在这里。" />}
          >
            {(list) => (
              <div className={css.slots}>
                {list.map((s) => (
                  <SlotRow key={s.key} slot={s} />
                ))}
              </div>
            )}
          </QueryView>
        </Card>
      </SaveScopeProvider>

      <ThemeEditor target={editing} onClose={() => setEditing(null)} />
      <ThemeDeleteConfirm deleting={deleting} onDone={() => setDeleting(null)} />
    </div>
  )
}

// ---------------------------------------------------------------------------
// 主题列表的一行：色块、名称与标语、激活 / 复制 / 编辑 / 删除
// ---------------------------------------------------------------------------
function ThemeRow({
  theme: t,
  onCopy,
  onEdit,
  onActivate,
  onDelete,
}: {
  theme: Theme
  onCopy: () => void
  onEdit: () => void
  onActivate: () => void
  onDelete: () => void
}) {
  const swatches = themeSwatches(t)
  const tagline = themeTagline(t)
  const meta = [tagline ? `标语「${tagline}」` : '没有标语', t.is_active ? '用户端所有用户看到的都是这一套' : ''].filter(Boolean).join(' · ')

  return (
    <Row
      lead={
        <span className={css.sws} aria-hidden="true">
          {swatches.map((c, i) => (
            <span key={i} className={css.swsSwatch} style={{ background: c }} />
          ))}
        </span>
      }
      title={
        <span className="tag-end">
          <span className={css.themeName}>
            {t.name}
            <span className={css.themeCode}>{t.code}</span>
          </span>
          <span>
            {t.is_builtin && <Tag tone="neutral">内置</Tag>}
            {t.is_active && <Tag tone="ok">使用中</Tag>}
          </span>
        </span>
      }
      meta={meta}
      actions={
        <>
          {!t.is_active && (
            <Button size="sm" variant="text" onClick={onActivate}>
              激活
            </Button>
          )}
          <RowMenu
            name={t.name}
            entries={[
              ...(t.is_builtin ? [] : [{ key: 'edit', label: '编辑', onSelect: onEdit }]),
              { key: 'copy', label: '复制', onSelect: onCopy },
              ...(t.is_builtin || t.is_active ? [] : [{ kind: 'separator' as const, key: 'sep' }, { key: 'delete', label: '删除', danger: true, onSelect: onDelete }]),
            ]}
          />
        </>
      }
    />
  )
}

/** 激活：直接生效，toast 带「撤销」换回激活前那一套（第 3 批轻量化，不再确认）；路由上没有幂等中间件，不带键 */
function useActivateTheme() {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateContent()
  const post = (t: Theme) => api.post(`v1/themes/${encodeURIComponent(t.code)}/activate`, themeActivated)
  const run = async (target: Theme, previous: Theme | null, undoing: boolean) => {
    try {
      await post(target)
      if (undoing) toast(`已撤销，换回「${target.name}」`)
      else if (previous) toast(activatedToast(target, previous), 'ok', { action: { label: '撤销', onClick: () => void run(previous, null, true) } })
      else toast(activatedToast(target, null))
    } catch (e) {
      fail(e)
    } finally {
      void invalidate('themes')
    }
  }
  return (target: Theme, previous: Theme | null) => void run(target, previous, false)
}

/** 删除：不能恢复，保留一次确认 */
function ThemeDeleteConfirm({ deleting, onDone }: { deleting: Theme | null; onDone: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateContent()
  const run = async () => {
    try {
      await api.delete(`v1/themes/${encodeURIComponent(deleting!.code)}`, themeDeleted)
      toast(`已删除「${deleting!.name}」`)
    } catch (e) {
      fail(e)
    } finally {
      void invalidate('themes')
      onDone()
    }
  }
  return (
    <ConfirmModal
      open={deleting !== null}
      title={deleting ? `删除「${deleting.name}」？` : ''}
      body="删除后不能恢复。内置主题与正在使用的主题不能删除。"
      confirmLabel="删除主题"
      tone="danger"
      onConfirm={() => void run()}
      onCancel={onDone}
    />
  )
}

// ---------------------------------------------------------------------------
// 插槽：文本与开关进整页的保存条；没内容又没开的只占一行，点「添加内容」才展开（顺手打开开关）
// ---------------------------------------------------------------------------
function SlotRow({ slot }: { slot: Slot }) {
  const api = useApi()
  const fail = useFailure()
  const intent = useIntentKey()
  const invalidate = useInvalidateContent()
  const id = useId()
  const area = useRef<HTMLTextAreaElement>(null)
  const form = useSaveForm({
    saved: { content: slot.content, enabled: slot.enabled },
    build: (f, was) => (f.content === was.content && f.enabled === was.enabled ? null : { body: f }),
    send: async (body: { content: string; enabled: boolean }) => {
      const r = await api.post(`v1/slots/${encodeURIComponent(slot.key)}`, slotSaved, { body, idempotencyKey: intent.keyFor([slot.key, body]) })
      intent.reset()
      // 等列表刷新：回填的是净化后的内容
      await invalidate('slots')
      const dropped = droppedMessage(r.dropped)
      return dropped ? `「${slot.label}」${dropped}` : undefined
    },
    fail: (e) => fail(e, { intent }),
  })
  const { content, enabled } = form.form
  const open = content !== '' || enabled || slot.content !== ''

  return (
    <div className={open ? css.slot : `${css.slot} ${css.slotFolded}`}>
      <div className={css.slotMeta}>
        <label className={css.slotName} htmlFor={open ? `${id}-c` : undefined}>
          {slot.label}
        </label>
        <div className={css.slotKey}>{slot.key}</div>
        {open && <Switch className={css.slotSwl} aria-label={`启用「${slot.label}」`} label={enabled ? '显示' : '不显示'} {...form.toggle('enabled')} />}
      </div>
      {open ? (
        <TextArea ref={area} id={`${id}-c`} className={css.slotArea} rows={3} mono placeholder="文本或 HTML" {...form.text('content')} />
      ) : (
        <div>
          <Button
            size="sm"
            variant="text"
            aria-label={`给「${slot.label}」添加内容`}
            onClick={() => {
              form.edit({ enabled: true })
              requestAnimationFrame(() => area.current?.focus())
            }}
          >
            添加内容
          </Button>
        </div>
      )}
    </div>
  )
}
