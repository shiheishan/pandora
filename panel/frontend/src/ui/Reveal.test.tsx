import type { ReactElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { FilterTabs, Input, Reveal } from './index'

const html = (node: ReactElement) => renderToStaticMarkup(node)

describe('Reveal', () => {
  it('收起时不挂载内容；一开始就打开的直接是展开稳定的样子（不播动画）', () => {
    expect(html(<Reveal open={false}>里面</Reveal>)).toBe('')
    const out = html(<Reveal open>里面</Reveal>)
    expect(out).toContain('里面')
    expect(out).toContain('data-open')
    expect(out).toContain('data-settled')
    expect(out).not.toContain('inert')
  })

  it('keepMounted：收起时内容还在，但整块 inert', () => {
    const out = html(
      <Reveal open={false} keepMounted>
        草稿
      </Reveal>,
    )
    expect(out).toContain('草稿')
    expect(out).toContain('inert')
    expect(out).toContain('data-closed')
  })
})

describe('Field 的说明与报错', () => {
  it('没有说明也没有报错时不画文字；报错带 role=alert 并接到输入框的 aria-describedby', () => {
    expect(html(<Input label="邮箱" />)).not.toContain('role="alert"')
    const out = html(<Input id="e" label="邮箱" error="请输入邮箱" />)
    expect(out).toMatch(/<span id="e-message"[^>]*role="alert"[^>]*>请输入邮箱<\/span>/)
    expect(out).toContain('aria-describedby="e-message"')
  })
})

describe('FilterTabs 的计数', () => {
  const tabs = (count: number | null | undefined) =>
    html(<FilterTabs label="按状态筛选" value="all" onChange={() => {}} items={[{ value: 'all', label: '全部' }, { value: 'offline', label: '离线', ...(count === undefined ? {} : { count }) }]} />)

  it('数字照写；null 留位不显示、读屏不读；不传就没有这一格', () => {
    expect(tabs(3)).toMatch(/<span class="[^"]*">3<\/span>/)
    expect(tabs(null)).toMatch(/aria-hidden="true" data-empty="true"/)
    expect(tabs(undefined)).not.toContain('data-empty')
    expect(tabs(undefined)).not.toMatch(/>0<\/span>/)
  })
})
