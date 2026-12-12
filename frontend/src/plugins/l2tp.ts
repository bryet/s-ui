import type { L2TP } from '@/types/inbounds'
export function ipv4(value: string): number | null {
 const pieces = value.split('.')
 if (pieces.length !== 4 || pieces.some(p => !/^(0|[1-9]\d{0,2})$/.test(p) || Number(p) > 255)) return null
 return pieces.reduce((n,p) => n * 256 + Number(p),0) >>> 0
}
export function validL2TP(o: L2TP): boolean {
 const listen=ipv4(o.listen ?? '')
 const publicIP=ipv4(o.public_ip ?? '')
 if (listen===null || publicIP===null || publicIP===0 || publicIP>=0xe0000000 || !o.psk || !Number.isInteger(o.listen_port) || o.listen_port<1 || o.listen_port>65535 || o.listen_port===4500) return false
 const [address,mask,...extra]=(o.pool ?? '').split('/')
 const n=ipv4(address), bits=Number(mask)
 if (extra.length || n===null || !/^\d+$/.test(mask ?? '') || bits<16 || bits>29 || n%2**(32-bits)!==0) return false
 return (n>>>24)===10 || (n>>>20)===0xac1 || (n>>>16)===0xc0a8
}
