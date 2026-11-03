import { z } from 'zod'

// 域名分工：官网域名（站点设置里的主域名）、订阅域名（订阅下发里的分组）、通信域名（节点连面板）。
// 这里只管通信域名的读写，另两类只读显示、去各自的页面改。

export const domainsSchema = z.object({
  node: z.object({
    /** 当前生效的通信域名（不带末尾 /） */
    url: z.string(),
    /** 后台存的；空 = 在用安装时的地址 */
    stored: z.string(),
    /** 安装时的地址（配置的 public_base_url） */
    fallback: z.string(),
  }),
})

/** 订阅域名接口里这里用到的部分：各组的域名基址 */
export const subscriptionHostsSchema = z.object({
  groups: z.array(z.object({ domains: z.array(z.object({ base_url: z.string() })) })),
})

/** 取地址里的主机名（小写、去协议与端口）；取不出来为空 */
export function hostOf(url: string): string {
  const v = url.trim().replace(/^[a-z]+:\/\//i, '')
  const end = v.search(/[/?#]/)
  const hostPort = end < 0 ? v : v.slice(0, end)
  return hostPort.replace(/:\d+$/, '').replace(/\.$/, '').toLowerCase()
}

/** 订阅域名：各组域名去重后的主机名，按出现顺序；没有登记返回空数组（订阅链接用官网域名） */
export function subscriptionHosts(groups: z.infer<typeof subscriptionHostsSchema>['groups']): string[] {
  const out: string[] = []
  for (const g of groups) {
    for (const d of g.domains) {
      const h = hostOf(d.base_url)
      if (h && !out.includes(h)) out.push(h)
    }
  }
  return out
}

export interface DomainRoles {
  site: string
  subscription: string[]
  node: string
  /** 三类是不是同一个域名：是的话分工没有区别 */
  same: boolean
}

/** 三类域名的汇总；subscription 为空时订阅沿用官网域名 */
export function domainRoles(siteUrl: string, subHosts: readonly string[], nodeUrl: string): DomainRoles {
  const site = hostOf(siteUrl)
  const node = hostOf(nodeUrl)
  const subscription = subHosts.length > 0 ? [...subHosts] : site ? [site] : []
  const same = subscription.every((h) => h === site) && node === site
  return { site, subscription, node, same }
}

/** 通信域名输入的本地校验，口径同后端（只收 https 的 scheme://host[:port]，开发环境后端也收 http）；空串合法（恢复安装时的地址） */
export function nodeUrlProblem(raw: string): string | undefined {
  const v = raw.trim()
  if (v === '') return undefined
  if (v.length > 200 || /[\s?#]/.test(v)) return '请填写完整的地址，如 https://node.example.com，不带路径和查询串'
  let u: URL
  try {
    u = new URL(v)
  } catch {
    return '请填写完整的地址，如 https://node.example.com，不带路径和查询串'
  }
  if (u.protocol !== 'https:' && u.protocol !== 'http:') return '请填写完整的地址，如 https://node.example.com，不带路径和查询串'
  if (u.username || u.password || (u.pathname !== '/' && u.pathname !== '')) return '请填写完整的地址，如 https://node.example.com，不带路径和查询串'
  return undefined
}
