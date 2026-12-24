import { BootSkeleton } from './BootSkeleton'
import { useRuntime } from './runtime'
import css from './ShellLoader.module.css'

/** 登录状态还没定下来时两边入口共用的占位：恢复中画外框剪影（与首帧、外框加载是同一份，不跳），暂时连不上给一句话和重试。 */
export function SessionPending({ state }: { state: 'unknown' | 'unavailable' }) {
  const { session } = useRuntime()

  if (state === 'unknown') return <BootSkeleton label="正在恢复登录" />

  return (
    <div className={css.page} role="alert">
      <div className={css.message}>暂时连不上服务器，还没确认你的登录状态</div>
      <button type="button" className={css.reload} onClick={() => session.retry()}>
        重试
      </button>
    </div>
  )
}
