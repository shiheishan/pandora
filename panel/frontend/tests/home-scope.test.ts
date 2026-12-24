// 首页片段样式（src/customer/home.css）的守卫。Tailwind 12-24 起全站启用，原来「Tailwind 只在首页里」那一组断言已删；留下的是：
// 1. home.css 自写的规则都限在 #ph-home 里或只选 ph- 前缀的类，关键帧用 ph- 前缀：首页不改面板别处的令牌和样式；
// 2. 品牌色只引品牌令牌（后台改了主题色首页跟着变），品牌名只经模板的 {{.SiteName}}；
// 3. 自写的全局类名（base.css 的辅助类、boot.css、首页的 ph- 类）不与 Tailwind 工具类同名：同名的话那个类会多吃一份工具类的样式。
// 判断「是不是 Tailwind 类」用 Tailwind 自己的编译器（与用户端入口同一份 home.css → styles/tailwind.css 配置），不手写类名清单。
import { readdirSync, readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import path from 'node:path'
import { compile } from 'tailwindcss'
import { describe, expect, it } from 'vitest'

const frontend = path.resolve(import.meta.dirname, '..')
const panel = path.resolve(frontend, '..')
const homeCssPath = path.join(frontend, 'src/customer/home.css')
const homeTemplate = path.join(panel, 'internal/pkg/webapp/home_render.go')
const read = (f: string) => readFileSync(f, 'utf8')
const stripComments = (s: string) => s.replace(/\/\*[\s\S]*?\*\//g, '')

const require = createRequire(path.join(frontend, 'package.json'))
// 与 vite 插件同一套解析：相对路径按所在文件，包名按 node_modules
const homeCompiler = () =>
  compile(read(homeCssPath), {
    base: path.dirname(homeCssPath),
    async loadStylesheet(id, base) {
      const p = id.startsWith('.') ? path.resolve(base, id) : require.resolve(id)
      return { path: p, base: path.dirname(p), content: read(p) }
    },
  })

type Rule = { selector: string; at: string[]; decls: [string, string][] }

/** 按顶层逗号切选择器列表（:where(a, b) 里的逗号不算） */
function splitSelectors(sel: string): string[] {
  const parts: string[] = []
  let depth = 0
  let cur = ''
  for (const ch of sel) {
    if (ch === '(' || ch === '[') depth++
    else if (ch === ')' || ch === ']') depth--
    if (ch === ',' && depth === 0) {
      parts.push(cur.trim())
      cur = ''
    } else cur += ch
  }
  return [...parts, cur.trim()].filter(Boolean)
}

/** 把样式表拆成平铺的样式规则：记下所在 @层/@media 链，CSS 嵌套的 & 按父选择器展开 */
function flatten(css: string, at: string[] = [], parent = ''): { rules: Rule[]; atRules: string[] } {
  const rules: Rule[] = []
  const atRules: string[] = []
  const decls: [string, string][] = []
  let i = 0
  let buf = ''
  while (i < css.length) {
    const ch = css[i]!
    if (ch === ';') {
      const d = buf.trim()
      if (d.startsWith('@')) atRules.push(d)
      else if (d) {
        const k = d.indexOf(':')
        decls.push([d.slice(0, k).trim(), d.slice(k + 1).trim()])
      }
      buf = ''
      i++
    } else if (ch === '{') {
      let depth = 1
      let j = i + 1
      for (; depth > 0; j++) depth += css[j] === '{' ? 1 : css[j] === '}' ? -1 : 0
      const prelude = buf.trim()
      const body = css.slice(i + 1, j - 1)
      if (prelude.startsWith('@')) {
        atRules.push(prelude)
        if (!/^@(?:keyframes|property|font-face|theme)\b/.test(prelude)) {
          const inner = flatten(body, [...at, prelude], parent)
          rules.push(...inner.rules)
          atRules.push(...inner.atRules)
        }
      } else {
        const sel = parent ? splitSelectors(prelude).flatMap((s) => splitSelectors(parent).map((p) => (s.includes('&') ? s.replaceAll('&', p) : `${p} ${s}`))).join(', ') : prelude
        const inner = flatten(body, at, sel)
        rules.push(...inner.rules)
        atRules.push(...inner.atRules)
      }
      buf = ''
      i = j
    } else {
      buf += ch
      i++
    }
  }
  const last = buf.trim()
  if (last && !last.startsWith('@')) {
    const k = last.indexOf(':')
    decls.push([last.slice(0, k).trim(), last.slice(k + 1).trim()])
  }
  if (parent && decls.length) rules.push({ selector: parent, at, decls })
  return { rules, atRules }
}

describe('首页样式不改面板别处的令牌和样式', () => {
  const { rules, atRules } = flatten(stripComments(read(homeCssPath)))
  // 限在首页：选择器里有 #ph-home，或只选 ph- 前缀的首页专用类
  const scoped = (sel: string) => splitSelectors(sel).every((s) => s.includes('#ph-home') || /^[^\s]*\.ph-/.test(s))

  it('home.css 能解析出首页规则', () => {
    expect(rules.length).toBeGreaterThan(30)
    expect(rules.filter((r) => r.selector.includes('#ph-home')).length).toBeGreaterThan(10)
  })

  it('每条规则都限在 #ph-home 里，或只选 ph- 前缀的类', () => {
    const bad = rules.filter((r) => !scoped(r.selector)).map((r) => r.selector)
    expect(bad, '首页不许写 :root、html、body、* 等全局规则；全站的写进 styles/').toEqual([])
  })

  it('变量只在 #ph-home 上改，@keyframes 只用 ph- 前缀', () => {
    const badVar = rules.filter((r) => !r.selector.includes('#ph-home')).flatMap((r) => r.decls.filter(([k]) => k.startsWith('--')).map(([k]) => `${r.selector} { ${k} }`))
    expect(badVar, '令牌与 shadcn 变量（--brand、--background、--radius-md 等）只能在 #ph-home 里改写').toEqual([])
    const frames = atRules.filter((a) => a.startsWith('@keyframes')).filter((a) => !/^@keyframes\s+ph-/.test(a))
    expect(frames).toEqual([])
  })

  it('品牌色取后台主题、品牌名取站点设置，都不写死', async () => {
    // 首页的主色、焦点环与品牌点缀只引用用户端的品牌令牌（后台主题色经 appearance.ts 写进这些令牌）
    const brandVars = rules.flatMap((r) => r.decls).filter(([k]) => ['--primary', '--primary-foreground', '--ring', '--sh-brand'].includes(k))
    expect(brandVars.length).toBeGreaterThanOrEqual(6)
    expect(brandVars.filter(([, v]) => !/^var\(--(?:brand|on-brand|brand-mark)\)$/.test(v))).toEqual([])
    // 模板里的 bg-brand 读 --sh-brand，首页把它指到品牌点缀色
    const compiled = flatten(stripComments((await homeCompiler()).build(['bg-brand', 'animate-fade-up']))).rules
    expect(compiled.find((r) => r.selector === '.bg-brand')?.decls).toEqual([['background-color', 'var(--sh-brand)']])
    expect(compiled.find((r) => r.selector === '.animate-fade-up')?.decls[0]?.[1]).toMatch(/^ph-fade-up /)
    expect(rules.find((r) => r.selector === '#ph-home')?.decls).toContainEqual(['--sh-brand', 'var(--brand-mark)'])
    // 品牌名只经模板的 {{.SiteName}}，不写产品缺省名
    const template = read(homeTemplate)
    expect(template).toContain('{{.SiteName}}')
    expect(`${template}\n${read(homeCssPath)}`).not.toMatch(/pandora|潘多拉/i)
  })
})

describe('自写的全局类名不与 Tailwind 工具类同名', () => {
  const walk = (dir: string): string[] =>
    readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(path.join(dir, e.name)) : [path.join(dir, e.name)]))
  // 不经 CSS Modules 改名的样式文件：类名原样进页面，和工具类在同一个名字空间里
  const globalCss = walk(path.join(frontend, 'src')).filter((f) => f.endsWith('.css') && !f.endsWith('.module.css'))

  it('base.css、boot.css、home.css 等全局样式里的类名都不是工具类', async () => {
    const where = new Map<string, string>()
    for (const f of globalCss) {
      const preludes = [...stripComments(read(f)).matchAll(/([^{};]+)\{/g)].map((m) => m[1]!).filter((p) => !p.trim().startsWith('@'))
      for (const p of preludes) for (const m of p.matchAll(/\.(-?[_a-zA-Z][\w-]*)/g)) where.set(m[1]!, path.relative(frontend, f))
    }
    expect(where.size, '提取到的类名太少，提取逻辑可能失效').toBeGreaterThan(20)
    const compiler = await homeCompiler()
    let prev = compiler.build([])
    const hits: string[] = []
    for (const [name, file] of where) {
      const out = compiler.build([name])
      if (out !== prev) hits.push(`${name}（${file}）`)
      prev = out
    }
    expect(hits, '换个名字：与工具类同名的全局类会多吃一份 Tailwind 的样式').toEqual([])
  })
})
