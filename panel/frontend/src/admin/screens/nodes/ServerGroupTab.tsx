import { PlusSignIcon } from '@hugeicons/core-free-icons'
import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { useApi } from '../../../shell/runtime'
import { Button, ConfirmModal, Empty, Input, Modal, QueryView, Select, Table, Tag, useToast } from '../../../ui'
import { EmptyArt } from '../../kit'
import x from './infra.module.css'
import css from './nodes.module.css'
import { useFailure, useIntentKey, useInvalidateNodes, useServerGroups, useServers } from './queries'
import { deletedResponse, okResponse } from './schemas'
import { onlineSummary, serverGroupSchema, type ServerGroup, type ServerGroupMember } from './serverGroup'

/** 服务器组：几台入口机共用一个入口名，后台当一组看；机器装上节点端后自己上报在线（放在服务器页底部） */
export function ServerGroups() {
  const groups = useServerGroups()
  const servers = useServers()
  const [editing, setEditing] = useState<ServerGroup | 'new' | null>(null)
  const [removing, setRemoving] = useState<ServerGroup | null>(null)
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateNodes()

  const remove = useMutation({
    mutationFn: (g: ServerGroup) => api.delete(`v1/server-groups/${g.id}`, deletedResponse).then(() => g),
    onSuccess: (g) => {
      toast(`服务器组「${g.name}」已删除，成员服务器不受影响`)
      void invalidate()
    },
    onError: (e) => {
      fail(e)
      void invalidate()
    },
  })

  return (
    <div className={css.stack}>
      <div className={x.bar}>
        <span>{groups.data ? `服务器组 · ${groups.data.length} 个 · 几台入口机共用一个入口名` : '服务器组'}</span>
        <span className={css.spacer} />
        <Button size="sm" variant="secondary" icon={PlusSignIcon} onClick={() => setEditing('new')}>
          新建服务器组
        </Button>
      </div>

      <QueryView query={groups} rows={3} isEmpty={(d) => d.length === 0} empty={<Empty icon={<EmptyArt module="nodes" />} title="还没有服务器组" description="建一个组，再把已装好节点端的入口机放进去，就能在这里一起看在线情况。" />}>
        {(list) => (
          <div className={css.stack}>
            {list.map((g) => (
              <section key={g.id} className={x.card} aria-label={`服务器组 ${g.name}`}>
                <div className={x.ch}>
                  <b>{g.name}</b>
                  <Tag tone={g.members.length > 0 && g.online_count === g.members.length ? 'ok' : g.online_count === 0 ? 'warn' : 'info'}>{onlineSummary(g)}</Tag>
                  <span className={css.spacer} />
                </div>
                <div className={x.cs}>入口域名：{g.domain ?? '未填'}</div>
                <Members group={g} allServers={servers.data ?? []} allGroups={list} />
                <div className={x.cf}>
                  <span className={css.spacer} />
                  <Button size="sm" variant="secondary" onClick={() => setEditing(g)}>
                    编辑
                  </Button>
                  <Button size="sm" variant="secondary" disabled={remove.isPending} onClick={() => setRemoving(g)}>
                    删除
                  </Button>
                </div>
              </section>
            ))}
          </div>
        )}
      </QueryView>

      {editing !== null && <GroupModal group={editing === 'new' ? null : editing} onClose={() => setEditing(null)} />}
      <ConfirmModal
        open={removing !== null}
        title={`删除服务器组「${removing?.name ?? ''}」？`}
        body="只删除分组，成员服务器和上面的节点都不受影响。"
        confirmLabel="删除服务器组"
        tone="danger"
        onConfirm={() => {
          if (removing) remove.mutate(removing)
          setRemoving(null)
        }}
        onCancel={() => setRemoving(null)}
      />
    </div>
  )
}

function Members({ group: g, allServers, allGroups }: { group: ServerGroup; allServers: { id: string; name: string; status: string }[]; allGroups: ServerGroup[] }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateNodes()
  const [pick, setPick] = useState('')

  // 已在任何组里的服务器不再出现在候选里，一台服务器只属于一个组
  const taken = new Set(allGroups.flatMap((o) => o.members.map((m) => m.id)))
  const candidates = allServers.filter((s) => s.status !== 'retired' && !taken.has(s.id))

  const setGroup = useMutation({
    mutationFn: ({ id, groupId }: { id: string; groupId: string | null }) => api.request(`v1/servers/${id}/group`, okResponse, { method: 'PUT', body: { group_id: groupId } }),
    onSuccess: (_r, v) => {
      if (v.groupId) setPick('')
      toast(v.groupId ? '已加入服务器组' : '已移出服务器组')
      void invalidate()
    },
    onError: (e) => {
      fail(e)
      void invalidate()
    },
  })

  return (
    <>
      <Table
        label={`服务器组 ${g.name} 的成员`}
        rows={g.members}
        rowKey={(m: ServerGroupMember) => m.id}
        empty="还没有成员服务器。"
        columns={[
          { key: 'name', header: '服务器', render: (m: ServerGroupMember) => m.name },
          { key: 'ip', header: 'IP', mono: true, render: (m: ServerGroupMember) => m.public_ipv4 ?? '—' },
          { key: 'online', header: '状态', render: (m: ServerGroupMember) => <Tag tone={m.online ? 'ok' : 'warn'}>{m.online ? '在线' : '离线'}</Tag> },
          {
            key: 'actions',
            header: '',
            align: 'right',
            render: (m: ServerGroupMember) => (
              <Button size="sm" variant="link" disabled={setGroup.isPending} onClick={() => setGroup.mutate({ id: m.id, groupId: null })}>
                移出
              </Button>
            ),
          },
        ]}
      />
      <div className={css.grid2}>
        <Select label="加入服务器" value={pick} disabled={setGroup.isPending} onChange={(e) => setPick(e.target.value)} options={[{ value: '', label: candidates.length ? '选择服务器…' : '没有可加入的服务器' }, ...candidates.map((s) => ({ value: s.id, label: s.name }))]} />
        <div>
          <Button size="sm" variant="secondary" busy={setGroup.isPending} disabled={!pick} onClick={() => setGroup.mutate({ id: pick, groupId: g.id })}>
            加入
          </Button>
        </div>
      </div>
    </>
  )
}

function GroupModal({ group, onClose }: { group: ServerGroup | null; onClose: () => void }) {
  const api = useApi()
  const toast = useToast()
  const fail = useFailure()
  const invalidate = useInvalidateNodes()
  const intent = useIntentKey()
  const [name, setName] = useState(group?.name ?? '')
  const [domain, setDomain] = useState(group?.domain ?? '')
  const [errors, setErrors] = useState<Record<string, string>>({})

  const save = useMutation({
    mutationFn: () => {
      const body = { name: name.trim(), domain: domain.trim() || null }
      if (group) return api.request(`v1/server-groups/${group.id}`, serverGroupSchema, { method: 'PATCH', body: { ...body, row_version: group.row_version } })
      return api.post('v1/server-groups', serverGroupSchema, { body, idempotencyKey: intent.keyFor([body.name, body.domain]) })
    },
    onSuccess: () => {
      intent.reset()
      toast(group ? '服务器组已保存' : '服务器组已创建，接着把入口机加进来')
      void invalidate()
      onClose()
    },
    onError: (e) => {
      fail(e, { intent, fields: setErrors })
      void invalidate()
    },
  })

  const submit = () => {
    if (!name.trim()) return setErrors({ name: '名称必填' })
    setErrors({})
    save.mutate()
  }

  return (
    <Modal
      open
      onClose={onClose}
      size={480}
      title={group ? '编辑服务器组' : '新建服务器组'}
      actions={
        <>
          <Button size="dialog" variant="ghost" onClick={onClose}>
            取消
          </Button>
          <Button size="dialog" variant="primary" busy={save.isPending} onClick={submit}>
            {group ? '保存' : '创建'}
          </Button>
        </>
      }
    >
      <div className={css.stack}>
        <Input label="名称" value={name} error={errors.name} disabled={save.isPending} onChange={(e) => setName(e.target.value)} placeholder="如 新加坡入口" />
        <Input label="入口域名（选填，只作显示）" mono value={domain} error={errors.domain} disabled={save.isPending} onChange={(e) => setDomain(e.target.value)} placeholder="entry.example.com" />
      </div>
    </Modal>
  )
}
