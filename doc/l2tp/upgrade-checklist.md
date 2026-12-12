# L2TP/IPsec 升级接入检查

- 固定原版 s-ui 和协议来源快照；不要覆盖整个 core 或依赖模块缓存。
- 核对 InboundRegistry、UpdateInboundUsers、usersession.Closer、IsRunning/StartCore。
- 核对 service/inbounds 的账号注入和持久化补齐，service/client 的统一身份。
- 核对 sing-tun/gVisor 生命周期、PreMatch/Route*Ex/PacketBuffer 引用和资源预算。
- 复核跨 SA 证明限定到具体 carrier、当前账号快照，改密/新增 call 不继承过时证明。
- 核对前端类型/默认值/专用表单/密码生成/原生连接信息/所有语言键。
- 核对标准订阅对 L2TP 的显式过滤。
- 核对 UDP映射、权限、平台stub、构建标签、CGO、前端embed、符号裁剪和许可头。
- Go测试、协议-race、frontend类型检查/测试/lint/build，记录真实网络测试的跳过情况。
- 实际爱快双账号、多账号、重拨、改密、SA更新删除、持续续期；未实测不宣称兼容验收完成。
- 备份数据库/源码/产物；失败则恢复旧版本，不将调试版本直接替换生产。
