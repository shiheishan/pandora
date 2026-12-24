// ---------------------------------------------------------------------------
// 懒加载的页面块在发版后可能已被新哈希替换（旧标签页里点进一个没加载过的模块），
// React.lazy 会缓存这次失败，重置边界无济于事，只能整页刷新拿新入口。
// 页面块带样式分包时，vite 先预加载样式，样式取不到就先抛「Unable to preload CSS for …」，轮不到脚本那几句。
// ---------------------------------------------------------------------------
export function isChunkLoadError(error: unknown): boolean {
  if (!(error instanceof Error)) return false
  return /dynamically imported module|Importing a module script failed|error loading dynamically imported module|Unable to preload CSS/i.test(
    error.message,
  )
}
