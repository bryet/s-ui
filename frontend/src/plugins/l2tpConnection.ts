import type { Inbound, L2TP } from '@/types/inbounds'
import type { Client, Link } from '@/types/clients'

export function ipv4Number(value: unknown): number | undefined {
  if (typeof value !== 'string' || !/^(0|[1-9]\d{0,2})(\.(0|[1-9]\d{0,2})){3}$/.test(value)) return undefined
  const parts = value.split('.').map(Number)
  if (parts.some(part => part > 255)) return undefined
  return parts.reduce((ip, part) => ip * 256 + part, 0)
}

export function validL2TP(inbound: L2TP): boolean {
  const listen = ipv4Number(inbound.listen)
  const publicIP = ipv4Number(inbound.public_ip)
  if (listen === undefined || publicIP === undefined || publicIP === 0 || (publicIP >= 0xe0000000 && publicIP < 0xf0000000)) return false
  if (!Number.isInteger(inbound.listen_port) || inbound.listen_port < 1 || inbound.listen_port > 65535 || inbound.listen_port === 4500) return false
  if (typeof inbound.psk !== 'string' || inbound.psk === '') return false
  if (typeof inbound.pool !== 'string') return false
  const [address, prefix, ...extra] = inbound.pool.split('/')
  const ip = ipv4Number(address)
  if (extra.length || !/^(1[6-9]|2[0-9])$/.test(prefix ?? '') || ip === undefined) return false
  const size = 2 ** (32 - Number(prefix))
  const privateIP = (ip >= 0x0a000000 && ip < 0x0b000000) ||
    (ip >= 0xac100000 && ip < 0xac200000) || (ip >= 0xc0a80000 && ip < 0xc0a90000)
  return privateIP && ip % size === 0
}

// Native connection instructions, not a proxy URI. Never invent credentials
// here: only the authenticated panel's current saved client/inbound records.
export function l2tpConnectionLinks(client: Client, inbounds: Inbound[]): Link[] {
  const password = client.config?.l2tp?.password
  if (!client.name || typeof password !== 'string' || password === '') return []
  const bound = new Set(client.inbounds ?? [])
  return inbounds.filter(inbound => inbound.type === 'l2tp' && inbound.enable !== false &&
    inbound.id !== undefined && bound.has(inbound.id)).flatMap(inbound => {
    const data = inbound as L2TP
    if (!data.public_ip || !data.psk || ipv4Number(data.public_ip) === undefined) return []
    return [{
      type: 'local' as const,
      remark: `${data.tag} (L2TP/IPsec)`,
      uri: [
        'L2TP/IPsec (IKEv1 PSK / PPP MS-CHAPv2)',
        `Server IPv4: ${data.public_ip}`,
        `IKE UDP port: ${data.listen_port || 500}`,
        'NAT-T UDP port: 4500',
        'L2TP UDP port: 1701 (inside IPsec only)',
        `PSK: ${data.psk}`,
        `Username: ${client.name}`,
        `Password: ${password}`,
      ].join('\n'),
    }]
  })
}
