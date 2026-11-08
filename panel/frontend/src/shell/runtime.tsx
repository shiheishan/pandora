import { QueryClientProvider, type QueryClient } from '@tanstack/react-query'
import { createContext, useContext, useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from 'react'
import { createApiClient, isApiError, noContent, type ApiClient } from '../core/api'
import { takeBootRefresh } from '../core/boot-refresh'
import { createQueryClient, createRealtimeInvalidator } from '../core/query'
import { openEventStream, type SseEvent } from '../core/sse'
import { createTokenStore, type AppName, type TokenStore } from '../core/token'
import { ToastProvider } from '../ui/Toast'
import { createInterceptionController, type InterceptionController } from './interception'
import { createChallengeController, type ChallengeController } from './challenge'
import { createSessionTracker, type SessionState, type SessionTracker } from './session'

// ---------------------------------------------------------------------------
// 每个入口一份运行时：两个网关的令牌互不通用，后台还要注入 reauth 对话框，
// 所以 core 不持有单例，由入口在 main.tsx 里建好传进来。
// 访问令牌只在内存；刷新页面后由 session.ts 凭 HttpOnly refresh cookie 恢复。
// 令牌被清空（退出、任一请求 401、其它标签页退出）时一并清掉查询缓存，
// 下一个登录的人看不到上一个人的数据；跨标签页退出由 TokenStore 广播。
// ---------------------------------------------------------------------------
export interface AppRuntime {
  app: AppName
  tokens: TokenStore
  api: ApiClient
  queryClient: QueryClient
  session: SessionTracker
  /** 边缘防护拦截（Cloudflare 质询 / WAF / nginx 限速）的状态：入口挂 InterceptedDialog 订阅它 */
  interception: InterceptionController
  /** 防御中心要求先过人机验证的状态：入口挂 ChallengeDialog 订阅它 */
  challenge: ChallengeController
}

export function createAppRuntime(
  app: AppName,
  options: { requestReauth?: () => Promise<boolean>; restoreSession?: boolean } = {},
): AppRuntime {
  const tokens = createTokenStore(app)
  const queryClient = createQueryClient()
  const refreshLockName = app === 'portal' ? 'pandora-portal-refresh' : 'pandora-admin-refresh'
  const interception = createInterceptionController()
  const challenge = createChallengeController()
  const api = createApiClient({
    tokens,
    requestReauth: options.requestReauth,
    requestChallenge: () => challenge.request(),
    refreshLockName,
    // 首帧前 theme-boot.js 已发出的 refresh：开机恢复登录直接用它的响应
    bootRefresh: takeBootRefresh,
    // 被边缘防护拦下的响应：让入口挂的弹窗提示「刷新页面完成验证」
    onIntercepted: (error) => interception.report(error),
  })
  // 先挂清缓存，再建会话状态：令牌被清时缓存先清掉，界面再跟着换页
  tokens.subscribe(() => {
    if (tokens.get() === null) queryClient.clear()
  })
  const session = createSessionTracker({ tokens, refresh: () => api.refreshSession(), restore: options.restoreSession })
  return { app, tokens, api, queryClient, session, interception, challenge }
}

const RuntimeContext = createContext<AppRuntime | null>(null)

export function RuntimeProvider({ runtime, children }: { runtime: AppRuntime; children: ReactNode }) {
  return (
    <RuntimeContext.Provider value={runtime}>
      <QueryClientProvider client={runtime.queryClient}>
        <ToastProvider>{children}</ToastProvider>
      </QueryClientProvider>
    </RuntimeContext.Provider>
  )
}

export function useRuntime(): AppRuntime {
  const runtime = useContext(RuntimeContext)
  if (!runtime) throw new Error('useRuntime must be used inside <RuntimeProvider>')
  return runtime
}

export const useApi = (): ApiClient => useRuntime().api

/** 登录状态（unknown / signed-in / signed-out / unavailable），见 session.ts。 */
export function useSession(): SessionState {
  const { session } = useRuntime()
  return useSyncExternalStore(session.subscribe, session.get, () => 'unknown')
}

export type { SessionState } from './session'

/** 退出：先凭 refresh cookie 请求后端吊销当前会话（失败也不拦），再清本地令牌。
 *  不带 Bearer：access 过期时也能登出，不会先触发一轮刷新。
 *  清令牌时 TokenStore 会通知其它标签页一起退出。 */
export async function signOut(runtime: AppRuntime): Promise<void> {
  try {
    await runtime.api.post('v1/auth/logout', noContent, { auth: false, withCookies: true })
  } catch {
    // 会话已失效或网络断开：本地照样退出
  }
  runtime.tokens.clear()
}

// ---------------------------------------------------------------------------
// 实时事件：登录后连 GET v1/events，事件交给失效器按 meta.topics 刷新查询，
// 同时转给调用方（后台顶栏的「实时事件」胶囊要列出来）。
// unavailable = 4xx 停止，胶囊隐藏。
// ---------------------------------------------------------------------------
type RealtimeStatus = 'off' | 'connecting' | 'open' | 'reconnecting' | 'unavailable'

export function useRealtime(enabled: boolean, onEvent?: (event: SseEvent) => void): RealtimeStatus {
  const { api, queryClient } = useRuntime()
  const [status, setStatus] = useState<RealtimeStatus>('connecting')
  const listener = useRef(onEvent)
  useEffect(() => {
    listener.current = onEvent
  })

  useEffect(() => {
    if (!enabled) return
    const invalidator = createRealtimeInvalidator(queryClient)
    let opened = false
    let close: (() => void) | null = null
    // 页面隐藏时断开，可见时重连并全部重拉：与查询轮询在后台标签页暂停的口径一致，
    // 否则后台标签页靠事件流到点重连不断续上会话，后台的「空闲过期」永远不触发。
    const start = () => {
      if (close) return
      close = openEventStream({
        connect: async (signal) => {
          setStatus(opened ? 'reconnecting' : 'connecting')
          return api.openStream('v1/events', signal)
        },
        onOpen: ({ reconnected }) => {
          if (reconnected || opened) invalidator.onReconnect()
          opened = true
          setStatus('open')
        },
        onEvent: (event) => {
          invalidator.onEvent(event.event)
          listener.current?.(event)
        },
        onStop: (error) => setStatus(isApiError(error) && error.status !== 401 ? 'unavailable' : 'off'),
      })
    }
    const pause = () => {
      close?.()
      close = null
    }
    // 4xx 停下的流（onStop）不因切回页面重开：close 仍非空，start 直接返回
    const onVisibility = () => (document.visibilityState === 'hidden' ? pause() : start())
    if (document.visibilityState !== 'hidden') start()
    document.addEventListener('visibilitychange', onVisibility)
    return () => {
      document.removeEventListener('visibilitychange', onVisibility)
      pause()
      invalidator.dispose()
      setStatus('off')
    }
  }, [enabled, api, queryClient])

  return enabled ? status : 'off'
}
