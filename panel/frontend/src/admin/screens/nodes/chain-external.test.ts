import { describe, expect, it } from 'vitest'
import { clashProxies, externalSummary, parseExternalLink, parseExternalText } from './chain-external'

const b64 = (s: string) => btoa(s).replace(/=+$/, '')

describe('chain external import', () => {
  it('parses SIP002 and legacy ss links', () => {
    const key = btoa('0123456789abcdef')
    const sip = parseExternalLink(`ss://${b64(`2022-blake3-aes-128-gcm:${key}`)}@a.example:8388#%E9%A6%99%E6%B8%AF`)
    expect(sip.item).toEqual({ name: '香港', type: 'shadowsocks', settings: { server: 'a.example', server_port: 8388, method: '2022-blake3-aes-128-gcm', password: key } })
    expect(parseExternalLink(`ss://${b64('2022-blake3-aes-128-gcm:k1')}@a.example:1`).error).toMatch('2022 密钥')
    expect(parseExternalLink(`ss://${b64(`2022-blake3-chacha20-poly1305:${key}:${key}`)}@a.example:1`).error).toMatch('多段')
    expect(parseExternalLink(`ss://${b64('2022-blake3-chacha8-poly1305:pw')}@a.example:1`).error).toMatch('加密方式')
    expect(parseExternalLink(`ss://${b64('aes-128-gcm: pw ')}@a.example:1`).error).toMatch('空白')
    expect(parseExternalLink(`ss://${b64('aes-128-gcm:   ')}@a.example:1`).error).toMatch('缺少密码')
    const plain = parseExternalLink('ss://aes-256-gcm:p%40ss@[2001:db8::1]:443#v6')
    expect(plain.item?.settings).toEqual({ server: '2001:db8::1', server_port: 443, method: 'aes-256-gcm', password: 'p@ss' })
    const legacy = parseExternalLink(`ss://${b64('chacha20-ietf-poly1305:pw@192.0.2.1:8000')}#old`)
    expect(legacy.item?.settings.server_port).toBe(8000)
    expect(parseExternalLink(`ss://${b64('rc4-md5:pw')}@a.example:1`).error).toMatch('加密方式')
    expect(parseExternalLink(`ss://${b64('aes-128-gcm:pw')}@a.example:1/?plugin=obfs-local`).error).toMatch('plugin')
  })

  it('parses socks5 and http(s) links and reports unsupported protocols', () => {
    expect(parseExternalLink('socks5://u:p@b.example:1080#jp').item).toEqual({ name: 'jp', type: 'socks', settings: { server: 'b.example', server_port: 1080, username: 'u', password: 'p' } })
    expect(parseExternalLink('https://c.example?sni=d.example#tls').item?.settings).toEqual({ server: 'c.example', server_port: 443, tls: true, sni: 'd.example' })
    expect(parseExternalLink('http://e.example:8080').item?.name).toBe('e.example:8080')
    expect(parseExternalLink('vless://uuid@f.example:443').error).toMatch('暂不能拨 vless')
    expect(parseExternalLink('socks5://g.example:0').error).toMatch('端口')
    for (const q of ['allowInsecure=1', 'insecure=true', 'skip-cert-verify=true']) {
      expect(parseExternalLink(`https://c.example?${q}`).error).toMatch('证书校验')
    }
    for (const host of ['127.0.0.1', '10.1.2.3', '192.168.1.1', '[::1]', 'localhost', 'x.localhost']) {
      expect(parseExternalLink(`socks5://${host}:1080`).error).toMatch('内网')
    }
  })

  it('reads Clash proxies in block and flow style', () => {
    const yaml = [
      'port: 7890',
      'proxies:',
      '  - {name: "香港 01", type: ss, server: h.example, port: 8388, cipher: aes-128-gcm, password: "a,b"}',
      '  - name: 日本',
      '    type: socks5',
      '    server: j.example',
      '    port: 1080',
      '  - {name: 跳过校验, type: http, server: m.example, port: 443, tls: true, skip-cert-verify: true}',
      '  - name: 台湾',
      '    type: vmess',
      '    server: t.example',
      '    port: 443',
      'proxy-groups:',
      '  - name: x',
    ].join('\n')
    expect(clashProxies(yaml)).toHaveLength(4)
    const got = parseExternalText(yaml)
    expect(got[0]!.item?.settings).toEqual({ server: 'h.example', server_port: 8388, method: 'aes-128-gcm', password: 'a,b' })
    expect(got[1]!.item).toEqual({ name: '日本', type: 'socks', settings: { server: 'j.example', server_port: 1080 } })
    expect(got[2]!.error).toMatch('证书校验')
    expect(got[3]!.error).toMatch('暂不能拨 vmess')
  })

  it('rejects SOCKS5 over TLS from Clash instead of downgrading it', () => {
    const yaml = ['proxies:', '  - {name: 加密socks, type: socks5, server: s.example, port: 1080, username: alice, password: s3cret, tls: true}'].join('\n')
    const [got] = parseExternalText(yaml)
    expect(got!.item).toBeUndefined()
    expect(got!.error).toMatch('SOCKS5 over TLS')
    expect(got!.where).toBe('第 1 条 · socks5 · s.example:1080 · 加密socks')
  })

  it('never echoes credentials or the raw link in error locations', () => {
    const lines = [
      'socks5://alice:s3cret@10.0.0.1:1080#a',
      'https://bob:t0ken@c.example?allowInsecure=1',
      `ss://${b64('aes-128-gcm:s3cret')}@192.168.0.1:8388`,
      `ss://${b64('aes-128-gcm:s3cret@nope')}`,
      'vless://uuid-s3cret@f.example:443?security=reality',
      'socks5://al@ice:s3c@ret@10.0.0.2:1080',
      'weird://alice:s3cret@h.example',
    ]
    const got = parseExternalText(lines.join('\n'))
    expect(got.map((p) => p.where)).toEqual([
      '第 1 条 · socks5 · 10.0.0.1:1080',
      '第 2 条 · https · c.example',
      '第 3 条 · ss · 192.168.0.1:8388',
      '第 4 条 · ss',
      '第 5 条 · vless · f.example:443',
      '第 6 条 · socks5 · 10.0.0.2:1080',
      '第 7 条 · 未知协议',
    ])
    for (const p of got) {
      expect(p.error).toBeTruthy()
      expect(JSON.stringify(p)).not.toMatch(/alice|bob|s3c|t0ken|uuid|ice:|ret@/)
    }
  })

  it('decodes a base64 subscription body and summarises a member', () => {
    const body = btoa(['socks5://k.example:1080#a', 'http://l.example:3128#b'].join('\n'))
    expect(parseExternalText(body).map((p) => p.item?.name)).toEqual(['a', 'b'])
    expect(externalSummary({ type: 'http', settings: { server: 'l.example', server_port: 443, tls: true } })).toBe('HTTPS · l.example:443')
    expect(externalSummary({ type: 'shadowsocks', settings: { server: '2001:db8::1', server_port: 1 } })).toBe('Shadowsocks · [2001:db8::1]:1')
  })
})
