import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, within } from 'storybook/test'
import { Button, Input, Segmented, Status, Switch, Table, Tag, type TableColumn } from '../ui'
import { DENSITIES, type Density } from './design-tokens'

// ---------------------------------------------------------------------------
// 「设计规范/密度对照」：同一组组件，舒适（用户端）与紧凑（管理后台）并排。密度选择器不带 :root，
// 所以一块区域写上 data-density 就能单独换密度，和工具栏的全局开关互不影响。
// 交互测试钉住：表格行高、控件高度、正文字号确实随密度变（值来自 roles.css / tokens.css 的密度块）。
// ---------------------------------------------------------------------------

interface Row {
  id: string
  name: string
  region: string
  online: boolean
}

const ROWS: Row[] = [
  { id: '1', name: '香港-IPLC-01', region: 'HK', online: true },
  { id: '2', name: '东京-直连-02', region: 'JP', online: false },
]

const COLUMNS: TableColumn<Row>[] = [
  { key: 'name', header: '名称', render: (r) => r.name },
  { key: 'region', header: '地区', render: (r) => <Tag>{r.region}</Tag> },
  { key: 'status', header: '状态', render: (r) => <Status tone={r.online ? 'ok' : 'danger'}>{r.online ? '在线' : '离线'}</Status> },
]

const LABEL: Record<Density, string> = { comfortable: '舒适（用户端）', compact: '紧凑（管理后台）' }

function Pane({ density }: { density: Density }) {
  return (
    <section data-density={density} data-testid={density} style={{ display: 'grid', alignContent: 'start', gap: 12, padding: 16, border: '1px solid var(--border)', borderRadius: 12, background: 'var(--bg)', fontSize: 'var(--body-size)' }}>
      <h3 style={{ margin: 0, fontSize: 'var(--fs-h3)' }}>{LABEL[density]}</h3>
      <p style={{ margin: 0 }}>正文字号 var(--fs-body)，次要文字用 --fs-body-sm。</p>
      <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
        <Button variant="primary">保存</Button>
        <Button>取消</Button>
        <Switch defaultChecked label="开关" />
      </div>
      <Input aria-label="搜索" placeholder="搜索节点" />
      <Segmented
        label="周期"
        value="month"
        onChange={() => {}}
        options={[
          { value: 'month', label: '月付' },
          { value: 'year', label: '年付' },
        ]}
      />
      <Table label={`${LABEL[density]}的表格`} columns={COLUMNS} rows={ROWS} rowKey={(r) => r.id} boxed />
    </section>
  )
}

const meta = {
  title: '设计规范/密度对照',
  tags: ['!autodocs'],
} satisfies Meta

export default meta
type Story = StoryObj<typeof meta>

export const 并排: Story = {
  render: () => (
    <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(360px, 1fr))', gap: 16 }}>
      {DENSITIES.map((d) => (
        <Pane key={d} density={d} />
      ))}
    </div>
  ),
  play: async ({ canvasElement }) => {
    // 行高（--row-h）、主按钮高度（--h-control）、正文字号（--fs-body）：舒适 / 紧凑
    const expected: Record<Density, { row: number; button: number; font: string }> = {
      comfortable: { row: 56, button: 50, font: '16px' },
      compact: { row: 40, button: 32, font: '14px' },
    }
    for (const d of DENSITIES) {
      const pane = within(canvasElement).getByTestId(d)
      const row = pane.querySelector('tbody tr') as HTMLElement
      expect(`${d} row ${row.getBoundingClientRect().height}`).toBe(`${d} row ${expected[d].row}`)
      const save = within(pane).getByRole('button', { name: '保存' })
      expect(`${d} button ${save.getBoundingClientRect().height}`).toBe(`${d} button ${expected[d].button}`)
      expect(`${d} font ${getComputedStyle(save).fontSize}`).toBe(`${d} font ${expected[d].font}`)
    }
  },
}
