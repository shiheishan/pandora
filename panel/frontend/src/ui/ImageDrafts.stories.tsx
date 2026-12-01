import type { Meta, StoryObj } from '@storybook/react-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { Button } from './Button'
import { ImageDraftStrip, useImageDrafts, type UploadImage } from './ImageDrafts'

// 工单回复框里待发的图：选中即上传，上传中、完成、失败三种状态。示例图在浏览器里现画，不引外部资源。
async function sampleImage(name: string): Promise<File> {
  const canvas = document.createElement('canvas')
  canvas.width = 64
  canvas.height = 64
  const ctx = canvas.getContext('2d')!
  ctx.fillStyle = '#2c5a3f'
  ctx.fillRect(0, 0, 64, 64)
  const blob = await new Promise<Blob>((resolve) => canvas.toBlob((b) => resolve(b!), 'image/png'))
  return new File([blob], name, { type: 'image/png' })
}

function Demo({ fail = false }: { fail?: boolean }) {
  const upload: UploadImage = (file) =>
    new Promise((resolve, reject) =>
      setTimeout(() => (fail ? reject(new Error('上传失败')) : resolve({ id: file.name, remaining: 3 })), 400),
    )
  const drafts = useImageDrafts(upload)
  return (
    <div style={{ display: 'grid', gap: 12, maxWidth: 420 }}>
      <Button onClick={async () => drafts.add([await sampleImage(`shot-${Date.now()}.png`)])}>添加一张示例图</Button>
      <ImageDraftStrip drafts={drafts} />
    </div>
  )
}

const meta = {
  title: '基础组件/ImageDrafts 待发图片',
  component: Demo,
} satisfies Meta<typeof Demo>

export default meta
type Story = StoryObj<typeof meta>

export const 上传成功: Story = {
  play: async ({ canvasElement }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: '添加一张示例图' }))
    // 示例图要先在 canvas 上画出来再转 blob，CI 的慢机器上会超过 waitFor 缺省的 1 秒
    await waitFor(() => expect(canvasElement.querySelector('img')).not.toBeNull(), { timeout: 3000 })
  },
}

export const 上传失败: Story = { args: { fail: true }, play: 上传成功.play }
