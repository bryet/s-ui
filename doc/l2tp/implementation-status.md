# L2TP/IPsec 接入记录

## 已实施

- 协议主体位于 `core/protocol/l2tp`；SOURCE.sha256 固定参考文件原始校验和，UPSTREAM.md 记录来源和本地改动。
- 原版 core 只增加入站注册、Options 用户热更新、协议级断开、监听健康判断及统计引用回收。
- `service/l2tp.go` 为旧客户端持久化缺失的独立 PPP 密码；用户名称由统一 clients.name 驱动。启用且绑定账号才进入运行配置。
- 首个用户启动监听，最后用户删除释放监听；停用/删除/改密关闭旧 PPP 会话，其他账号保留。认证回调和 NetworkUp 发布再次核对当前密码。
- SA 交接使用具体 carrier 上的新随机证明；新增 call、改密和新 peer 不继承过时证明，已认证 IKE 内的受控续期允许连续性。
- 增加异步 IKE 安装前的首包缓存：最多64包、单包最多2048字节、2秒时效，之后仍完整验证 ESP，不修改重放窗口前置授权。
- 每栈及TCP/UDP流有资源预算和释放；ICMP遵循sing-tun流超时，不宣称上述连接数覆盖ICMP或内存预算是RSS硬限。
- 前端新增L2TP类型、专用表单、全部语言字段、独立凭据、原生连接信息，排除伪sing-box/Clash出站和URI。
- 前端打包产物已嵌入web/html；Docker bridge示例映射500/4500 UDP。未运行容器或改动主机防火墙。

## 本地验证

- 前端vue-tsc/Vite build通过。
- 前端153项测试通过，包含L2TP工厂与父模型绑定；eslint无错误/警告。
- 目标完整build-tags.sh test profile下全项目Go测试和go vet通过（最后一轮结果以实际工具输出为准）。
- `core/protocol/l2tp/...` -race通过；核心统计/健康定向-race通过。
- 显式跳过 `TestSessionStackICMPRealPingPort`，避免真实目标/权限依赖。没有启动实际VPN服务。
- 保留原版go.mod/go.sum依赖版本，没有降级sing-box/sing-tun。
- 构建本机Linux arm64验证产物，CGO_ENABLED=1、-s -w -trimpath，包含SQLite与前端。使用原版test profile，因此不包含可选Naive/Cronet出站；其他平台发布应按原版工具链另行构建。

## 尚需实机验收

- 目标爱快版本同一设备双账号/多账号同时收发；旧SA建线后切新SA并删旧SA。
- 客户端网络阶段CHAP重挑战支持、单线重拨/改密/停用、多个SA续期周期。
- 实际系统服务与容器权限、端口、ICMP、容器内存与文件描述符预算。
- 其他平台stub和正式release/Naive构建方式按发布目标验证。

本地回归不能代替以上验收，不将验证产物直接标记为生产兼容版本。
