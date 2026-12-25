import type { ReactElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { ActiveFilters, FilterButton } from './ListFilter'

const html = (node: ReactElement) => renderToStaticMarkup(node)
const noop = () => {}

describe('FilterButton', () => {
  it('写出已选个数；一项没选时不带数', () => {
    expect(html(<FilterButton count={2} onClick={noop} />)).toContain('aria-label="已选 2 项"')
    expect(html(<FilterButton count={0} onClick={noop} />)).not.toContain('已选')
  })
})

describe('ActiveFilters', () => {
  it('每个条件一枚可去掉的标签，后面跟「清除全部」', () => {
    const out = html(<ActiveFilters items={[{ key: 'k', label: '类型 新购', onClear: noop }, { key: 'so', label: '来源 网页', onClear: noop }]} onClear={noop} />)
    expect(out).toContain('aria-label="去掉：类型 新购"')
    expect(out).toContain('aria-label="去掉：来源 网页"')
    expect(out).toContain('清除全部')
  })

  it('没有条件时整行不出现，表格不留空行', () => {
    expect(html(<ActiveFilters items={[]} onClear={noop} />)).toBe('')
  })
})
