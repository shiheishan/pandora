/**
 * 存一块表单的结果：false = 没存成（错误已标到字段上、输入还在）；true = 存成；
 * 字符串 = 存成了，另有一句管理员要接着做的事（如「渠道后台的回调地址要同步改」），由保存条统一提示。
 */
export type SaveResult = boolean | string

/** 页面上一块表单交给保存条的三样东西 */
export interface SaveSection {
  /** 改了几处；0 = 没有改动 */
  count: number
  save: () => Promise<SaveResult>
  /** 放弃这一块的改动，回到已保存的值 */
  reset: () => void
}

export interface SaveScopeSnapshot {
  count: number
  busy: boolean
}

/**
 * 一页一条保存条的汇总（框架无关，便于单测）：各块表单登记自己，保存时按登记顺序逐块存。
 * 一块没存成不拦后面的块：各块是各自的接口，已经存成的不该因为别处填错而丢掉，下次保存也只发还没存成的。
 */
export class SaveScope {
  private sections = new Map<string, SaveSection>()
  private listeners = new Set<() => void>()
  private snap: SaveScopeSnapshot = { count: 0, busy: false }

  subscribe = (fn: () => void) => {
    this.listeners.add(fn)
    return () => {
      this.listeners.delete(fn)
    }
  }

  getSnapshot = () => this.snap

  private publish(busy = this.snap.busy) {
    let count = 0
    for (const s of this.sections.values()) count += s.count
    if (count === this.snap.count && busy === this.snap.busy) return
    this.snap = { count, busy }
    this.listeners.forEach((l) => l())
  }

  set(id: string, section: SaveSection) {
    this.sections.set(id, section)
    this.publish()
  }

  remove(id: string) {
    this.sections.delete(id)
    this.publish()
  }

  /** ok = 全部存成；notes = 存成的块留下的话。保存中再点回 null，不重复发 */
  async save(): Promise<{ ok: boolean; notes: string[] } | null> {
    if (this.snap.busy) return null
    this.publish(true)
    let ok = true
    const notes: string[] = []
    try {
      for (const id of [...this.sections.keys()]) {
        const section = this.sections.get(id)
        if (!section || section.count === 0) continue
        const result = await section.save()
        if (result === false) ok = false
        else if (typeof result === 'string') notes.push(result)
      }
    } finally {
      this.publish(false)
    }
    return { ok, notes }
  }

  reset() {
    for (const s of [...this.sections.values()]) if (s.count > 0) s.reset()
  }
}

/** 换地址会不会丢掉这一页的输入：只有深链锚 focus 不同（定位完会从地址里拿掉）不算离开 */
export function leavesPage(from: string, to: string): boolean {
  const strip = (hash: string) => {
    const [path = '', search = ''] = hash.replace(/^#/, '').split('?')
    const query = new URLSearchParams(search)
    query.delete('focus')
    query.sort()
    return `${path}?${query.toString()}`
  }
  return strip(from) !== strip(to)
}
