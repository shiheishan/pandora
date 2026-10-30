import { useState } from 'react'
import { formatCount, formatDateTime, relativeTime } from '../../../core/format'
import { Button, Card, QueryView, StatStrip, Table, Tag, type TableColumn } from '../../../ui'
import { Callout } from '../../kit'
import { nodeModeLabel } from './logic'
import { useRules } from './queries'
import { ConfirmRuleModal, PolicyModal, RevokeRuleModal, RuleModal } from './RulesModals'
import { LEVEL_LABEL, STATUS_LABEL, evidenceBrief, nodeRulesSync, originText, policySummary, reasonText, rejectedNote, ruleExpiryText, statusTone, ttlText } from './rules'
import type { DefenseRule, RulesBundle, RulesNode, RulesOverview } from './schemas'
import css from './defense.module.css'

type Dialog = { kind: 'add' } | { kind: 'policy' } | { kind: 'confirm'; rule: DefenseRule } | { kind: 'revoke'; rule: DefenseRule } | null

export function RulesTab() {
  const rules = useRules()
  const [dialog, setDialog] = useState<Dialog>(null)
  const close = () => setDialog(null)
  return (
    <div className={css.stack}>
      <Callout>
        面板决定封谁，节点只执行。规则分两类：针对单个来源的 L4 / L5 规则，和由 ASN 数据展开的“国内机房”策略。每条规则都有原因和有效期；与豁免重叠的前缀永远不会下发。规则到了节点，还要看节点上 L4 / L5 的档位是不是“强制执行”，否则只记账。
      </Callout>
      <QueryView query={rules} rows={6} isEmpty={() => false} empty={null}>
        {(v) => <RulesBody v={v} onDialog={setDialog} />}
      </QueryView>
      {dialog?.kind === 'add' && <RuleModal onClose={close} />}
      {dialog?.kind === 'confirm' && <ConfirmRuleModal rule={dialog.rule} onClose={close} />}
      {dialog?.kind === 'revoke' && <RevokeRuleModal rule={dialog.rule} onClose={close} />}
      {dialog?.kind === 'policy' && rules.data && <PolicyModal policy={rules.data.policy} onClose={close} />}
    </div>
  )
}

function RulesBody({ v, onDialog }: { v: RulesOverview; onDialog: (d: Dialog) => void }) {
  const pending = v.rules.filter((r) => r.status === 'pending')
  const others = v.rules.filter((r) => r.status !== 'pending')
  return (
    <>
      {!v.signer_ready && <div className={css.noteWarn}>主密钥封存器没有装配：规则可以管理，但不能签发给节点，节点保持原样。</div>}
      <StatStrip
        label="规则包"
        count={4}
        items={[
          { label: '当前版本', value: v.bundle ? `第 ${v.bundle.seq} 版` : '还没签发' },
          { label: '下发给节点的规则', value: v.bundle ? formatCount(v.bundle.rules) : '0' },
          { label: '其中 自动 / 手工 / 策略', value: v.bundle ? `${v.bundle.auto} / ${v.bundle.manual} / ${formatCount(v.bundle.policy)}` : '—' },
          { label: '待确认的提议', value: formatCount(v.pending) },
        ]}
      />
      <PolicyCard v={v} onEdit={() => onDialog({ kind: 'policy' })} />
      {pending.length > 0 && <PendingCard rows={pending} onConfirm={(rule) => onDialog({ kind: 'confirm', rule })} onRevoke={(rule) => onDialog({ kind: 'revoke', rule })} />}
      <RuleCard rows={others} onAdd={() => onDialog({ kind: 'add' })} onRevoke={(rule) => onDialog({ kind: 'revoke', rule })} />
      <NodesCard nodes={v.nodes} bundle={v.bundle} />
    </>
  )
}

function PolicyCard({ v, onEdit }: { v: RulesOverview; onEdit: () => void }) {
  const p = v.policy
  const b = v.bundle
  return (
    <Card
      title="国内机房策略"
      subtitle="把国内机房 / 云的 ASN 展开成网段下发；自家服务器、人工豁免、最近认证成功过的来源会被切出去"
      extra={
        <>
          <Tag tone={p.mode === 'enforce' ? 'ok' : p.mode === 'monitor' ? 'info' : 'neutral'}>{nodeModeLabel(p.mode)}</Tag>
          <Button size="sm" variant="outline" onClick={onEdit}>
            修改
          </Button>
        </>
      }
      footer={
        b && b.notes.length > 0 ? (
          <ul className={css.reasons}>
            {b.notes.map((t) => (
              <li key={t}>{t}</li>
            ))}
          </ul>
        ) : null
      }
    >
      <div className={css.rowDesc}>{policySummary(p, b)}</div>
      <div className={css.noteQuiet}>
        启用门禁：{p.gate_ok ? '已通过，可以切到“强制执行”。' : p.gate_reasons.length > 0 ? p.gate_reasons.join('；') : '暂不能启用。'}
        {p.note && ` 最近一次修改的原因：${p.note}`}
      </div>
    </Card>
  )
}

function PendingCard({ rows, onConfirm, onRevoke }: { rows: DefenseRule[]; onConfirm: (r: DefenseRule) => void; onRevoke: (r: DefenseRule) => void }) {
  const columns: TableColumn<DefenseRule>[] = [
    {
      key: 'prefix',
      header: '来源',
      mono: true,
      render: (r) => (
        <>
          <span className={css.nowrap}>{r.prefix}</span>
          <span className={css.mobileKind}>被封 {formatCount(r.strikes)} 次</span>
        </>
      ),
    },
    { key: 'why', header: '依据', hideOnMobile: true, render: (r) => evidenceBrief(r) || '—' },
    { key: 'strikes', header: '被封次数', align: 'right', mono: true, hideOnMobile: true, render: (r) => formatCount(r.strikes) },
    { key: 'ttl', header: '提议有效期', render: (r) => ttlText(r.ttl_seconds) },
    {
      key: 'act',
      header: '',
      align: 'right',
      render: (r) => (
        <>
          <Button size="sm" variant="primary" onClick={() => onConfirm(r)}>
            确认
          </Button>{' '}
          <Button size="sm" variant="outline" onClick={() => onRevoke(r)}>
            驳回
          </Button>
        </>
      ),
    },
  ]
  return (
    <Card flush title="待确认的 L5 提议" subtitle="反复被封的来源，系统只提议、不自动长期封禁；确认后才下发" extra={<Tag tone="warn">{rows.length} 条</Tag>}>
      <Table columns={columns} rows={rows} rowKey={(r) => String(r.id)} label="待确认的提议" empty="没有待确认的提议" />
    </Card>
  )
}

function RuleCard({ rows, onAdd, onRevoke }: { rows: DefenseRule[]; onAdd: () => void; onRevoke: (r: DefenseRule) => void }) {
  const columns: TableColumn<DefenseRule>[] = [
    {
      key: 'prefix',
      header: '来源',
      mono: true,
      render: (r) => (
        <>
          <span className={css.nowrap}>{r.prefix}</span>
          <span className={css.mobileKind}>
            <Tag tone={statusTone(r.status)}>{STATUS_LABEL[r.status]}</Tag> <span className={css.faint}>L{r.level}</span>
          </span>
        </>
      ),
    },
    { key: 'level', header: '级别', hideOnMobile: true, render: (r) => <span className={css.nowrap}>{LEVEL_LABEL[r.level]}</span> },
    {
      key: 'why',
      header: '来源 / 原因',
      hideOnMobile: true,
      render: (r) => (
        <span className={css.net} title={evidenceBrief(r) || r.note}>
          <span>
            {r.origin === 'manual' && r.reason === 1 ? originText(r) : `${originText(r)} · ${reasonText(r.reason)}`}
          </span>
          {(r.note || evidenceBrief(r)) && <span className={css.netAsn}>{r.note || evidenceBrief(r)}</span>}
        </span>
      ),
    },
    { key: 'state', header: '状态', hideOnMobile: true, render: (r) => <Tag tone={statusTone(r.status)}>{STATUS_LABEL[r.status]}</Tag> },
    { key: 'exp', header: '有效期', render: (r) => <span className={r.status === 'active' ? undefined : css.faint}>{ruleExpiryText(r, formatDateTime)}</span> },
    {
      key: 'act',
      header: '',
      align: 'right',
      render: (r) =>
        r.status === 'active' ? (
          <Button size="sm" variant="outline" onClick={() => onRevoke(r)}>
            撤销
          </Button>
        ) : null,
    },
  ]
  return (
    <Card
      flush
      title="规则"
      subtitle="生效中的，以及最近 7 天撤销或到期的"
      extra={
        <Button size="sm" variant="primary" onClick={onAdd}>
          新增规则
        </Button>
      }
    >
      <Table columns={columns} rows={rows} rowKey={(r) => String(r.id)} label="防御规则" empty="还没有规则。自动规则会在画像评分极高的来源出现时生成。" />
    </Card>
  )
}

function NodesCard({ nodes, bundle }: { nodes: RulesNode[]; bundle: RulesBundle | null }) {
  const now = new Date()
  const columns: TableColumn<RulesNode>[] = [
    { key: 'name', header: '服务器', render: (n) => n.name },
    {
      key: 'sync',
      header: '规则同步',
      render: (n) => {
        const s = nodeRulesSync(n, bundle, now)
        return (
          <Tag tone={s.tone} title={s.detail}>
            {s.label}
          </Tag>
        )
      },
    },
    { key: 'seq', header: '节点版本', align: 'right', mono: true, hideOnMobile: true, render: (n) => (n.rules_seq === 0 ? '—' : `第 ${n.rules_seq} 版`) },
    { key: 'active', header: '有效规则', align: 'right', mono: true, hideOnMobile: true, render: (n) => formatCount(n.rules_active) },
    { key: 'drops', header: '已丢弃 / 本来会丢', align: 'right', mono: true, hideOnMobile: true, render: (n) => `${formatCount(n.rule_drops)} / ${formatCount(n.would_rule_drop)}` },
    {
      key: 'rejected',
      header: '拒收',
      hideOnMobile: true,
      render: (n) => (rejectedNote(n) === '' ? '—' : <span className={css.noteWarn}>{rejectedNote(n)}</span>),
    },
    { key: 'last', header: '最近上报', render: (n) => relativeTime(n.reported_at) },
  ]
  return (
    <Card flush title="节点上的规则" subtitle="每台节点最近一次上报的规则状态">
      <Table columns={columns} rows={nodes} rowKey={(n) => n.server_id} label="节点规则同步" empty="还没有节点上报过防御状态" />
    </Card>
  )
}
