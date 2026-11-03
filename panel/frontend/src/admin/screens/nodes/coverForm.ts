import { z } from 'zod'

// ---------------------------------------------------------------------------
// 订阅伪装域名：入口 IPv4 → 订阅里替它出面的域名（node_cover_hosts，迁移 00084）。
// 校验与 Go 的 service/covers.go、库里 CHECK 同一口径：地址只收 IPv4，域名是小写点分域名（至少两段）。
// ---------------------------------------------------------------------------

export const coverHostSchema = z.object({
  address: z.string(),
  cover_host: z.string(),
  created_at: z.string(),
  updated_at: z.string(),
})
export type CoverHost = z.output<typeof coverHostSchema>

export const coverHostListSchema = z.array(coverHostSchema)

/** DELETE 的响应 */
export const coverHostDeletedSchema = z.object({ deleted: z.boolean() })

const OCTET = '(25[0-5]|2[0-4]\\d|1\\d\\d|[1-9]?\\d)'
const IPV4_RE = new RegExp(`^(${OCTET}\\.){3}${OCTET}$`)
const LABEL = '[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?'
const COVER_RE = new RegExp(`^${LABEL}(\\.${LABEL})+$`)

export const ADDRESS_MSG = '入口地址要写 IPv4 地址'
export const COVER_MSG = '伪装域名要写成 a.example.com 这样的域名'

/** 提交前的本地校验：通过时给规范化后的地址与域名（去空白、域名转小写） */
export function checkCoverForm(
  address: string,
  coverHost: string,
): { ok: true; address: string; coverHost: string } | { ok: false; errors: { address?: string; cover_host?: string } } {
  const a = address.trim()
  const h = coverHost.trim().toLowerCase()
  const errors: { address?: string; cover_host?: string } = {}
  if (!IPV4_RE.test(a)) errors.address = ADDRESS_MSG
  if (h.length > 253 || !COVER_RE.test(h)) errors.cover_host = COVER_MSG
  if (errors.address || errors.cover_host) return { ok: false, errors }
  return { ok: true, address: a, coverHost: h }
}

/** 这个地址已经有伪装域名时，保存等于改写：提示文案里说明 */
export function existingCover(list: readonly CoverHost[], address: string): CoverHost | undefined {
  const a = address.trim()
  return list.find((c) => c.address === a)
}
