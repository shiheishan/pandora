// 「弹过了」记在本机：弹窗每样东西每人只弹一次（展示券按券码、分销权益按额度 id）。各自一个键，只留最近 20 个。

export function readSeen(key: string): string[] {
  try {
    const v: unknown = JSON.parse(window.localStorage.getItem(key) ?? '[]')
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []
  } catch {
    return []
  }
}

/** 记下这几样弹过了，返回新的名单（只留最近 20 个，够认出还没过期的） */
export function markSeen(key: string, seen: readonly string[], ids: readonly string[]): string[] {
  const next = [...seen.filter((c) => !ids.includes(c)), ...ids].slice(-20)
  try {
    window.localStorage.setItem(key, JSON.stringify(next))
  } catch {
    // 存储不可用时只在本页内存里记
  }
  return next
}
