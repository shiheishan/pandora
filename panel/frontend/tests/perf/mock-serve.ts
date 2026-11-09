// 本机假后端 A/B 用的静态服务：入口页与 /assets/* 用构建产物（DIST），/v1 交给 vite 中间件模式下的 dev 假后端（dev/mock-api.ts）。
// 资源与接口各加固定延迟、走 HTTP/2（HTTP/1.1 的 6 连接上限会扭曲并发加载的结果），所以改前改后只差前端产物，没有线上网络的噪声。
// 只听 127.0.0.1，自签证书每次现生成在临时目录（要本机有 openssl）。在 panel/frontend 目录下跑：
//   npx vite build --mode portal --outDir /tmp/ab-a/portal --emptyOutDir        （改前、改后各构建一份）
//   APP=portal DIST=/tmp/ab-a/portal PORT=8611 node tests/perf/mock-serve.ts
// 环境变量：APP=portal|admin  DIST=<构建产物目录>  PORT  ASSET_DELAY（毫秒，缺省 150）  API_DELAY（毫秒，缺省 330）
import { spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync } from 'node:fs'
import { readFile } from 'node:fs/promises'
import type { IncomingMessage, ServerResponse } from 'node:http'
import { createSecureServer } from 'node:http2'
import { tmpdir } from 'node:os'
import { extname, join } from 'node:path'
import { gzipSync } from 'node:zlib'
import { createServer } from 'vite'

const app = process.env.APP
const dist = process.env.DIST
const port = Number(process.env.PORT)
const assetDelay = Number(process.env.ASSET_DELAY ?? 150)
const apiDelay = Number(process.env.API_DELAY ?? 330)
if ((app !== 'portal' && app !== 'admin') || !dist || !Number.isInteger(port)) {
  throw new Error('要设 APP=portal|admin、DIST=<构建产物目录>、PORT=<端口>')
}

const types: Record<string, string> = {
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.woff2': 'font/woff2',
  '.html': 'text/html; charset=utf-8',
}
const gzipped = new Map<string, Buffer>()

const dir = mkdtempSync(join(tmpdir(), 'pandora-mock-serve-'))
const openssl = spawnSync(
  'openssl',
  ['req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '2', '-subj', '/CN=localhost', '-addext', 'subjectAltName=DNS:localhost,IP:127.0.0.1', '-keyout', join(dir, 'k.pem'), '-out', join(dir, 'c.pem')],
  { stdio: 'ignore' },
)
if (openssl.status !== 0) throw new Error('生成自签证书失败：本机要有 openssl')

const vite = await createServer({ mode: app, server: { middlewareMode: true, hmr: false, ws: false }, appType: 'custom', logLevel: 'error' })

createSecureServer({ key: readFileSync(join(dir, 'k.pem')), cert: readFileSync(join(dir, 'c.pem')), allowHTTP1: true }, (req, res) => {
  const url = new URL(req.url ?? '/', 'https://localhost')
  if (url.pathname === '/' || url.pathname === '/index.html' || url.pathname.startsWith('/assets/')) {
    const file = join(dist, url.pathname === '/' ? 'index.html' : url.pathname)
    setTimeout(() => {
      void readFile(file).then(
        (raw) => {
          const ext = extname(file)
          const head: Record<string, string> = {
            'Content-Type': types[ext] ?? 'application/octet-stream',
            'Cache-Control': ext === '.html' ? 'no-store' : 'public, max-age=31536000, immutable',
          }
          let body: Uint8Array = raw
          if (ext !== '.woff2' && /gzip/.test(req.headers['accept-encoding'] ?? '')) {
            if (!gzipped.has(file)) gzipped.set(file, gzipSync(raw, { level: 9 }))
            head['Content-Encoding'] = 'gzip'
            body = gzipped.get(file)!
          }
          res.writeHead(200, head)
          res.end(body)
        },
        () => {
          res.writeHead(404)
          res.end()
        },
      )
    }, assetDelay)
    return
  }
  if (!url.pathname.startsWith('/v1/')) {
    res.writeHead(404)
    res.end()
    return
  }
  // 实时长连接不加延迟，照常交给假后端
  setTimeout(
    () =>
      vite.middlewares(req as unknown as IncomingMessage, res as unknown as ServerResponse, () => {
        res.writeHead(404)
        res.end()
      }),
    url.pathname === '/v1/events' ? 0 : apiDelay,
  )
}).listen(port, '127.0.0.1', () => console.log(`mock-serve ready ${app} ${port}`))
