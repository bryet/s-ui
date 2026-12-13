import RandomUtil from "@/plugins/randomUtil"

export interface Link {
  type: "local" | "external" | "sub"
  remark?: string
  uri: string
}

export interface Client {
  id?: number
	enable: boolean
	name: string
	config?: Config
	inbounds: number[]
  links?: Link[]
	volume: number
	expiry: number
  up: number
  down: number
  desc: string
  group: string
  remark?: string
  delayStart?: boolean
  autoReset?: boolean
  resetDays?: number
  nextReset?: number
  totalUp?: number
  totalDown?: number
  createdAt?: number
  onlineAt?: number
}

const defaultClient: Client = {
  enable: true,
  name: "",
  config: {},
  inbounds: [],
  links: [],
  volume: 0,
  expiry: 0,
  up: 0,
  down: 0,
  desc: "",
  group: "",
  remark: "",
  delayStart: false,
  autoReset: false,
  resetDays: 0,
  nextReset: 0,
  totalUp: 0,
  totalDown: 0,
  createdAt: 0,
  onlineAt: 0,
}

// Per-protocol client credentials, keyed by protocol. Which fields a protocol
// carries beyond the name varies, so the rest stays unknown until read.
export type Config = {
  [key: string]: {
    name?: string
    username?: string
    [key: string]: unknown
  }
}

export function ensureL2TPConfig(configs: Config, name: string, fallbackPassword?: string): Config {
  const current = configs.l2tp ?? {}
  if (typeof current.password !== 'string' || current.password === '') {
    const sources = ['mixed', 'socks', 'http', 'anytls', 'trojan', 'naive', 'hysteria2', 'tuic']
    const saved = sources.map(key => configs[key]?.password).find(value => typeof value === 'string' && value !== '')
    const hysteria = configs.hysteria?.auth_str
    current.password = saved ?? (typeof hysteria === 'string' && hysteria !== '' ? hysteria : fallbackPassword ?? RandomUtil.randomSeq(10))
  }
  current.name = name
  configs.l2tp = current
  return configs
}

export function updateConfigs(configs: Config, newUserName: string): Config {
  for (const key in configs) {
    if (Object.hasOwn(configs, key)) {
      const config = configs[key]
      if (Object.hasOwn(config, "name")) {
        config.name = newUserName
      } else if (Object.hasOwn(config, "username")) {
        config.username = newUserName
      }
    }
  }
  return ensureL2TPConfig(configs, newUserName)
}

export function shuffleConfigs(configs: Config, key?: string) {
  const keys = key ? [key] : Object.keys(configs)
  const sharedPassword = key ? undefined : RandomUtil.randomSeq(10)
  keys.forEach(k => {
    switch (k) {
      case "l2tp":
      case "mixed":
      case "socks":
      case "http":
      case "anytls":
      case "trojan":
      case "naive":
      case "hysteria2":
        configs[k].password = sharedPassword ?? RandomUtil.randomSeq(10)
        break
      case "shadowsocks":
        configs[k].password = RandomUtil.randomShadowsocksPassword(32)
        break
      case "shadowsocks16":
        configs[k].password = RandomUtil.randomShadowsocksPassword(16)
        break
      case "shadowtls":
        configs[k].password = RandomUtil.randomShadowsocksPassword(32)
        break
      case "hysteria":
        configs[k].auth_str = sharedPassword ?? RandomUtil.randomSeq(10)
        break
      case "snell":
        configs[k].userkey = RandomUtil.randomSeq(32)
        break
      case "tuic":
        configs[k].password = sharedPassword ?? RandomUtil.randomSeq(10)
        configs[k].uuid = RandomUtil.randomUUID()
        break
      case "vmess":
      case "vless":
        configs[k].uuid = RandomUtil.randomUUID()
        break
    }
  })
}

export function randomConfigs(user: string): Config {
  const mixedPassword = RandomUtil.randomSeq(10)
  const ssPassword16 = RandomUtil.randomShadowsocksPassword(16)
  const ssPassword32 = RandomUtil.randomShadowsocksPassword(32)
  const uuid = RandomUtil.randomUUID()
  return {
    l2tp: { name: user, password: mixedPassword },
    mixed: {
      username: user,
      password: mixedPassword,
    },
    socks: {
      username: user,
      password: mixedPassword,
    },
    http: {
      username: user,
      password: mixedPassword,
    },
    shadowsocks: {
      name: user,
      password: ssPassword32,
    },
    shadowsocks16: {
      name: user,
      password: ssPassword16,
    },
    shadowtls: {
      name: user,
      password: ssPassword32,
    },
    vmess: {
      name: user,
      uuid: uuid,
      alterId: 0,
    },
    vless: {
      name: user,
      uuid: uuid,
      flow: "xtls-rprx-vision",
    },
    anytls: {
      name: user,
      password: mixedPassword,
    },
    trojan: {
      name: user,
      password: mixedPassword,
    },
    naive: {
      username: user,
      password: mixedPassword,
    },
    hysteria: {
      name: user,
      auth_str: mixedPassword,
    },
    snell: {
      name: user,
      userkey: RandomUtil.randomSeq(32),
    },
    tuic: {
      name: user,
      uuid: uuid,
      password: mixedPassword,
    },
    hysteria2: {
      name: user,
      password: mixedPassword,
    },
  }
}

export function createClient<T extends Client>(json?: Partial<T>): Client {
  // structuredClone, and a local name rather than writing one onto the shared
  // default: both would otherwise leak into every client created afterwards.
  const defaultObject: Client = { ...structuredClone(defaultClient), name: RandomUtil.randomSeq(8), ...(json || {}) }

  // Supplement saved credentials before merging defaults: otherwise a legacy
  // client would get an unrelated random L2TP password on every open.
  const defaults = randomConfigs(defaultObject.name)
  if (json?.config) {
    const saved = ensureL2TPConfig(structuredClone(json.config), defaultObject.name, defaults.l2tp.password as string)
    defaultObject.config = { ...defaults, ...saved }
  } else {
    defaultObject.config = defaults
  }
  defaultObject.config!.l2tp.name = defaultObject.name
  
  return defaultObject
}
