import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it } from 'vitest'
import { createAppRuntime, RuntimeProvider } from '../../../shell/runtime'
import { CoverHosts } from './CoverHosts'
import { SUB_KEY } from './subscription-queries'

// 12-24：空列表被当成「没内容」整块不渲染，添加入口跟着消失，第一条永远加不上
it('一条伪装域名都没有时，添加入口还在', () => {
  const runtime = createAppRuntime('admin')
  runtime.queryClient.setQueryData([...SUB_KEY, 'cover-hosts'], [])
  const out = renderToStaticMarkup(
    <RuntimeProvider runtime={runtime}>
      <CoverHosts />
    </RuntimeProvider>,
  )
  expect(out).toContain('aria-label="入口地址"')
  expect(out).toContain('还没有伪装域名')
})
