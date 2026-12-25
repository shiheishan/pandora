import type { Meta, StoryObj } from '@storybook/react-vite'
import { useId, useState } from 'react'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { navigate, useHashLocation } from '../../core/router'
import { ConfirmModal, Input, Switch } from '../../ui'
import { Button } from './button'
import { SaveScopeProvider, useSaveForm, useSaveSection } from './save-scope'
import type { SaveResult } from './save-scope-logic'
import { SettingLine, SettingLines } from './setting-line'
import { useSaveConfirm } from './use-save-confirm'

interface SiteForm {
  name: string
  support: string
  indexing: boolean
}

const SAVED: SiteForm = { name: '北极星加速', support: 'support@example.com', indexing: false }
const FIELDS = ['name', 'support', 'indexing'] as const

interface SiteCardProps {
  /** 进来时就带着的改动：不用点就能看到保存条 */
  draft?: Partial<SiteForm>
  /** 接口怎么回：ok 存成；note 存成并留一句要接着做的事；pending 一直不回（看保存中的样子） */
  outcome?: 'ok' | 'note' | 'pending'
  /** 保存前先弹确认框（useSaveConfirm） */
  confirm?: boolean
}

/** 照「数据保留」页的写法：表单自己管输入，用 useSaveSection 把「改了几处、怎么存、怎么放弃」交给保存条 */
function SiteCard({ draft, outcome = 'ok', confirm = false }: SiteCardProps) {
  const id = useId()
  const [saved, setSaved] = useState(SAVED)
  const [form, setForm] = useState<SiteForm>({ ...SAVED, ...draft })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const asking = useSaveConfirm()

  const save = async (): Promise<SaveResult> => {
    // 本地校验没过：错误标到字段上，输入留着
    if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(form.support)) {
      setErrors({ support: '邮箱格式不对' })
      return false
    }
    if (confirm && !(await asking.ask())) return false
    setBusy(true)
    try {
      if (outcome === 'pending') await new Promise<never>(() => {})
      setSaved(form)
      return outcome === 'note' ? '站点设置已保存，用户端刷新后看到新的站点名' : true
    } finally {
      setBusy(false)
    }
  }
  useSaveSection({
    count: FIELDS.filter((k) => form[k] !== saved[k]).length,
    save,
    reset: () => {
      setForm(saved)
      setErrors({})
    },
  })

  return (
    <>
      <SettingLines>
        <SettingLine label="站点名" htmlFor={`${id}-name`}>
          <Input id={`${id}-name`} maxLength={40} value={form.name} disabled={busy} onChange={(e) => setForm({ ...form, name: e.target.value })} />
        </SettingLine>
        <SettingLine label="客服邮箱" hint="显示在用户端页脚" htmlFor={`${id}-support`}>
          <Input
            id={`${id}-support`}
            type="email"
            value={form.support}
            disabled={busy}
            error={errors.support}
            onChange={(e) => {
              setForm({ ...form, support: e.target.value })
              setErrors({})
            }}
          />
        </SettingLine>
        <SettingLine toggle label="允许搜索引擎收录首页">
          <Switch aria-label="允许搜索引擎收录首页" checked={form.indexing} disabled={busy} onChange={(e) => setForm({ ...form, indexing: e.target.checked })} />
        </SettingLine>
      </SettingLines>
      <ConfirmModal
        open={asking.asking}
        title="允许搜索引擎收录？"
        body="首页会出现在搜索结果里，关掉后搜索引擎要过一阵才会移除。"
        confirmLabel="允许并保存"
        onCancel={() => asking.settle(false)}
        onConfirm={() => asking.settle(true)}
      />
    </>
  )
}

const meta = {
  title: '新组件/SaveScope 底部保存条',
  component: SaveScopeProvider,
  args: { children: <SiteCard /> },
} satisfies Meta<typeof SaveScopeProvider>

export default meta
type Story = StoryObj<typeof meta>

const bar = (canvasElement: HTMLElement) => within(canvasElement).findByRole('region', { name: /^没.+的改动$/ })

/** 没有改动时保存条不出现，页面底部不留空 */
export const 没有改动: Story = {
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).queryByRole('region')).toBeNull()
  },
}

/** 改了一处：底部浮出「有 1 处没保存 · 放弃 · 保存」 */
export const 有改动: Story = {
  args: { children: <SiteCard draft={{ name: '北极星加速器' }} /> },
  play: async ({ canvasElement }) => {
    await expect(within(await bar(canvasElement)).getByRole('status')).toHaveTextContent('有 1 处没保存')
  },
}

/** 几块表单的改动加在一起报数 */
export const 改了几处: Story = {
  args: { children: <SiteCard draft={{ name: '北极星加速器', support: 'help@example.com', indexing: true }} /> },
  play: async ({ canvasElement }) => {
    await expect(within(await bar(canvasElement)).getByRole('status')).toHaveTextContent('有 3 处没保存')
  },
}

/** 点「放弃」：输入回到已保存的值，保存条收起 */
export const 放弃改动: Story = {
  args: { children: <SiteCard draft={{ name: '北极星加速器' }} /> },
  play: async ({ canvasElement }) => {
    await userEvent.click(within(await bar(canvasElement)).getByRole('button', { name: '放弃' }))
    await waitFor(() => expect(within(canvasElement).queryByRole('region')).toBeNull())
    await expect(within(canvasElement).getByRole('textbox', { name: '站点名' })).toHaveValue('北极星加速')
  },
}

/** 保存中：「保存」转圈，「放弃」和输入框都点不了 */
export const 保存中: Story = {
  args: { children: <SiteCard draft={{ name: '北极星加速器' }} outcome="pending" /> },
  play: async ({ canvasElement }) => {
    const region = await bar(canvasElement)
    await userEvent.click(within(region).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(within(region).getByRole('button', { name: '放弃' })).toBeDisabled())
    await expect(within(region).getByRole('button', { name: '保存' })).toHaveAttribute('aria-busy', 'true')
  },
}

/** 没存成：错误标在字段下面，输入和保存条都留着，焦点跳到第一处标红的字段 */
export const 没存成: Story = {
  args: { children: <SiteCard draft={{ support: 'support@example' }} /> },
  play: async ({ canvasElement }) => {
    const region = await bar(canvasElement)
    await userEvent.click(within(region).getByRole('button', { name: '保存' }))
    const field = within(canvasElement).getByRole('textbox', { name: '客服邮箱' })
    await waitFor(() => expect(field).toHaveAttribute('aria-invalid', 'true'))
    // 报错是展开出来的，第一帧高度还是 0
    await waitFor(() => expect(within(canvasElement).getByText('邮箱格式不对')).toBeVisible())
    await waitFor(() => expect(field).toHaveFocus())
    await expect(within(region).getByRole('status')).toHaveTextContent('有 1 处没保存')
  },
}

/** 存成：保存条收起，提示条写「设置已保存」 */
export const 存成: Story = {
  args: { children: <SiteCard draft={{ name: '北极星加速器' }} /> },
  play: async ({ canvasElement }) => {
    await userEvent.click(within(await bar(canvasElement)).getByRole('button', { name: '保存' }))
    await waitFor(() => expect(within(canvasElement).queryByRole('region')).toBeNull())
    const toast = await within(document.body).findByText('设置已保存')
    // 提示条有入场动画，第一帧还是透明的
    await waitFor(() => expect(toast).toBeVisible())
  },
}

/** 存成后表单留了一句管理员要接着做的事：提示条写这一句，不写「设置已保存」 */
export const 存成后留一句话: Story = {
  args: { children: <SiteCard draft={{ name: '北极星加速器' }} outcome="note" /> },
  play: async ({ canvasElement }) => {
    await userEvent.click(within(await bar(canvasElement)).getByRole('button', { name: '保存' }))
    const toast = await within(document.body).findByText('站点设置已保存，用户端刷新后看到新的站点名')
    await waitFor(() => expect(toast).toBeVisible())
  },
}

/** 提交不叫「保存」的页面传 wording：条上的字和按钮一起换（路由页的「发布到全部节点」） */
export const 换叫法: Story = {
  args: {
    wording: { verb: '发布', button: '发布到全部节点', done: '已发布到全部节点' },
    children: <SiteCard draft={{ name: '北极星加速器', indexing: true }} />,
  },
  play: async ({ canvasElement }) => {
    const region = await within(canvasElement).findByRole('region', { name: '没发布的改动' })
    await expect(within(region).getByRole('status')).toHaveTextContent('有 2 处没发布')
    await expect(within(region).getByRole('button', { name: '发布到全部节点' })).toBeEnabled()
  },
}

/** 保存前要先确认的表单（use-save-confirm）：点保存先弹框，等回话的时候保存条停在保存中 */
export const 保存前先确认: Story = {
  args: { children: <SiteCard draft={{ indexing: true }} confirm /> },
  play: async ({ canvasElement }) => {
    await userEvent.click(within(await bar(canvasElement)).getByRole('button', { name: '保存' }))
    const dialog = await within(canvasElement).findByRole('dialog', { name: '允许搜索引擎收录？' })
    await waitFor(() => expect(dialog).toBeVisible())
  },
}

/** 确认框点「取消」按没存成算：改动和保存条都留着 */
export const 确认框里取消: Story = {
  args: { children: <SiteCard draft={{ indexing: true }} confirm /> },
  play: async ({ canvasElement }) => {
    const region = await bar(canvasElement)
    await userEvent.click(within(region).getByRole('button', { name: '保存' }))
    const dialog = await within(canvasElement).findByRole('dialog', { name: '允许搜索引擎收录？' })
    await userEvent.click(within(dialog).getByRole('button', { name: '取消' }))
    await waitFor(() => expect(within(region).getByRole('button', { name: '放弃' })).toBeEnabled())
    await expect(within(region).getByRole('status')).toHaveTextContent('有 1 处没保存')
  },
}

/**
 * 外框的替身：真页面由外框订阅地址变化，离开前的拦截挂在这个订阅上。
 * 换页用 navigate 而不写 <a href="#/users">：Storybook 的预览页带 <base target="_parent">，链接会把外层页面整个换掉
 */
function Shell() {
  const { path } = useHashLocation()
  return (
    <nav data-slot="save-scope-nav" aria-label="示例导航" className="mb-4 flex items-center gap-4 text-body">
      <Button variant="outline" onClick={() => navigate('/users')}>
        去用户页
      </Button>
      <span className="text-label text-muted-foreground">现在的地址：{path}</span>
    </nav>
  )
}

/** 带着没保存的改动换页：地址先退回来，弹框问一句；关页面和刷新用浏览器自己的提示 */
export const 离开前提醒: Story = {
  // 真页面的地址总带着 #/…：先摆一个，拦下来之后才有原地址可退
  beforeEach: () => {
    history.replaceState(null, '', '#/settings')
    return () => history.replaceState(null, '', '#/')
  },
  args: {
    children: (
      <>
        <Shell />
        <SiteCard draft={{ name: '北极星加速器' }} />
      </>
    ),
  },
  play: async ({ canvasElement }) => {
    await bar(canvasElement)
    await userEvent.click(within(canvasElement).getByRole('button', { name: '去用户页' }))
    const dialog = await within(canvasElement).findByRole('dialog', { name: '离开前要保存吗？' })
    await waitFor(() => expect(dialog).toBeVisible())
    await expect(window.location.hash).toBe('#/settings')
  },
}

interface NoticeForm {
  title: string
  pinned: boolean
}

/** 多数设置页的写法：useSaveForm 管草稿、校验和报错，text / toggle 直接铺到控件上 */
function NoticeCard() {
  const id = useId()
  const [saved, setSaved] = useState<NoticeForm>({ title: '春节期间客服回复会慢一些', pinned: false })
  const form = useSaveForm({
    saved,
    build: (next: NoticeForm) => (next.title.trim() === '' ? { errors: { title: '标题不能空着' } } : { body: next }),
    send: async (body: NoticeForm) => setSaved(body),
    fail: () => {},
  })
  return (
    <SettingLines>
      <SettingLine label="公告标题" htmlFor={`${id}-title`}>
        <Input id={`${id}-title`} maxLength={40} {...form.text('title')} />
      </SettingLine>
      <SettingLine toggle label="置顶">
        <Switch aria-label="置顶" {...form.toggle('pinned')} />
      </SettingLine>
    </SettingLines>
  )
}

/** 从没有改动开始：敲一个字保存条浮出来，清空后点保存，报错标在字段下 */
export const 边改边出现: Story = {
  args: { children: <NoticeCard /> },
  play: async ({ canvasElement }) => {
    const title = within(canvasElement).getByRole('textbox', { name: '公告标题' })
    await expect(within(canvasElement).queryByRole('region')).toBeNull()
    await userEvent.clear(title)
    const region = await bar(canvasElement)
    await userEvent.click(within(canvasElement).getByRole('switch', { name: '置顶' }))
    await expect(within(region).getByRole('status')).toHaveTextContent('有 2 处没保存')
    await userEvent.click(within(region).getByRole('button', { name: '保存' }))
    const error = await within(canvasElement).findByText('标题不能空着')
    await waitFor(() => expect(error).toBeVisible())
  },
}
