# L2TP 接入升级与发布核对清单

## 本次状态（2026-12-13）

已实施前后端源代码、协议源码隔离、来源记录及回归测试源码。后续按用户请求通过前端类型检查和生产构建，并将产物复制到 `web/html`；Linux amd64 精简二进制构建记录见 `bin/BUILD.md`。未运行测试套件、未启动应用、未部署或做爱快实机验收。不得将未执行项写成已通过。

## 升级边界

- [ ] 备份数据库、配置、源码和现用产物，固定新原版基线与参考协议提交。
- [ ] 重新比对 `core/protocol/l2tp/SOURCE-MANIFEST.json` / `UPSTREAM.md`，保留许可与本地补丁，不整体覆盖 core。
- [ ] 核对 sing-box Registry/Options、Scope/StartStage、Router 路由与 metadata.User、sing-tun StackOptions/Flow/ICMP、gVisor channel API。不得降级依赖或改模块缓存。
- [ ] 确认生产依赖闭包不包含 standalone runtime/manager/client 注册、子进程、主机 TUN/NAT/防火墙修改。
- [ ] 核对 Linux + with_gvisor 与不支持平台 stub；`build-tags.sh` 各 profile 和 linker flags 成对。
- [ ] frontend 按普通源码目录维护，无需初始化独立 Git 元数据；备份与交付时包含其源码改动，不用子模块更新覆盖本次源码。

## 后端回归（尚未执行）

- [ ] 注册类型/严格解析、IPv4/池/PSK/端口/资源参数；TLS/transport/multiplex/detour 拒绝。
- [ ] 第一用户启动、重复刷新不重复绑定、最后移除停止、恢复监听、Close 幂等、启动失败回收、4500 冲突和 disabled 不复活。
- [ ] 新建/编辑/批量/旧数据密码补齐及持久化，复用优先级、自定义保留、并发保存不覆盖。
- [ ] Auth/CHAP 成功/IP 分配/NetworkUp/异步 factory 与删改账号并发，旧代际无法发布。
- [ ] 单用户 kick/删改账号只关闭其 PPP 与 TCP/UDP，其他账号与共享 SA 保留，候选 proof 失效。
- [ ] metadata.User、源 IP 检查、流量耗尽/到期撤销、历史 counter 排空后回收。
- [ ] HealthError + 看门狗关闭失败实例再重建（包括冷却/维护模式）。
- [ ] Go 普通/race 测试、静态检查、完整标签编译。若网络/TUN 测试跳过须逐项记录。

## 前端与订阅回归（尚未执行）

- [ ] PSK 32 位、普通密码 10 位；新建/全部重置共享、单协议重置隔离、旧自定义保持，特殊密钥算法保留。
- [ ] L2tp defineModel 写回、三列布局、IPv4/500/私有池默认值、切换无代理/TLS字段、刷新图标无显隐/独立文字按钮。
- [ ] 用户普通 l2tp Password 行，无额外配置卡片/快捷图标；顶栏只删除捐赠入口。
- [ ] 默认简体中文，已保存语言不覆盖，Vuetify/HTML 一致，六语言字段完整，无虚构官方 L2TP 文档链接。
- [ ] 原生 QR 只取当前用户保存凭据与已绑定启用入站；无绑定不请求全部入站，关闭/切换丢弃旧响应，点击/Enter/Space 复制。
- [ ] JSON/Clash/链接订阅显式排除 L2TP 及历史 pseudo URI/out_json，普通协议订阅不损坏。
- [x] 前端类型检查、生产构建，并复制产物至 `web/html`。
- [ ] 前端测试、运行后界面及实机验收。

## 爱快与发布（尚未执行）

- [ ] 实际固件同设备/同公网 IP，两账号及至少三账号、独立隧道及共享 tunnel 多 call、先后/同时拨号。
- [ ] 单线断开、重拨、改密、到期、流量耗尽、Main/Quick Mode 更新、旧 SA Delete、多次续期持续流量。
- [ ] 验证目标 SA 重新随机挑战与全账号 proof；不以放松所有权校验换兼容性。
- [ ] 检查资源预算、队列/缓存上限、设备关闭/IP隔离期/flow release；记录统计边界。
- [ ] 使用目标完整 build profile，核对 Linux amd64/arm64、Docker、Windows stub；实机后再部署，保留回滚产物。
- [ ] 仅存脱敏固件信息、配置和日志；不存真实 PSK/密码。
