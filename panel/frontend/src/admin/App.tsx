import { lazy, Suspense } from 'react'
import { RuntimeProvider, useSession, type AppRuntime } from '../shell/runtime'
import { SessionPending } from '../shell/SessionGate'
import { LoginPage } from './LoginPage'
import { ShellLoader } from './ShellLoader'

// 两个常驻弹窗平时不出现，懒加载（同用户端 App.tsx）：它们带着 Modal、按钮与挑战表单，不进后台入口块
const LazyInterceptedDialog = lazy(() => import('../shell/InterceptedDialog').then(({ InterceptedDialog: Component }) => ({ default: Component })))
const LazyChallengeDialog = lazy(() => import('../shell/ChallengeDialog').then(({ ChallengeDialog: Component }) => ({ default: Component })))

export function App({ runtime }: { runtime: AppRuntime }) {
  return (
    <RuntimeProvider runtime={runtime}>
      <Root />
      <Suspense fallback={null}>
        <LazyInterceptedDialog controller={runtime.interception} />
        <LazyChallengeDialog controller={runtime.challenge} />
      </Suspense>
    </RuntimeProvider>
  )
}

function Root() {
  const session = useSession()
  if (session === 'signed-in') return <ShellLoader />
  if (session === 'signed-out') return <LoginPage />
  return <SessionPending state={session} />
}
