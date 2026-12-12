import { describe, expect, it } from 'vitest'
import { l2tpConnectionLinks } from './l2tpConnection'
import type { Client } from '@/types/clients'
import { createInbound, InTypes, type L2TP } from '@/types/inbounds'

const translate = (key: string) => key
const client = (): Client => ({
  enable: true,
  name: 'alice',
  config: { l2tp: { name: 'old-name', password: 'saved-password' } },
  inbounds: [1],
  volume: 0,
  expiry: 0,
  up: 0,
  down: 0,
  desc: '',
  group: '',
})
const inbound = (id = 1): L2TP => createInbound(InTypes.L2TP, {
  id,
  tag: `vpn-${id}`,
  public_ip: '192.0.2.1',
  psk: 'saved-psk',
  listen_port: 500,
}) as L2TP

describe('L2TP native connection details', () => {
  it('uses saved secrets and the current unified username without changing data', () => {
    const user = client()
    const server = inbound()
    const before = JSON.stringify({ user, server })
    const links = l2tpConnectionLinks(user, [server], translate)
    expect(links).toHaveLength(1)
    expect(links[0].uri).toContain('types.l2tp.username: alice')
    expect(links[0].uri).toContain('types.l2tp.password: saved-password')
    expect(links[0].uri).toContain('types.l2tp.psk: saved-psk')
    expect(links[0].uri).toContain('types.l2tp.nattPort: 4500')
    expect(links[0].uri).toContain('types.l2tp.l2tpPort: 1701')
    expect(links[0].uri).not.toContain('l2tp://')
    expect(JSON.stringify({ user, server })).toBe(before)
  })

  it('never exports an unbound inbound or another protocol', () => {
    const other = createInbound(InTypes.Trojan, { id: 1, tag: 'proxy' })
    expect(l2tpConnectionLinks(client(), [inbound(2), other], translate)).toEqual([])
  })

  it('does not generate replacement credentials when saved credentials are absent', () => {
    const user = client()
    user.config = {}
    expect(l2tpConnectionLinks(user, [inbound()], translate)).toEqual([])
    expect(user.config).toEqual({})
    user.config = { l2tp: { password: '' } }
    expect(l2tpConnectionLinks(user, [inbound()], translate)).toEqual([])
  })

  it('shows each selected native inbound independently', () => {
    const user = client()
    user.inbounds = [1, 2]
    const links = l2tpConnectionLinks(user, [inbound(1), inbound(2)], translate)
    expect(links.map(link => link.remark)).toEqual(['vpn-1 (L2TP/IPsec)', 'vpn-2 (L2TP/IPsec)'])
  })
})
