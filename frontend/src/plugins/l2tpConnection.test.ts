import { describe, expect, it } from 'vitest'
import { createClient, randomConfigs, shuffleConfigs } from '@/types/clients'
import { createInbound, InTypes, type L2TP } from '@/types/inbounds'
import { l2tpConnectionLinks, validL2TP } from './l2tpConnection'

const ordinary = ['l2tp', 'mixed', 'socks', 'http', 'anytls', 'trojan', 'naive', 'hysteria2', 'tuic']

describe('L2TP credentials', () => {
  it('shares one ten-character ordinary password on create and all-reset', () => {
    const cfg = randomConfigs('alice')
    for (let reset = 0; reset < 2; reset++) {
      expect(cfg.l2tp.password).toMatch(/^[A-Za-z0-9]{10}$/)
      for (const key of ordinary) expect(cfg[key].password).toBe(cfg.l2tp.password)
      expect(cfg.hysteria.auth_str).toBe(cfg.l2tp.password)
      expect(cfg.vless.uuid).toMatch(/-/)
      expect(cfg.snell.userkey).toHaveLength(32)
      shuffleConfigs(cfg)
    }
  })
  it('keeps custom passwords and reuses saved credentials before defaults', () => {
    expect(createClient({ name: 'alice', config: { mixed: { password: 'saved' } } }).config?.l2tp.password).toBe('saved')
    const custom = createClient({ name: 'alice', config: { l2tp: { password: 'custom-long', name: 'old' } } })
    expect(custom.config?.l2tp).toEqual({ name: 'alice', password: 'custom-long' })
    const cfg = randomConfigs('alice')
    const before = structuredClone(cfg)
    shuffleConfigs(cfg, 'l2tp')
    expect(cfg.mixed).toEqual(before.mixed)
    expect(cfg.l2tp.password).not.toBe(before.l2tp.password)
  })
})

describe('L2TP inbound and native connection text', () => {
  const inbound = () => createInbound(InTypes.L2TP, { id: 1, tag: 'l2tp-one', public_ip: '192.0.2.1' }) as L2TP
  it('defaults to IPv4/500 and a canonical private pool, preserving PSK', () => {
    const data = inbound()
    expect(data.listen).toBe('0.0.0.0')
    expect(data.listen_port).toBe(500)
    expect(data.psk).toMatch(/^[A-Za-z0-9]{32}$/)
    expect(validL2TP(data)).toBe(true)
    expect((createInbound(InTypes.L2TP, { psk: 'kept' }) as L2TP).psk).toBe('kept')
    for (const patch of [{ listen: '::' }, { listen_port: 4500 }, { pool: '10.20.0.1/24' }, { pool: '192.0.2.0/24' }]) {
      expect(validL2TP({ ...data, ...patch })).toBe(false)
    }
  })
  it('only uses bound enabled inbounds and saved credentials, without pseudo URI', () => {
    const data = inbound()
    data.listen_port = 5500
    const client = createClient({ name: 'alice', inbounds: [1], config: { l2tp: { password: 'saved' } } })
    const links = l2tpConnectionLinks(client, [data, { ...data, id: 2 }, { ...data, enable: false }])
    expect(links).toHaveLength(1)
    expect(links[0].uri).toContain('IKE UDP port: 5500')
    expect(links[0].uri).toContain('Password: saved')
    expect(links[0].uri).not.toContain('l2tp://')
    expect(l2tpConnectionLinks({ ...client, config: {} }, [data])).toEqual([])
    expect(l2tpConnectionLinks({ ...client, inbounds: [] }, [data])).toEqual([])
    expect(l2tpConnectionLinks(client, [{ ...data, psk: '' }])).toEqual([])
  })
})
