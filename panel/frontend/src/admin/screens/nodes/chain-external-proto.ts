/**
 * 外部落地导入的公共件，以及要入口节点端支持多协议出站（outbound_proto_v1）的协议：
 * vless / vmess / trojan 的分享链接与 Clash 写法，转成后端 chain_external_proto.go 收的平铺 settings。
 * 只收裸 TCP 承载：ws / grpc / h2 / httpupgrade 等传输逐条报出来，不悄悄按裸 TCP 存；不收跳过证书校验。
 */

export type ChainExternalType = 'shadowsocks' | 'socks' | 'http' | 'vless' | 'vmess' | 'trojan'

export type ChainExternalSettings = Record<string, string | number | boolean | string[]>

export interface ChainExternalItem {
  /** 订阅里的线路名（成员名） */
  name: string
  type: ChainExternalType
  settings: ChainExternalSettings
}

export const short = (s: string) => (s.length > 48 ? `${s.slice(0, 48)}…` : s)

export function decodeBase64(s: string): string | null {
  try {
    const norm = s.replace(/-/g, '+').replace(/_/g, '/')
    const bin = atob(norm + '='.repeat((4 - (norm.length % 4)) % 4))
    return new TextDecoder().decode(Uint8Array.from(bin, (c) => c.charCodeAt(0)))
  } catch {
    return null
  }
}

export function portOf(raw: unknown): number | null {
  const n = typeof raw === 'number' ? raw : Number(String(raw ?? '').trim())
  return Number.isInteger(n) && n >= 1 && n <= 65535 ? n : null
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

/** 地址与端口的公共检查，返回 settings 起头或错误文字 */
export function endpoint(rawServer: string, rawPort: unknown): ChainExternalSettings | string {
  const server = rawServer.trim().replace(/^\[|\]$/g, '')
  const port = portOf(rawPort)
  if (!server || /[\s/\\?#@]/.test(server)) return '地址不对'
  if (privateHost(server)) return '地址不能是本机、内网或保留地址'
  if (port === null) return '端口要在 1 到 65535 之间'
  return { server, server_port: port }
}

/** 口令：首尾有空白报错（节点端会去掉首尾空白，与存的不一致），全是空白当没填 */
export function secretOf(raw?: string): { value: string } | string {
  if (!raw?.trim()) return { value: '' }
  return raw.trim() === raw ? { value: raw } : '密码首尾不能有空白'
}

/** 需要入口节点端支持多协议出站的协议（分享链接的 scheme） */
export const PROTO_SCHEMES = ['vless', 'vmess', 'trojan']

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

/** 各协议导入时统一的字段（取自分享链接参数或 Clash 键） */
interface ProtoFields {
  server: string
  port: unknown
  uuid?: string
  password?: string
  /** 传输方式：空或 tcp 才收 */
  network?: string
  /** none / tls / reality；trojan 自带 TLS */
  security?: string
  sni?: string
  alpn?: string
  insecure?: boolean
  fingerprint?: string
  publicKey?: string
  shortId?: string
  flow?: string
  cipher?: string
  alterId?: string
}

/** alpn 收「h2,http/1.1」或「[h2, http/1.1]」 */
function alpnList(v?: string): string[] {
  return (v ?? '')
    .replace(/^\[|\]$/g, '')
    .split(',')
    .map((s) => s.trim().replace(/^["']|["']$/g, ''))
    .filter(Boolean)
}

/** 按协议拼成后端收的平铺 settings；不合法返回错误文字 */
export function buildProto(name: string, type: ChainExternalType, f: ProtoFields): ChainExternalItem | string {
  const base = endpoint(f.server, f.port)
  if (typeof base === 'string') return base
  const st: ChainExternalSettings = base
  const network = (f.network ?? '').toLowerCase()
  if (network && network !== 'tcp') return `传输方式 ${network} 暂不支持，只能用裸 TCP`
  if (f.insecure) return '不能跳过证书校验'
  const security = (f.security ?? '').toLowerCase()
  const reality = security === 'reality' || !!f.publicKey
  if (reality && !['vless', 'trojan'].includes(type)) return `${type} 不支持 REALITY`
  if (type === 'vless' || type === 'vmess') {
    if (!UUID_RE.test(f.uuid ?? '')) return 'uuid 格式不对'
    st.uuid = f.uuid!.toLowerCase()
  }
  if (type === 'trojan') {
    const pw = secretOf(f.password)
    if (typeof pw === 'string') return pw
    if (!pw.value) return '缺少密码'
    st.password = pw.value
  }
  const tls = !reality && (type === 'trojan' || security === 'tls')
  if (type === 'vless' || type === 'vmess') {
    if (tls) st.tls = true
    else if (!reality && security && security !== 'none') return `安全层 ${security} 不支持`
  }
  if (tls || reality) {
    if (f.sni) st.sni = f.sni
    const alpn = alpnList(f.alpn)
    if (alpn.length) st.alpn = alpn
    if (f.fingerprint) st.fingerprint = f.fingerprint.toLowerCase()
  }
  if (reality) {
    if (!f.publicKey) return 'REALITY 缺少公钥（pbk）'
    if (!f.sni) return 'REALITY 缺少 sni'
    st.reality_public_key = f.publicKey
    if (f.shortId) st.reality_short_id = f.shortId
  }
  if (type === 'vless' && f.flow) {
    if (f.flow !== 'xtls-rprx-vision') return `flow ${f.flow} 不支持（只收 xtls-rprx-vision）`
    st.flow = f.flow
  }
  if (type === 'vmess') {
    if (f.alterId && f.alterId !== '0') return 'VMess alterId 只支持 0（AEAD）'
    const cipher = (f.cipher ?? '').toLowerCase()
    if (cipher && cipher !== 'auto') st.security = cipher
  }
  return { name: name.trim() || `${String(st.server)}:${String(st.server_port)}`, type, settings: st }
}

const truthy = (v: string | null | undefined) => ['1', 'true'].includes((v ?? '').toLowerCase())

/** vmess://BASE64(JSON)（v2rayN 写法） */
function vmessLink(raw: string): ChainExternalItem | string {
  const dec = decodeBase64(raw.slice(8).split('#')[0]!.trim())
  let j: Record<string, unknown>
  try {
    j = JSON.parse(dec ?? '') as Record<string, unknown>
  } catch {
    return 'vmess 链接解不开'
  }
  const s = (k: string) => (j[k] === undefined || j[k] === null ? '' : String(j[k]))
  if (s('type') && s('type') !== 'none') return `伪装类型 ${s('type')} 暂不支持`
  return buildProto(s('ps'), 'vmess', {
    server: s('add'),
    port: s('port'),
    uuid: s('id'),
    alterId: s('aid'),
    cipher: s('scy'),
    network: s('net'),
    security: s('tls'),
    sni: s('sni') || s('host'),
    alpn: s('alpn'),
    fingerprint: s('fp'),
    insecure: truthy(s('allowInsecure')),
  })
}

/** 解析一条要多协议出站的分享链接；scheme 已由调用方认出 */
export function parseProtoLink(raw: string, scheme: string): ChainExternalItem | string {
  if (scheme === 'vmess') return vmessLink(raw)
  let u: URL
  try {
    u = new URL(raw.replace(/^[a-z0-9+.-]+:/i, 'http:'))
  } catch {
    return '链接格式不对'
  }
  const q = (k: string) => u.searchParams.get(k) ?? ''
  const name = decodeURIComponent(u.hash.replace(/^#/, ''))
  const user = decodeURIComponent(u.username)
  const common = {
    server: u.hostname,
    port: u.port || 443,
    sni: q('sni') || q('peer'),
    alpn: q('alpn'),
    insecure: ['allowInsecure', 'insecure', 'allow_insecure', 'skip-cert-verify'].some((k) => truthy(q(k))),
    fingerprint: q('fp'),
    network: q('type'),
    security: q('security'),
    publicKey: q('pbk'),
    shortId: q('sid'),
  }
  if (q('headerType') && q('headerType') !== 'none') return `伪装类型 ${q('headerType')} 暂不支持`
  if (scheme === 'vless') return buildProto(name, 'vless', { ...common, uuid: user, flow: q('flow') })
  if (scheme === 'trojan') return buildProto(name, 'trojan', { ...common, password: user })
  return '认不出的链接'
}

/** 一项 Clash proxy（已拆成扁平键值）转成多协议外部出站；不是这几种返回 null */
export function protoFromClash(p: Record<string, string>, nested: (text: string) => Record<string, string>): ChainExternalItem | string | null {
  const type = (p.type ?? '').toLowerCase()
  if (type !== 'vless' && type !== 'vmess' && type !== 'trojan') return null
  const ro = p['reality-opts']?.trim().startsWith('{') ? nested(p['reality-opts']) : {}
  const publicKey = p['public-key'] ?? ro['public-key']
  return buildProto(p.name ?? '', type, {
    server: p.server ?? '',
    port: p.port,
    uuid: p.uuid,
    password: p.password,
    network: p.network,
    security: publicKey ? 'reality' : p.tls === 'true' ? 'tls' : '',
    sni: p.servername ?? p.sni,
    alpn: p.alpn,
    insecure: p['skip-cert-verify'] === 'true',
    fingerprint: p['client-fingerprint'],
    publicKey,
    shortId: p['short-id'] ?? ro['short-id'],
    flow: p.flow,
    cipher: p.cipher,
    alterId: p.alterId,
  })
}
