import { describe, expect, it } from 'vitest'
import { MOTION_EASE, MOTION_TOKENS } from '../styles/design-tokens'
import { DUR, EASE, SHIFT } from './motion'

const token = (name: string) => {
  const t = MOTION_TOKENS.find((x) => x.name === name)
  if (!t) throw new Error(`没有动效令牌 ${name}`)
  return t.comfortable
}
const ease = (name: string) => {
  const t = MOTION_EASE.find((x) => x.name === name)
  if (!t) throw new Error(`没有缓动令牌 ${name}`)
  return t.value
}
const ms = (v: string) => Number(v.replace(/ms$/, '')) / 1000
const bezier = (v: string) => v.replace(/^cubic-bezier\(|\)$/g, '').split(',').map(Number)

describe('JS 动效常量与令牌同值', () => {
  it('时长', () => {
    expect(DUR).toEqual({
      fast: ms(token('--motion-dur-fast')),
      base: ms(token('--motion-dur-base')),
      slow: ms(token('--motion-dur-slow')),
      exit: ms(token('--motion-dur-exit')),
    })
  })

  it('曲线', () => {
    expect(EASE.out).toEqual(bezier(ease('--motion-ease-out')))
    expect(EASE.in).toEqual(bezier(ease('--motion-ease-in')))
    expect(EASE.standard).toEqual(bezier(ease('--motion-ease-standard')))
  })

  it('进场位移', () => {
    expect(`${SHIFT}px`).toBe(token('--motion-shift'))
  })
})
