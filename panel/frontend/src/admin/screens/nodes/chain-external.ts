/**
 * 链式组「外部落地」的导入：把粘贴的分享链接或 Clash 配置里的 proxies 转成成员的外部出站（type + settings）。
 * 类型只有入口节点（pdnd/outbound）能拨的 shadowsocks、socks、http（含 HTTPS），与后端 node/service/chain_external.go 同口径；
 * 认得出但入口节点拨不了的协议（vless、vmess、trojan、hysteria2、tuic、anytls…）逐条报出来，不静默丢掉。
 */

export type ChainExternalType = 'shadowsocks' | 'socks' | 'http'

export interface ChainExternalItem {
  /** 订阅里的线路名（成员名） */
  name: string
  type: ChainExternalType
  settings: Record<string, string | number | boolean>
}

/**
 * 一条解析结果：成功是 item，失败是 error。where 只用来对上是哪一条：序号、协议、地址:端口，
 * 不带原链接（原文里常有用户名、密码、令牌，不能回显到界面）。
 */
export type ChainExternalParsed = { item: ChainExternalItem; error?: undefined; where: string } | { item?: undefined; error: string; where: string }

/** 与节点端 outbound.secureShadowsocksMethods 同表 */
export const CHAIN_SS_METHODS = [
  'aes-128-gcm',
  'aes-192-gcm',
  'aes-256-gcm',
  'chacha20-ietf-poly1305',
  'xchacha20-ietf-poly1305',
  '2022-blake3-aes-128-gcm',
  '2022-blake3-aes-256-gcm',
  '2022-blake3-chacha20-poly1305',
] as const

/** 2022 系列每段密钥 base64 解出来的字节数（与节点端、后端同口径）；chacha20 只能一段 */
const SS2022_KEY_LEN: Record<string, number> = {
  '2022-blake3-aes-128-gcm': 16,
  '2022-blake3-aes-256-gcm': 32,
  '2022-blake3-chacha20-poly1305': 32,
}

function ss2022KeyError(method: string, password: string): string | null {
  const want = SS2022_KEY_LEN[method]
  if (!want) return null
  const parts = password.split(':')
  if (method.includes('chacha20') && parts.length > 1) return '2022-blake3-chacha20-poly1305 不支持多段密钥'
  for (const part of parts) {
    if (!/^[A-Za-z0-9+/]+={0,2}$/.test(part)) return '2022 密钥要是 base64'
    try {
      if (atob(part).length !== want) return `2022 密钥长度不对（要 ${want} 字节）`
    } catch {
      return '2022 密钥要是 base64'
    }
  }
  return null
}

/** 本机、内网、保留地址（后端按完整规则再判一次，这里只挡常见的） */
function privateHost(host: string): boolean {
  const h = host.toLowerCase().replace(/\.$/, '')
  if (h === 'localhost' || h.endsWith('.localhost')) return true
  const v4 = /^(\d+)\.(\d+)\.(\d+)\.(\d+)$/.exec(h)
  if (v4) {
    const [a, b] = [Number(v4[1]), Number(v4[2])]
    return a === 0 || a === 10 || a === 127 || (a === 169 && b === 254) || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168) || (a === 100 && b >= 64 && b <= 127) || a >= 224
  }
  return h === '::' || h === '::1' || /^f[cd]/.test(h) || /^fe[89ab]/.test(h)
}

const UNSUPPORTED = ['vless', 'vmess', 'trojan', 'hysteria2', 'hy2', 'hysteria', 'tuic', 'anytls', 'wireguard', 'mieru', 'naive', 'ssr', 'snell']

export const CHAIN_EXTERNAL_LABEL: Record<ChainExternalType, string> = { shadowsocks: 'Shadowsocks', socks: 'SOCKS5', http: 'HTTP' }

/** 列表里一行外部落地的摘要：「Shadowsocks · a.example:8388」 */
export function externalSummary(ext: { type: string; settings: Record<string, unknown> }): string {
  const label = CHAIN_EXTERNAL_LABEL[ext.type as ChainExternalType] ?? ext.type
  const tls = ext.type === 'http' && ext.settings.tls === true ? 'S' : ''
  const server = String(ext.settings.server ?? '')
  const host = server.includes(':') ? `[${server}]` : server
  return `${label}${tls} · ${host}:${String(ext.settings.server_port ?? '')}`
}

/** 「第 3 条 · socks5 · b.example:1080」：只拼序号、协议、主机与端口，不含用户名密码与参数 */
function whereOf(n: number | undefined, proto: string, host?: string, port?: unknown): string {
  const parts: string[] = []
  if (n) parts.push(`第 ${n} 条`)
  parts.push(proto || '未知协议')
  const h = (host ?? '').trim().replace(/^\[|\]$/g, '')
  if (h) parts.push(`${h.includes(':') ? `[${h}]` : h}${port ? `:${String(port)}` : ''}`)
  return parts.join(' · ')
}

/** 从任意 scheme://[userinfo@]host[:port]… 里只取主机与端口（用于报错定位，取不出就不显示地址） */
function hostPortOf(raw: string): { host?: string; port?: string } {
  const rest = raw.replace(/^[a-z0-9+.-]+:\/\//i, '')
  // 取最后一个 @ 之后：密码里没转义的 @ 也不会把凭据当成地址
  const m = /^(\[[^\]]+\]|[^:/?#]+)(?::(\d+))?/.exec(rest.slice(rest.lastIndexOf('@') + 1))
  return m ? { host: m[1], port: m[2] } : {}
}

function decodeBase64(s: string): string | null {
  try {
    const norm = s.replace(/-/g, '+').replace(/_/g, '/')
    const bin = atob(norm + '='.repeat((4 - (norm.length % 4)) % 4))
    return new TextDecoder().decode(Uint8Array.from(bin, (c) => c.charCodeAt(0)))
  } catch {
    return null
  }
}

function portOf(raw: unknown): number | null {
  const n = typeof raw === 'number' ? raw : Number(String(raw ?? '').trim())
  return Number.isInteger(n) && n >= 1 && n <= 65535 ? n : null
}

function hostOf(raw: string): string {
  return raw.replace(/^\[|\]$/g, '')
}

/** 按类型拼成后端收的 settings；缺字段或不合法返回错误文字 */
function build(name: string, type: ChainExternalType, f: { server: string; port: unknown; method?: string; password?: string; username?: string; tls?: boolean; sni?: string; insecure?: boolean }): ChainExternalItem | string {
  const server = hostOf(f.server.trim())
  const port = portOf(f.port)
  if (!server || /[\s/\\?#@]/.test(server)) return '地址不对'
  if (privateHost(server)) return '地址不能是本机、内网或保留地址'
  if (port === null) return '端口要在 1 到 65535 之间'
  if (f.insecure) return '不能跳过证书校验'
  if (f.password && f.password.trim() && f.password.trim() !== f.password) return '密码首尾不能有空白'
  const password = f.password?.trim() ? f.password : ''
  const settings: ChainExternalItem['settings'] = { server, server_port: port }
  if (type === 'shadowsocks') {
    const method = (f.method ?? '').trim().toLowerCase()
    if (!(CHAIN_SS_METHODS as readonly string[]).includes(method)) return `加密方式不支持：${method || '空'}（只收 AEAD 与 2022 系列）`
    if (!password) return '缺少密码'
    const keyErr = ss2022KeyError(method, password)
    if (keyErr) return keyErr
    settings.method = method
    settings.password = password
  } else {
    if (f.username) settings.username = f.username
    if (password) settings.password = password
    if (type === 'http' && f.tls) {
      settings.tls = true
      if (f.sni) settings.sni = f.sni
    }
  }
  return { name: name.trim() || `${server}:${port}`, type, settings }
}

/** 解析一条分享链接（ss / socks5 / socks / http / https）；n 是第几条（从 1 起，报错定位用） */
export function parseExternalLink(raw: string, n?: number): ChainExternalParsed {
  const scheme = /^([a-z0-9+.-]+):\/\//i.exec(raw)?.[1]?.toLowerCase() ?? ''
  const hp = hostPortOf(raw)
  const where = whereOf(n, scheme, scheme === 'ss' ? undefined : hp.host, hp.port)
  if (UNSUPPORTED.includes(scheme)) return { where, error: `入口节点暂不能拨 ${scheme} 出站，只支持 Shadowsocks、SOCKS5、HTTP(S)` }
  if (scheme === 'ss') return parseSS(raw, n)
  if (!['socks5', 'socks', 'http', 'https'].includes(scheme)) return { where: whereOf(n, ''), error: '认不出的链接' }
  let u: URL
  try {
    u = new URL(raw.replace(/^socks5?:/i, 'http:'))
  } catch {
    return { where, error: '链接格式不对' }
  }
  const at = whereOf(n, scheme, u.hostname, u.port || undefined)
  const type: ChainExternalType = scheme.startsWith('socks') ? 'socks' : 'http'
  const name = decodeURIComponent(u.hash.replace(/^#/, ''))
  const sni = u.searchParams.get('sni') ?? u.searchParams.get('peer') ?? ''
  const insecure = ['allowInsecure', 'insecure', 'skip-cert-verify'].some((k) => ['1', 'true'].includes((u.searchParams.get(k) ?? '').toLowerCase()))
  const got = build(name, type, {
    server: u.hostname,
    port: u.port || (scheme === 'https' ? 443 : scheme === 'http' ? 80 : 1080),
    username: decodeURIComponent(u.username),
    password: decodeURIComponent(u.password),
    tls: scheme === 'https',
    sni,
    insecure,
  })
  return typeof got === 'string' ? { where: at, error: got } : { where: at, item: got }
}

/** ss://BASE64(method:pass)@host:port#name（SIP002），或整段 BASE64(method:pass@host:port)#name */
function parseSS(raw: string, n?: number): ChainExternalParsed {
  // 地址在解开 BASE64 之后才知道；解开前报错只给序号和协议
  let where = whereOf(n, 'ss')
  const body = raw.slice(5)
  const hashAt = body.indexOf('#')
  const name = hashAt >= 0 ? decodeURIComponent(body.slice(hashAt + 1)) : ''
  let main = (hashAt >= 0 ? body.slice(0, hashAt) : body).split('?')[0]!.replace(/\/$/, '')
  if (/[?&]plugin=/.test(body)) return { where, error: '带 plugin 的 Shadowsocks 入口节点不支持' }
  if (/[?&](allowInsecure|insecure|skip-cert-verify)=(1|true)\b/i.test(body)) return { where, error: '不能跳过证书校验' }
  if (!main.includes('@')) {
    const dec = decodeBase64(main)
    if (!dec || !dec.includes('@')) return { where, error: 'ss 链接解不开' }
    main = dec
  }
  const at = main.lastIndexOf('@')
  let user = decodeURIComponent(main.slice(0, at))
  if (!user.includes(':')) user = decodeBase64(user) ?? ''
  const colon = user.indexOf(':')
  if (colon < 0) return { where, error: 'ss 链接里没有加密方式与密码' }
  const hostPort = main.slice(at + 1)
  const m = /^(\[[^\]]+\]|[^:]+):(\d+)$/.exec(hostPort)
  if (!m) return { where, error: 'ss 链接里的地址端口不对' }
  where = whereOf(n, 'ss', m[1], m[2])
  const got = build(name, 'shadowsocks', { server: m[1]!, port: m[2], method: user.slice(0, colon), password: user.slice(colon + 1) })
  return typeof got === 'string' ? { where, error: got } : { where, item: got }
}

/** 去掉 YAML 标量的引号 */
function scalar(v: string): string {
  const t = v.trim()
  if ((t.startsWith('"') && t.endsWith('"')) || (t.startsWith("'") && t.endsWith("'"))) return t.slice(1, -1)
  return t
}

/** 拆 Clash 行内写法 `{name: a, type: ss, ...}` 的键值（值里不含逗号与花括号） */
function flowMap(text: string): Record<string, string> {
  const out: Record<string, string> = {}
  const inner = text.trim().replace(/^\{/, '').replace(/\}$/, '')
  let depth = 0
  let quote = ''
  let cur = ''
  const parts: string[] = []
  for (const ch of inner) {
    if (quote) {
      if (ch === quote) quote = ''
    } else if (ch === '"' || ch === "'") quote = ch
    else if (ch === '{' || ch === '[') depth++
    else if (ch === '}' || ch === ']') depth--
    else if (ch === ',' && depth === 0) {
      parts.push(cur)
      cur = ''
      continue
    }
    cur += ch
  }
  if (cur.trim()) parts.push(cur)
  for (const p of parts) {
    const i = p.indexOf(':')
    if (i > 0) out[p.slice(0, i).trim()] = scalar(p.slice(i + 1))
  }
  return out
}

/** 从 Clash 配置里取 proxies 下的每一项（行内 `- {…}` 与缩进块两种写法）；不是 Clash 配置返回 null */
export function clashProxies(text: string): Record<string, string>[] | null {
  const lines = text.split(/\r?\n/)
  const start = lines.findIndex((l) => /^proxies:\s*$/.test(l))
  if (start < 0) return null
  const out: Record<string, string>[] = []
  let cur: Record<string, string> | null = null
  let itemIndent = -1
  for (const line of lines.slice(start + 1)) {
    if (!line.trim() || line.trim().startsWith('#')) continue
    if (/^\S/.test(line)) break // 下一个顶层键
    const dash = /^(\s*)-\s+(.*)$/.exec(line)
    if (dash && (itemIndent < 0 || dash[1]!.length === itemIndent)) {
      itemIndent = dash[1]!.length
      const rest = dash[2]!
      if (rest.trim().startsWith('{')) {
        out.push(flowMap(rest))
        cur = null
      } else {
        cur = {}
        out.push(cur)
        const i = rest.indexOf(':')
        if (i > 0) cur[rest.slice(0, i).trim()] = scalar(rest.slice(i + 1))
      }
      continue
    }
    const kv = /^\s+([\w-]+):\s*(.*)$/.exec(line)
    if (cur && kv && kv[2] !== '') cur[kv[1]!] = scalar(kv[2]!)
  }
  return out
}

/** 一项 Clash proxy 转成外部出站 */
export function fromClash(p: Record<string, string>, n?: number): ChainExternalParsed {
  const name = p.name ?? ''
  const type = (p.type ?? '').toLowerCase()
  const where = [whereOf(n, type, p.server, p.port), name.trim()].filter(Boolean).join(' · ')
  const yes = (v?: string) => v === 'true'
  if (type === 'ss') {
    if (p.plugin) return { where, error: '带 plugin 的 Shadowsocks 入口节点不支持' }
    const got = build(name, 'shadowsocks', { server: p.server ?? '', port: p.port, method: p.cipher, password: p.password, insecure: yes(p['skip-cert-verify']) })
    return typeof got === 'string' ? { where, error: got } : { where, item: got }
  }
  if (type === 'socks5' || type === 'http') {
    // 节点端的 SOCKS5 出站不支持套 TLS：带 tls: true 的逐条报错，不降级成明文 SOCKS5（否则凭据走明文）
    if (type === 'socks5' && yes(p.tls)) return { where, error: '入口节点不支持 SOCKS5 over TLS，不能按明文 SOCKS5 导入' }
    const tls = type === 'http' && yes(p.tls)
    const got = build(name, type === 'socks5' ? 'socks' : 'http', { server: p.server ?? '', port: p.port, username: p.username, password: p.password, tls, sni: p.sni, insecure: yes(p['skip-cert-verify']) })
    return typeof got === 'string' ? { where, error: got } : { where, item: got }
  }
  return { where, error: `入口节点暂不能拨 ${type || '未知'} 出站，只支持 Shadowsocks、SOCKS5、HTTP(S)` }
}

/** 解析粘贴的整段文本：Clash 配置取 proxies，否则按行当分享链接（整段 BASE64 订阅先解开） */
export function parseExternalText(text: string): ChainExternalParsed[] {
  const proxies = clashProxies(text)
  if (proxies) return proxies.map((p, i) => fromClash(p, i + 1))
  let body = text.trim()
  if (body && !body.includes('://')) body = decodeBase64(body.replace(/\s+/g, '')) ?? body
  return body
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter(Boolean)
    .map((l, i) => parseExternalLink(l, i + 1))
}
