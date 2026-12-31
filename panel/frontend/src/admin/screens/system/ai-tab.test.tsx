import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createAppRuntime, RuntimeProvider } from '../../../shell/runtime'
import { SK } from '../security/queries'
import { AiTab } from './AiTab'

const SWITCHES = [...SK, 'switches']

function render(switches?: { code: string; enabled: boolean }[]) {
  const runtime = createAppRuntime('admin')
  if (switches) runtime.queryClient.setQueryData(SWITCHES, switches.map((s) => ({ ...s, reason: '', account_scoped: false, accounts: [] })))
  return renderToStaticMarkup(
    <RuntimeProvider runtime={runtime}>
      <AiTab />
    </RuntimeProvider>,
  )
}

// 12-31 生产报错：开关还没读回来就先挂上令牌列表，它立刻取 v1/api-tokens，开关关着时回 503
describe('AI 运维页等开关读回来再决定显示什么', () => {
  // 令牌列表用页面地址拼 MCP 地址
  beforeEach(() => vi.stubGlobal('window', { location: { href: 'https://panel.example.test/admin/#/system/ai' } }))
  afterEach(() => vi.unstubAllGlobals())

  it('开关还在读：不挂令牌列表', () => {
    const out = render()
    expect(out).not.toContain('MCP 地址')
  })

  it('开关关着：只给去打开的入口', () => {
    const out = render([{ code: 'release.admin.mcp', enabled: false }])
    expect(out).toContain('去打开')
    expect(out).not.toContain('MCP 地址')
  })

  it('开关开着或没有这一行：显示令牌列表', () => {
    expect(render([{ code: 'release.admin.mcp', enabled: true }])).toContain('MCP 地址')
    expect(render([])).toContain('MCP 地址')
  })
})
