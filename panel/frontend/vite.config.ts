import react from '@vitejs/plugin-react'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import type { Plugin } from 'vite'
import { minifySync } from 'vite'
import { defineConfig } from 'vitest/config'
import { mockApi } from './dev/mock-api.ts'

// ---------------------------------------------------------------------------
// 一个工程两个入口，但必须分两次构建：一次多入口构建会把两个 index.html 放进
// 同一个 outDir、共用一个 assets/，而网关各自只下发自己目录下的 / 与 /assets/*。
// 所以 mode 即入口：root 指向 src/<app>，产物写到 dist/<app>。
// 组件与令牌的演示在 Storybook（.storybook/，自己的 Vite 配置），不经这里。
// ---------------------------------------------------------------------------
const APPS = ['admin', 'customer'] as const

const isApp = (mode: string): mode is (typeof APPS)[number] => (APPS as readonly string[]).includes(mode)
const here = (path: string) => fileURLToPath(new URL(path, import.meta.url))

// ---------------------------------------------------------------------------
// 主题引导脚本：首帧前写好 <html data-theme>，否则深色用户每次打开都闪白。
// CSP 禁止内联脚本，Vite 又只打包 module 脚本，所以由这个插件把它压缩后作为
// 经典脚本输出到 assets/，文件名带源码的内容哈希（webapp 对 assets/ 下发 immutable 缓存），
// 并紧跟 <meta charset> 之后注入 <script src>。
// ---------------------------------------------------------------------------
const themeBootSource = readFileSync(here('./src/core/theme-boot.js'), 'utf8')
export const themeBootFileName = `assets/theme-boot-${createHash('sha256')
  .update(themeBootSource)
  .digest('hex')
  .slice(0, 8)}.js`

function themeBoot(): Plugin {
  return {
    name: 'pandora-theme-boot',
    configureServer(server) {
      server.middlewares.use(`/${themeBootFileName}`, (_req, res) => {
        res.setHeader('Content-Type', 'text/javascript; charset=utf-8')
        res.end(themeBootSource)
      })
    },
    generateBundle() {
      // 产物里压缩（源码注释占了大半，首屏关键路径上每个字节都算）；开发期照原样下发
      const { code, errors } = minifySync('theme-boot.js', themeBootSource, {})
      if (errors.length > 0) throw new Error(`theme-boot.js failed to minify: ${errors.map((e) => e.message).join('; ')}`)
      this.emitFile({ type: 'asset', fileName: themeBootFileName, source: code })
    },
    transformIndexHtml: {
      order: 'post',
      // 紧跟 <meta charset> 之后：字符集声明留在最前，引导脚本先于样式表与入口模块执行
      handler: (html) => {
        const charset = /<meta charset="[^"]*"\s*\/?>/i
        if (!charset.test(html)) throw new Error('index.html must declare <meta charset> for the theme boot script')
        return html.replace(charset, (tag) => `${tag}\n    <script src="./${themeBootFileName}"></script>`)
      },
    },
  }
}

// ---------------------------------------------------------------------------
// Motion 的构建守卫（规划第 9 节）：Motion 只许出现在登录后用户端页面按需加载的块里。
// 后台产物里一个 Motion 模块都不许有；用户端的入口块及其同步依赖（首页、登录、注册、找回走的路径）也不许有。
// 只看模块路径，不看代码内容：motion、framer-motion、motion-dom、motion-utils 四个包与 ui/motion*.ts(x)。
// ESLint 的 no-restricted-imports 管源码，这里管打包后的结果（防止经别的文件间接带进来）。
// ---------------------------------------------------------------------------
const MOTION_MODULE = /[\\/]node_modules[\\/](motion|framer-motion|motion-dom|motion-utils)[\\/]|[\\/]src[\\/]ui[\\/]motion(-features)?\.tsx?$/

export function motionViolations(app: 'admin' | 'customer', bundle: Record<string, { type: string; isEntry?: boolean; imports?: string[]; moduleIds?: string[] }>): string[] {
  const chunks = Object.entries(bundle).filter(([, c]) => c.type === 'chunk')
  let checked: string[]
  if (app === 'admin') {
    checked = chunks.map(([name]) => name)
  } else {
    // 入口块与它静态 import 的块（同步依赖）
    const seen = new Set<string>()
    const walk = (name: string) => {
      if (seen.has(name)) return
      seen.add(name)
      for (const dep of bundle[name]?.imports ?? []) walk(dep)
    }
    for (const [name, c] of chunks) if (c.isEntry) walk(name)
    checked = [...seen]
  }
  const bad: string[] = []
  for (const name of checked) {
    for (const id of bundle[name]?.moduleIds ?? []) if (MOTION_MODULE.test(id)) bad.push(`${name}: ${id}`)
  }
  return bad
}

function motionGuard(app: 'admin' | 'customer'): Plugin {
  return {
    name: 'pandora-motion-guard',
    apply: 'build',
    generateBundle(_options, bundle) {
      const bad = motionViolations(app, bundle as Parameters<typeof motionViolations>[1])
      if (bad.length > 0) {
        throw new Error(`Motion must not reach the ${app} ${app === 'admin' ? 'bundle' : 'entry chunk or its static imports'} (use ui/motion only in customer/Shell.tsx and customer/screens/**):\n${bad.join('\n')}`)
      }
    },
  }
}

// ---------------------------------------------------------------------------
// 版本号：后台登录页与侧栏的「r55」由构建时注入，发布链设 PANDORA_RELEASE，本地为 dev。
// 开发期后端：设了 PANDORA_API（如 http://127.0.0.1:8081）就把 /v1 代理过去，
// 否则挂 dev/mock-api.ts 的假后端（只在 serve 时加入插件列表，构建产物里没有它）。
// ---------------------------------------------------------------------------
export default defineConfig(({ mode, command }) => {
  if (mode === 'test') {
    return {
      plugins: [react()],
      test: {
        root: here('.'),
        include: ['src/**/*.test.{ts,tsx}', 'tests/**/*.test.ts'],
      },
    }
  }
  if (!isApp(mode)) {
    throw new Error(`unknown mode "${mode}": use --mode admin or --mode customer`)
  }
  const entry = mode
  const apiTarget = process.env.PANDORA_API
  return {
    root: here(`./src/${entry}`),
    // 后台挂在 nginx 高熵前缀后面，入口与资源一律相对引用
    base: './',
    publicDir: false,
    plugins: [react(), themeBoot(), motionGuard(entry), ...(command === 'serve' && !apiTarget ? [mockApi(entry)] : [])],
    server: apiTarget ? { proxy: { '/v1': { target: apiTarget, changeOrigin: true } } } : undefined,
    build: {
      outDir: here(`./dist/${entry}`),
      emptyOutDir: true,
      assetsDir: 'assets',
      // .vite/manifest.json 不进产物，也就不会被嵌入
      manifest: false,
      // 字体等小文件也走独立文件：CSP 的 font-src 只放行 'self'，不放行 data:
      assetsInlineLimit: 0,
    },
  }
})
