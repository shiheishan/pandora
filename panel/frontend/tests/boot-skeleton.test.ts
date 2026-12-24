import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

// 外框剪影的标记只在入口页里放一份，React 侧的加载占位在挂上时把它复制进去（shell/BootSkeleton.tsx）。
// 入口页里没有这份标记时占位是空的、也不报错，所以在这里守住两端的入口页都带着它；
// 复制后的样子由浏览器用例看（tests/ui/runtime.spec.ts 的冷启动一条）。
const entry = (app: string) => readFileSync(fileURLToPath(new URL(`../src/${app}/index.html`, import.meta.url)), 'utf8')

describe('first-frame skeleton', () => {
  it.each(['admin', 'customer'])('%s entry page ships the static markup as the first child of #root', (app) => {
    const root = /<div id="root">([\s\S]*?)<script /.exec(entry(app))?.[1] ?? ''
    expect(root).toMatch(/^\s*(<!--[\s\S]*?-->\s*)?<div class="boot-skel" aria-hidden="true">/)
    expect(root).toContain('<i class="boot-title"></i>')
  })
})
