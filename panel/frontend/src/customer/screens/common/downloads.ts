import { useQuery } from '@tanstack/react-query'
import { z } from 'zod'
import { useApi } from '../../../shell/runtime'
import { usableDownloads } from './apps'

// ---------------------------------------------------------------------------
// GET v1/client-downloads（匿名，Go settings/handler 的 clientDownloads）：后台「客户端下载」填的各系统 App 官方下载页。
// 后端读出时已按写入规则过滤；这里再挡一道（apps.ts 的 usableDownloads，订阅导入页读服务端下发的同一份数据也用它）。
// 读不到（出错、没配）就当后台没填，各页面照 apps.ts 的 appDownload 回落官方地址。取数的钩子是下面的 useClientDownloads（放在这里而不是 customer/queries.ts：那里在首屏入口里，会把 clients.ts 一起拉进首屏）。
// ---------------------------------------------------------------------------
export const downloadsSchema = z.object({
  apps: z.array(z.object({ platform: z.string(), name: z.string(), url: z.string() })),
})

/** 只在「添加到 App」里取，读不到就是没有下载入口，不挡「添加到 App」，所以不重试 */
export function useClientDownloads() {
  const api = useApi()
  return useQuery({
    queryKey: ['customer', 'client-downloads'],
    queryFn: ({ signal }) => api.get('v1/client-downloads', downloadsSchema, { auth: false, signal }),
    select: (d) => usableDownloads(d.apps),
    staleTime: 5 * 60_000,
    retry: false,
  })
}
