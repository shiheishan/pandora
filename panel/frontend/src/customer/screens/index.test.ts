import { createElement, Suspense } from 'react'
import { renderToString } from 'react-dom/server'
import { describe, expect, it, vi } from 'vitest'
import { preloadScreen, SCREENS } from './index'

vi.mock('./subs', () => ({ default: () => createElement('p', null, 'subs page') }))
vi.mock('./orders', () => ({ default: () => createElement('p', null, 'orders page') }))

const render = (key: keyof typeof SCREENS) =>
  renderToString(createElement(Suspense, { fallback: createElement('i', null, 'loading') }, createElement(SCREENS[key], { rest: [] })))

describe('preloadScreen', () => {
  it('fetches the page named by the hash so the shell renders it without suspending', async () => {
    expect(render('orders')).toContain('loading')
    await preloadScreen('#/orders/o-1?paid=1')
    expect(render('orders')).toContain('<p>orders page</p>')
  })

  it('falls back to my subscriptions for unknown pages, like resolvePage', async () => {
    await preloadScreen('#/overview')
    expect(render('subs')).toContain('<p>subs page</p>')
  })
})
