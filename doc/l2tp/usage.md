# L2TP/IPsec 面板使用说明

## 平台和架构

Linux 且启用 `with_gvisor` 时支持 L2TP/IPsec 入站。服务运行于 s-ui 进程内，不启动独立 VPN 子进程，不建立系统 TUN、不自动修改主机 NAT 或防火墙。不承载 IPv6。

## 配置和账号

1. 在入站页面选择 L2TP，设置监听 IPv4（默认 `0.0.0.0`）、IKE UDP 端口（默认 `500`）、客户端到达服务端时使用的具体公网 IPv4、随机 PSK 和规范私有地址池（默认 `10.20.0.0/24`，/16～/29）。
2. 在客户端页面绑定该入站。用户名跟随客户端统一名称，`config.l2tp.password` 为 PPP 密码，新建时与 mixed/socks/http 等普通密码协议一致；已有自定义密码保留。已有客户端第一次绑定时，后端会持久化缺失凭据；不会每次导出重新生成。
3. 客户端编辑的配置标签内，按协议行编辑 PPP 密码；新建或全部重置时默认共用10位字母数字密码，单协议重置只改变选定协议，已有密码不自动修改。用户管理的二维码弹窗“链接”标签显示绑定 L2TP 入站的原生连接信息二维码，点击二维码可以复制。二维码包含敏感凭据，应妥善保管。入站 PSK 默认隐藏，输入框右侧刷新图标用于生成新的32位 PSK。
4. 在爱快或操作系统原生 L2TP/IPsec 客户端中填写服务器、公用 PSK、PPP 用户名和密码。服务器地址不要填写内部地址池网关。
5. 账号新增、停用、删除和改密原地更新；受影响 PPP 会话被断开，其他账号保留。PSK、监听和池变化则重建该入站。

无启用用户时不监听，首次增加启用用户开始监听，最后用户删除关闭监听。固定 UDP/4500 不能作 IKE 端口。同一绑定地址的多条 L2TP 入站会端口冲突，不使用 reuseport 合并用户。

## 网络与权限

仅放行实际 IKE UDP 端口和 UDP/4500，不对公网开放裸 UDP/1701。默认低端口可能需要 CAP_NET_BIND_SERVICE，真实 ICMP 另按主机权限配置；本服务端不需要 CAP_NET_ADMIN。Docker bridge 部署需映射 UDP；host 模式由主机规则管理。

每个认证 PPP 会话独立拥有地址和 gVisor 栈。TCP/UDP/DNS 进入 s-ui 原有路由，`auth_user` 可匹配统一用户名。设备源 IPv4 必须等于分配地址，爱快替 LAN 转发时应在客户端侧做源地址转换。ICMP 仅在出站支持时转发，不伪造目标可达回复。

TCP/UDP 业务流量经现有 tracker 计费；不要将其解释为全部 IPsec/IKE 控制字节。DNS/ICMP 的额外统计遵循 sing-box 对应路径。流量耗尽/到期沿用面板任务撤销账号并断开 PPP。

## 多拨和 SA 更新

同一设备、同一公网 IPv4 可建立多个 PPP 用户。爱快可能在旧 SA 上新建隧道再建立新 SA。

跨 peer 的已认证隧道切换须在新 SA 上完成原 PPP 账号的随机 CHAP 重挑战；证明限定到具体 carrier。共享控制隧道需证明所有已认证 call。未认证 call 重新协商，不继承身份。旧 SA 删除后提供有界交接窗口，超时仍关闭；仅知道 PSK/IP/Tunnel ID 不足以接管已有用户。

日志 `validating replacement carrier` / `replacement carrier verified` 用于核对交接。不支持网络阶段 CHAP 重挑战的固件需另行实机验证，不通过取消所有权检查解决。

## 资源限制

可选 `limits`：`sessions` 默认128，`connections` 默认4096，`connections_per_user` 默认256，`udp_nat_per_session` 默认256，`memory_bytes` 默认268435456。会话、TCP/UDP业务连接和预算在生命周期关闭时释放；ICMP仍遵循sing-tun的流超时和出站限制，不计入上述TCP/UDP连接数。内存预算按每栈1 MiB、每流256 KiB预留，是准入估算，不是 RSS 硬上限；生产应另配 cgroup/容器限制。IKE 队列、控制队列和来源表另有硬上限。

## 订阅和发布

不生成伪造的 l2tp URI 或 sing-box/Clash 标准出站。用户仍可正常订阅其他绑定协议；L2TP 连接信息只在受认证面板展示。

先编译前端并嵌入 `web/html`，再使用当前 `build-tags.sh` 构建 s-ui。SQLite 需要目标 CGO 工具链，不可照搬独立 VPN 的 CGO_ENABLED=0 发布命令。精简构建使用 `-s -w -trimpath`，linkname 标签与 `-checklinkname=0` 配套。

## 验收

本地协议/面板测试不能替代真实爱快验收。验证双账号、同时拨号、单用户改密/禁用、重拨、SA更新/删除及多个续期周期；保留脱敏日志。升级指南见 `integration-plan.md`。
