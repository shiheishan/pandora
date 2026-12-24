import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import ts from 'typescript'
import { describe, expect, it } from 'vitest'

// ---------------------------------------------------------------------------
// 设计规范（.agents/rules/design-spec.md）在后台页面 TSX 上的守卫：只管会出事的两条，
// 危险动作的按钮用危险样式（第 7 节）、空值的写法（docs/style/display.md）。
// ---------------------------------------------------------------------------

const ADMIN = new URL('../src/admin/', import.meta.url).pathname

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name)
    if (statSync(p).isDirectory()) return walk(p)
    return name.endsWith('.tsx') && !/\.(test|stories)\.tsx$/.test(name) ? [p] : []
  })
}

describe('admin pages follow the admin style spec', () => {
  // 删除、停用、移除、吊销的按钮用危险样式（design-spec.md 第 7 节）
  it('delete, disable, remove and revoke buttons always use the danger style', () => {
    const DANGER = /^(删除|停用|移除|吊销)…?$/
    const hits = walk(ADMIN).flatMap((p) => {
      const src = ts.createSourceFile(p, readFileSync(p, 'utf8'), ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX)
      const out: string[] = []
      const visit = (n: ts.Node) => {
        if (ts.isJsxElement(n) && n.openingElement.tagName.getText(src) === 'Button') {
          const label = n.children.map((c) => (ts.isJsxText(c) ? c.text : '')).join('').trim()
          const variant = n.openingElement.attributes.properties.find((a) => ts.isJsxAttribute(a) && a.name.getText(src) === 'variant')
          if (DANGER.test(label) && !(variant && ts.isJsxAttribute(variant) && variant.initializer?.getText(src) === '"danger"')) {
            out.push(`${relative(ADMIN, p)}:${src.getLineAndCharacterOfPosition(n.getStart(src)).line + 1} ${label}`)
          }
        }
        ts.forEachChild(n, visit)
      }
      visit(src)
      return out
    })
    expect(hits).toEqual([])
  })

  it('the empty value is only「—」, never「–」alone', () => {
    const hits = walk(ADMIN).flatMap((p) => (/['"`>]–['"`<]/.test(readFileSync(p, 'utf8')) ? [relative(ADMIN, p)] : []))
    expect(hits).toEqual([])
  })
})

