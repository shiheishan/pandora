import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import { cn, TEXT_ROLES } from './utils'

const css = readFileSync(fileURLToPath(new URL('../styles/tailwind.css', import.meta.url)), 'utf8')
/** tailwind.css 里声明的字号角色：--text-<名>: …（带 --line-height 这类后缀的是同一个角色的附属值） */
const declared = [...css.matchAll(/^\s*--text-([a-z-]+?):/gm)].map((m) => m[1] ?? '').filter((name) => !name.includes('--'))

describe('cn', () => {
  it('knows every type role declared in tailwind.css', () => {
    expect([...new Set(declared)].sort()).toEqual([...TEXT_ROLES].sort())
  })

  it('keeps a type role next to a text colour', () => {
    for (const role of TEXT_ROLES) expect(cn(`text-${role}`, 'text-muted-foreground')).toBe(`text-${role} text-muted-foreground`)
  })

  it('lets a later type role replace an earlier one', () => {
    expect(cn('text-body', 'text-label')).toBe('text-label')
    expect(cn('text-sm', 'text-title')).toBe('text-title')
  })
})
