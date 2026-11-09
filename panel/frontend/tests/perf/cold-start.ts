// 前端冷启动测速：无头 Chromium（Playwright），登录态下反复冷启动或热启动每个页面，量「数据到齐」「FCP」「LCP」「传输量」。
//
// 为什么不用 ego 浏览器：窗口被遮挡时它每秒只画约 3 帧，LCP 与首屏绘制偏大，会把「没画」误判成「渲染慢」。
// 本脚本会量帧率，低于 30 帧/秒的轮次整行标注，不能当渲染结论。
//
// 怎么跑、怎么读结果见 .claude/rules/frontend-perf.md。输入全走环境变量，口令只放 0600 文件（不进命令行参数）：
//   PERF_PORTAL_URL / PERF_ADMIN_URL   入口地址（后台地址带高熵前缀，只从环境读，输出里不打印，报错信息里也会打码）
//   PERF_PORTAL_CRED / PERF_ADMIN_CRED 凭据文件：第一行邮箱，第二行口令
//   PERF_MOCK=1                        对本机假后端（dev/mock-api.ts 的演示账号），不读凭据文件；配合 tests/perf/mock-serve.ts
//   PERF_MODE=cold|warm                缺省 cold（关缓存）；warm 用 HTTP 缓存
//   PERF_RUNS=5  PERF_SETTLE_MS=4000   每页轮数；页面 load 之后再等多久取指标
//   PERF_GAP_MS=0                      轮与轮之间的间隔。对真站要 ≥25000：后台前缀下的接口与静态文件共用每分钟 300 次的限速
//   PERF_ONLY=<正则>                   只测名字匹配的页面
//   PERF_TPUT=<字节/秒>  PERF_LAT=<毫秒>  下行带宽与延迟模拟
//   PERF_TARGET_PORTAL_MS / PERF_TARGET_ADMIN_MS  目标：数据到齐中位数超了就以退出码 1 结束
//   PERF_WATERFALL=1                   每页最后一轮打印资源瀑布（文件名[传输 KB]@开始-结束 ms）
//   PERF_OUT=<路径>                    把结果写成 JSON
//   PERF_INSECURE=1                    接受自签证书（假后端用）  CHROME=<可执行文件>  不用 Playwright 自带的浏览器
import { readFile, writeFile } from 'node:fs/promises'
import { chromium, type Page } from '@playwright/test'

interface Spec {
  name: string
  hash: string
}

interface Group {
  app: 'portal' | 'admin'
  base: string
  email: string
  pass: string
  pages: Spec[]
  targetMs: number | null
}

interface Run {
  ready: number
  fcp: number
  lcp: number
  kb: number
  fps: number
  n429: number
  wf: string[]
}

const env = (key: string): string | undefined => process.env[key]?.trim() || undefined

function num(key: string, fallback: number): number {
  const raw = env(key)
  if (raw === undefined) return fallback
  const value = Number(raw)
  if (!Number.isFinite(value)) throw new Error(`${key} 不是数字`)
  return value
}

const mock = env('PERF_MOCK') === '1'
const mode = env('PERF_MODE') ?? 'cold'
if (mode !== 'cold' && mode !== 'warm') throw new Error('PERF_MODE 只能是 cold 或 warm')
const runs = num('PERF_RUNS', 5)
const settleMs = num('PERF_SETTLE_MS', 4000)
const gapMs = num('PERF_GAP_MS', 0)
const only = env('PERF_ONLY') ? new RegExp(env('PERF_ONLY')!) : null
const lowFps = 30

// 假后端的演示账号，与 dev/mock-api.ts 的 MOCK_ACCOUNTS 一致（虚构数据）
const MOCK_ACCOUNT = {
  portal: { email: 'user@example.test', pass: 'pandora-dev-pass' },
  admin: { email: 'admin@example.test', pass: 'pandora-dev-pass' },
}

async function credentials(app: 'portal' | 'admin'): Promise<{ email: string; pass: string }> {
  if (mock) return MOCK_ACCOUNT[app]
  const key = app === 'portal' ? 'PERF_PORTAL_CRED' : 'PERF_ADMIN_CRED'
  const file = env(key)
  if (!file) throw new Error(`缺 ${key}（凭据文件，第一行邮箱、第二行口令）`)
  const [email, pass] = (await readFile(file, 'utf8')).split(/\r?\n/).map((line) => line.trim())
  if (!email || !pass) throw new Error(`${key} 指向的文件要有两行：邮箱、口令`)
  return { email, pass }
}

async function groups(): Promise<Group[]> {
  const out: Group[] = []
  const portal = env('PERF_PORTAL_URL')
  const admin = env('PERF_ADMIN_URL')
  if (portal) {
    out.push({
      app: 'portal',
      base: portal,
      ...(await credentials('portal')),
      targetMs: env('PERF_TARGET_PORTAL_MS') ? num('PERF_TARGET_PORTAL_MS', 0) : null,
      pages: [
        { name: '门户-我的套餐', hash: '#/subs' },
        { name: '门户-选购', hash: '#/plans' },
        { name: '门户-订单', hash: '#/orders' },
      ],
    })
  }
  if (admin) {
    out.push({
      app: 'admin',
      base: admin,
      ...(await credentials('admin')),
      targetMs: env('PERF_TARGET_ADMIN_MS') ? num('PERF_TARGET_ADMIN_MS', 0) : null,
      pages: [
        { name: '后台-仪表盘', hash: '#/dashboard' },
        { name: '后台-订单', hash: '#/billing/orders' },
        { name: '后台-用户列表', hash: '#/users/list' },
        { name: '后台-节点', hash: '#/nodes/nodes' },
      ],
    })
  }
  if (out.length === 0) throw new Error('至少给 PERF_PORTAL_URL 或 PERF_ADMIN_URL 之一')
  return out
}

/** 报错信息里的入口地址（后台带高熵前缀）一律打码 */
function redact(text: string, bases: string[]): string {
  let out = text
  for (const base of bases) out = out.split(base).join('<入口>').split(base.replace(/\/$/, '')).join('<入口>')
  return out
}

const median = (values: number[]): number => {
  const sorted = [...values].sort((a, b) => a - b)
  return sorted[Math.floor(sorted.length / 2)] ?? 0
}

/** 在页面里取一轮指标：数据到齐 = 最后一个业务接口（不含事件流）的 responseEnd */
function measure(page: Page): Promise<Run> {
  return page.evaluate(async () => {
    const collect = (type: string) =>
      new Promise<PerformanceEntryList>((resolve) => {
        const all: PerformanceEntryList = []
        try {
          new PerformanceObserver((list) => all.push(...list.getEntries())).observe({ type, buffered: true })
        } catch {
          // 浏览器不支持这个类型
        }
        setTimeout(() => resolve(all), 300)
      })
    const fps = await new Promise<number>((resolve) => {
      let frames = 0
      const start = performance.now()
      const tick = () => {
        frames++
        if (performance.now() - start < 500) requestAnimationFrame(tick)
        else resolve(frames * 2)
      }
      requestAnimationFrame(tick)
    })
    const lcp = (await collect('largest-contentful-paint')).at(-1)
    const resources = performance.getEntriesByType('resource') as PerformanceResourceTiming[]
    const api = resources.filter((r) => /\/v1\//.test(r.name) && !/\/v1\/events/.test(r.name))
    const nav = performance.getEntriesByType('navigation')[0] as PerformanceNavigationTiming | undefined
    const bytes = resources.reduce((sum, r) => sum + (r.transferSize || 0), 0) + (nav?.transferSize ?? 0)
    const short = (r: PerformanceResourceTiming) =>
      r.name.includes('/v1/') ? 'v1/' + new URL(r.name).pathname.split('/v1/').pop() : (r.name.split('/').pop() ?? '').slice(0, 24)
    return {
      ready: Math.round(Math.max(0, ...api.map((r) => r.responseEnd))),
      fcp: Math.round(performance.getEntriesByName('first-contentful-paint')[0]?.startTime ?? 0),
      lcp: Math.round(lcp?.startTime ?? 0),
      kb: Math.round(bytes / 1024),
      fps,
      n429: resources.filter((r) => r.responseStatus === 429).length,
      wf: [...resources]
        .sort((a, b) => a.startTime - b.startTime)
        .map((r) => `${short(r)}[${Math.round((r.transferSize || 0) / 1024)}k]@${Math.round(r.startTime)}-${Math.round(r.responseEnd)}`),
    }
  })
}

const chrome = env('CHROME')
const browser = await chromium.launch({ headless: true, ...(chrome ? { executablePath: chrome } : {}) })
const results: { page: string; ready: number; lcp: number; kb: number; runs: number[]; tainted: number; slowFrames: number }[] = []
let missed = false
const all = await groups()
const bases = all.map((g) => g.base)

try {
  for (const group of all) {
    const context = await browser.newContext({ viewport: { width: 1920, height: 1080 }, ignoreHTTPSErrors: env('PERF_INSECURE') === '1' })
    const page = await context.newPage()
    const first = group.pages[0]!
    await page.goto(group.base + first.hash, { timeout: 60_000 })
    await page.waitForTimeout(3000)
    if (await page.locator('input[type=password]').count()) {
      await page.locator('input[type=email], input[autocomplete=username], input[name=email]').first().fill(group.email)
      await page.locator('input[type=password]').first().fill(group.pass)
      await page.keyboard.press('Enter')
      await page.waitForFunction(() => !document.querySelector('input[type=password]'), undefined, { timeout: 30_000 })
      await page.waitForTimeout(2000)
    }
    const cdp = await context.newCDPSession(page)
    await cdp.send('Network.enable')
    await cdp.send('Network.setCacheDisabled', { cacheDisabled: mode === 'cold' })
    if (env('PERF_LAT') || env('PERF_TPUT')) {
      await cdp.send('Network.emulateNetworkConditions', {
        offline: false,
        latency: num('PERF_LAT', 0),
        downloadThroughput: num('PERF_TPUT', -1),
        uploadThroughput: -1,
      })
    }

    for (const spec of group.pages) {
      if (only && !only.test(spec.name)) continue
      const taken: Run[] = []
      for (let i = 0; i < runs; i++) {
        await page.goto('about:blank')
        if (gapMs) await page.waitForTimeout(gapMs)
        await page.goto(group.base + spec.hash, { timeout: 60_000 })
        await page.waitForLoadState('load')
        await page.waitForTimeout(settleMs)
        taken.push(await measure(page))
      }
      // 吃到 429 的轮次不是干净数据（分包重下、接口被限），中位数只用干净轮次；全脏就退回用全部并在下面提示
      const clean = taken.filter((r) => r.n429 === 0)
      const basis = clean.length > 0 ? clean : taken
      const row = {
        page: spec.name,
        ready: median(basis.map((r) => r.ready)),
        lcp: median(basis.map((r) => r.lcp)),
        kb: median(basis.map((r) => r.kb)),
        runs: taken.map((r) => r.ready),
        tainted: taken.length - clean.length,
        slowFrames: taken.filter((r) => r.fps < lowFps).length,
      }
      results.push(row)
      const flags = [
        row.tainted ? `${row.tainted} 轮吃到 429${clean.length === 0 ? '（全部，中位数不可信）' : '（已剔除）'}` : '',
        row.slowFrames ? `${row.slowFrames} 轮帧率低于 ${lowFps}（LCP 不可信）` : '',
        group.targetMs !== null && row.ready > group.targetMs ? `未达目标 ${group.targetMs} ms` : '',
      ].filter(Boolean)
      if (group.targetMs !== null && row.ready > group.targetMs) missed = true
      console.log(`${spec.name}  到齐 ${row.ready} ms  LCP ${row.lcp} ms  传输 ${row.kb} KB  逐轮 ${row.runs.join('/')}${flags.length ? '  ⚠ ' + flags.join('；') : ''}`)
      if (env('PERF_WATERFALL') === '1') console.log('  瀑布:', taken.at(-1)?.wf.join('  '))
    }
    await context.close()
  }
} catch (error) {
  console.error(redact(error instanceof Error ? error.message : String(error), bases))
  process.exitCode = 1
} finally {
  await browser.close()
}

const out = env('PERF_OUT')
if (out) await writeFile(out, JSON.stringify({ mode, runs, gapMs, results }, null, 2))
if (missed && !process.exitCode) process.exitCode = 1
