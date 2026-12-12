import { describe,it,expect } from 'vitest'
import { createInbound,InTypes,type L2TP } from './inbounds'
import { randomConfigs,shuffleConfigs } from './clients'
import { validL2TP } from '@/plugins/l2tp'
describe('L2TP configuration',()=>{
 it('generates independent PSK and a shared ordinary protocol password',()=>{
  const a=createInbound(InTypes.L2TP) as L2TP,b=createInbound(InTypes.L2TP) as L2TP
  expect(a.listen).toBe('0.0.0.0');expect(a.listen_port).toBe(500)
  expect(a.psk).toHaveLength(32);expect(a.psk).not.toBe(b.psk)
  const c=randomConfigs('alice');expect(c.l2tp.name).toBe('alice');expect(c.l2tp.password).toHaveLength(10);expect(c.l2tp.password).toBe(c.trojan.password)
  const before=c.l2tp.password;shuffleConfigs(c,'l2tp');expect(c.l2tp.password).toHaveLength(10);expect(c.l2tp.password).not.toBe(before);expect(c.l2tp.name).toBe('alice')
 })
 it('preserves an edited PSK and rejects invalid pool/port',()=>{
  const c=createInbound(InTypes.L2TP,{psk:'kept',public_ip:'192.0.2.1'}) as L2TP
  expect(c.psk).toBe('kept');expect(validL2TP(c)).toBe(true)
  expect(validL2TP({...c,listen:'::'})).toBe(false)
  expect(validL2TP({...c,listen_port:4500})).toBe(false)
  expect(validL2TP({...c,pool:'10.20.0.1/24'})).toBe(false)
 })
})
