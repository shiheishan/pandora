import { useCallback, useEffect, useRef } from 'react'
import { isApiError } from '../../../core/api-error'
import { useToast } from '../../../ui'
import { useInvalidateNodes } from './queries'
import type { NodeRow } from './schemas'

/** 你改到一半、同一项被别人存过时的提示：先拦一次，再点保存才盖掉 */
export const MOVED_HINT = '你改的这一项刚被别人改过。再点保存会用你的盖掉，点放弃能看到最新的'

/** 带着当前行版本写一次节点，写完等缓存刷新；write 收到该带的 row_version，回新的 */
export type NodeWriter = (write: (rowVersion: number) => Promise<{ row_version: number }>) => Promise<void>

/**
 * 设置页一次保存可能连写几个接口，每个都让节点的 row_version 加一：
 * 后一个接着用前一个返回的版本，不等页面重画，否则第二个必撞 409。
 * 真被别人改过时刷新到最新并提示，填的内容留着，再点保存就用新版本
 */
export function useNodeWriter(node: Pick<NodeRow, 'row_version'>): NodeWriter {
  const toast = useToast()
  const invalidate = useInvalidateNodes()
  const version = useRef(node.row_version)
  useEffect(() => {
    version.current = Math.max(version.current, node.row_version)
  }, [node.row_version])
  return useCallback(
    async (write) => {
      try {
        version.current = (await write(version.current)).row_version
      } catch (e) {
        if (isApiError(e, 'conflict') && e.fields.row_version) {
          toast('节点刚被别人改过，已刷新；你填的还在，确认后再保存', 'danger')
          await invalidate()
        }
        throw e
      }
      await invalidate()
    },
    [toast, invalidate],
  )
}

/**
 * 行版本只拦得住「页面还不知道」的改动：页面刷新到新版本后，旧稿会带着新版本号存成功，把别人刚存的静默盖掉。
 * 所以记住开始改之前的值；返回的函数在保存前调用，latest 是服务端现在的值，同一项两边都动过就回 true，只拦一次
 */
export function useOverwriteGuard<F extends object>(saved: F, form: F, dirty: boolean): (latest: F) => boolean {
  const base = useRef(saved)
  useEffect(() => {
    if (!dirty) base.current = saved
  })
  return (latest) => {
    const moved = (Object.keys(form) as (keyof F)[]).some((k) => form[k] !== base.current[k] && latest[k] !== base.current[k] && latest[k] !== form[k])
    base.current = latest
    return moved
  }
}
