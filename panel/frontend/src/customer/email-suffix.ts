// 注册邮箱的后缀提示：后台开了后缀白名单时，边输边补全、输完说支不支持。最终裁判是后端 checkEmailPolicy
// （panel/internal/module/identity/service/signup_policy.go）：取最后一个 @ 之后的域名，不分大小写整段相等。

/** 一次最多给几条补全：多了等于又把名单全列出来 */
const MAX_SUGGESTIONS = 5

/** 拆成 @ 前后两段；没有 @、或 @ 前面是空的，返回 null */
function split(email: string): { local: string; domain: string } | null {
  const text = email.trim()
  const at = text.lastIndexOf('@')
  return at < 1 ? null : { local: text.slice(0, at), domain: text.slice(at + 1).toLowerCase() }
}

/** 输入 @ 之后的补全：以已输入的部分开头的可用后缀，拼成整个地址。已经是可用后缀时不再给 */
export function suggestEmails(email: string, suffixes: readonly string[]): string[] {
  const parts = split(email)
  if (!parts) return []
  const known = suffixes.map((s) => s.toLowerCase())
  if (known.includes(parts.domain)) return []
  return known
    .filter((s) => s.startsWith(parts.domain))
    .slice(0, MAX_SUGGESTIONS)
    .map((s) => `${parts.local}@${s}`)
}

/**
 * 这个邮箱能不能注册。ok 与 unsupported 之外是 unknown：没设白名单、还没输到域名、或还可能输成某个可用后缀。
 * done：用户已离开输入框，不再等他往下输，没输全的域名也算不支持。
 */
export function emailSupport(email: string, suffixes: readonly string[], done = false): { state: 'unknown' | 'ok' } | { state: 'unsupported'; domain: string } {
  const parts = split(email)
  if (suffixes.length === 0 || !parts?.domain) return { state: 'unknown' }
  const known = suffixes.map((s) => s.toLowerCase())
  if (known.includes(parts.domain)) return { state: 'ok' }
  const typing = !done && (!/\.[^.]{2,}$/.test(parts.domain) || known.some((s) => s.startsWith(parts.domain)))
  return typing ? { state: 'unknown' } : { state: 'unsupported', domain: parts.domain }
}
