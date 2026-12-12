import type { Client, Link } from '@/types/clients'
import type { Inbound, L2TP } from '@/types/inbounds'

// Read credentials only: displaying a connection must not generate a password
// or place native VPN instructions into the proxy subscription system.
export function l2tpConnectionLinks(client: Client, inbounds: Inbound[], t: (key: string) => string): Link[] {
  const credentials = client.config?.l2tp
  if (!client.name || typeof credentials?.password !== 'string' || !credentials.password) return []

  const selected = new Set(client.inbounds ?? [])
  return inbounds.flatMap(inbound => {
    if (inbound.type !== 'l2tp' || !selected.has(inbound.id)) return []
    const options = inbound as L2TP
    if (!options.public_ip || !options.psk) return []

    return [{
      type: 'local' as const,
      remark: `${inbound.tag} (L2TP/IPsec)`,
      uri: [
        'L2TP/IPsec (IKEv1 / PSK)',
        `${t('types.l2tp.publicIP')}: ${options.public_ip}`,
        `${t('types.l2tp.port')}: ${options.listen_port || 500}`,
        `${t('types.l2tp.nattPort')}: 4500`,
        `${t('types.l2tp.l2tpPort')}: 1701`,
        `${t('types.l2tp.psk')}: ${options.psk}`,
        `${t('types.l2tp.username')}: ${client.name}`,
        `${t('types.l2tp.password')}: ${credentials.password}`,
      ].join('\n'),
    }]
  })
}
