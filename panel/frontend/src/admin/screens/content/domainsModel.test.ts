import { describe, expect, it } from 'vitest'
import { domainRoles, hostOf, nodeUrlProblem, subscriptionHosts } from './domainsModel'

describe('域名分工', () => {
  it('取主机名：去协议、端口、路径，转小写', () => {
    expect(hostOf('https://Panel.Example.com:8443/x')).toBe('panel.example.com')
    expect(hostOf('node.example.com.')).toBe('node.example.com')
    expect(hostOf('')).toBe('')
  })

  it('订阅域名取各组去重后的主机', () => {
    const groups = [
      { domains: [{ base_url: 'https://sub-a.example.com' }, { base_url: 'https://sub-b.example.com' }] },
      { domains: [{ base_url: 'https://sub-a.example.com' }] },
    ]
    expect(subscriptionHosts(groups)).toEqual(['sub-a.example.com', 'sub-b.example.com'])
    expect(subscriptionHosts([])).toEqual([])
  })

  it('三类是同一个域名时分工没有区别；订阅没登记就沿用官网域名', () => {
    const same = domainRoles('https://www.example.com', [], 'https://www.example.com')
    expect(same).toMatchObject({ site: 'www.example.com', subscription: ['www.example.com'], node: 'www.example.com', same: true })
    expect(domainRoles('https://www.example.com', ['sub.example.com'], 'https://www.example.com').same).toBe(false)
    expect(domainRoles('https://www.example.com', [], 'https://node.example.com').same).toBe(false)
  })

  it('通信域名本地校验：空合法，带路径、账号、非 http(s) 都不行', () => {
    expect(nodeUrlProblem('')).toBeUndefined()
    expect(nodeUrlProblem(' https://node.example.com ')).toBeUndefined()
    expect(nodeUrlProblem('https://node.example.com:8443')).toBeUndefined()
    expect(nodeUrlProblem('https://node.example.com/path')).toBeTruthy()
    expect(nodeUrlProblem('https://u:p@node.example.com')).toBeTruthy()
    expect(nodeUrlProblem('ftp://node.example.com')).toBeTruthy()
    expect(nodeUrlProblem('node.example.com')).toBeTruthy()
    expect(nodeUrlProblem('https://node.example.com?x=1')).toBeTruthy()
  })
})
