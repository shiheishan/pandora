import { useMutation } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { z } from 'zod'
import { href, navigate, useHashLocation } from '../../../core/router'
import { useApi } from '../../../shell/runtime'
import { Button, ConfirmModal, FilterTabs, Modal, Pager, QueryView, Table, Tag, TextArea, useToast } from '../../../ui'
import { formatDateTime } from '../marketing/logic'
import { PAGE, useFailure, useInvalidateReseller, useResellers, type Reseller } from './api'
import { RESELLER_STATUS, noteProblem, parseFilter } from './logic'
import css from './reseller.module.css'

const STATUSES = ['active', 'suspended'] as const
type Filter = (typeof STATUSES)[number] | ''

export function Resellers() {
  const loc = useHashLocation()
  const filter: Filter = parseFilter(loc.query.get('status'), STATUSES)
  const [offset, setOffset] = useState(0)
  const list = useResellers(filter, offset)
  const [toggling, setToggling] = useState<Reseller | null>(null)
  const [noting, setNoting] = useState<Reseller | null>(null)

  const pick = (next: Filter) => {
    setOffset(0)
    navigate('/reseller/resellers', { query: next ? { status: next } : undefined, replace: true })
  }

  return (
    <div className={css.stack}>
      <FilterTabs<Filter>
        label="按状态筛选"
        value={filter}
        onChange={pick}
        items={[
          { value: '', label: '全部' },
          { value: 'active', label: '正常' },
          { value: 'suspended', label: '已暂停' },
        ]}
      />
      <QueryView query={list} empty={null}>
        {(data) => (
          <Table<Reseller>
            label="分销商"
            boxed
            fixedLayout
            rows={data.items}
            rowKey={(m) => m.user_id}
            empty={<div className={css.empty}>{filter ? '没有符合的分销商' : '还没有分销商：通过一条申请就会出现在这里'}</div>}
            columns={[
              {
                key: 'user',
                header: '分销商',
                width: '30%',
                render: (m) => (
                  <span className={css.cell}>
                    <a className={css.main} href={href(`/users/list/${m.user_id}`)} title="打开用户详情：余额、订单、调整余额都在那里">
                      {m.email || '已注销的用户'}
                    </a>
                    <span className={`${css.sub} m-only`}>品牌名：{m.brand_name || '没设（用套餐名）'}</span>
                  </span>
                ),
              },
              {
                key: 'brand',
                header: '品牌名',
                hideOnMobile: true,
                render: (m) => <span className={css.main}>{m.brand_name || <span className={css.sub}>没设（用套餐名）</span>}</span>,
              },
              {
                key: 'note',
                header: '后台备注',
                hideOnMobile: true,
                render: (m) => (
                  <span className={css.clip} title={m.note}>
                    {m.note || <span className={css.sub}>—</span>}
                  </span>
                ),
              },
              { key: 'at', header: '通过时间', width: '120px', hideOnMobile: true, render: (m) => formatDateTime(m.approved_at) },
              { key: 'status', header: '状态', width: '84px', render: (m) => <Tag tone={RESELLER_STATUS[m.status].tone}>{RESELLER_STATUS[m.status].label}</Tag> },
              {
                key: 'actions',
                header: '',
                width: '170px',
                align: 'right',
                render: (m) => (
                  <span className={css.acts}>
                    <Button size="sm" variant="link" onClick={() => setNoting(m)}>
                      备注
                    </Button>
                    <Button size="sm" variant={m.status === 'active' ? 'danger' : 'primary'} onClick={() => setToggling(m)}>
                      {m.status === 'active' ? '暂停' : '恢复'}
                    </Button>
                  </span>
                ),
              },
            ]}
            footer={data.total > PAGE ? <Pager inline total={data.total} limit={PAGE} offset={offset} onChange={setOffset} /> : <span>共 {data.total} 位</span>}
          />
        )}
      </QueryView>
      <ToggleDialog reseller={toggling} onClose={() => setToggling(null)} />
      <NoteDialog key={noting?.user_id ?? ''} reseller={noting} onClose={() => setNoting(null)} />
    </div>
  )
}

function ToggleDialog({ reseller, onClose }: { reseller: Reseller | null; onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateReseller()
  const suspending = reseller?.status === 'active'
  const onConfirm = async () => {
    if (!reseller) return
    try {
      await api.request(`v1/resellers/${reseller.user_id}`, z.undefined(), { method: 'PATCH', body: { status: suspending ? 'suspended' : 'active' } })
      toast(suspending ? `已暂停 ${reseller.email}` : `已恢复 ${reseller.email}`)
    } catch (e) {
      fail(e)
    } finally {
      void invalidate()
      onClose()
    }
  }
  return (
    <ConfirmModal
      open={reseller !== null}
      title={suspending ? '暂停这位分销商？' : '恢复这位分销商？'}
      body={
        reseller
          ? suspending
            ? `${reseller.email} 暂停后只能查看分销中心，不能再开、续、换链接、销毁；已经卖出去的订阅照常能用。随时可以恢复。`
            : `${reseller.email} 恢复后可以照常开、续、换链接、销毁。`
          : null
      }
      confirmLabel={suspending ? '暂停' : '恢复'}
      tone={suspending ? 'danger' : 'primary'}
      onConfirm={onConfirm}
      onCancel={onClose}
    />
  )
}

function NoteDialog({ reseller, onClose }: { reseller: Reseller | null; onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateReseller()
  const [note, setNote] = useState(reseller?.note ?? '')
  const [error, setError] = useState<string | undefined>()
  const save = useMutation({
    mutationFn: () => api.request(`v1/resellers/${reseller!.user_id}`, z.undefined(), { method: 'PATCH', body: { note: note.trim() } }),
    onSuccess: () => {
      toast('备注已保存')
      void invalidate()
      onClose()
    },
    onError: (e) => {
      if (!fail(e, (f) => setError(f.note))) onClose()
    },
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const problem = noteProblem(note)
    if (problem) return setError(problem)
    save.mutate()
  }
  return (
    <Modal
      open={reseller !== null}
      onClose={onClose}
      dismissible={!save.isPending}
      title="后台备注"
      subtitle={reseller?.email}
      actions={
        <>
          <Button size="dialog" onClick={onClose} disabled={save.isPending}>
            取消
          </Button>
          <Button size="dialog" variant="primary" type="submit" form="reseller-note" busy={save.isPending}>
            保存
          </Button>
        </>
      }
    >
      <form id="reseller-note" className={css.stack} onSubmit={submit} noValidate>
        <TextArea
          label="备注（只在后台看得到）"
          rows={3}
          value={note}
          onChange={(e) => setNote(e.target.value)}
          error={error}
          data-autofocus=""
          hint="最多 200 字，如渠道、结算方式"
        />
      </form>
    </Modal>
  )
}
