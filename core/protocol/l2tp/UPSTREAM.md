# L2TP/IPsec 协议来源与本地适配

## 固定来源

- 参考项目：`l2tp-server`，模块 `example.com/l2tp-server`。
- 固定源码提交：`27336ecc6019d481bf0bdcf375a8f2c4005d43bc`（R1–R12 remediation）。
- 接入日期：2026-12-13；目标 s-ui v1.6.11，sing-box v1.14.9。
- 许可：本目录 `LICENSE` 保留参考项目许可，原源码许可头保留。
- `SOURCE-MANIFEST.json` 记录迁入文件的原始路径、目标路径、原始 SHA-256。校验和描述迁移前来源，不代表本地适配后的最终内容。
- 参考工作目录的文档可能继续变化；升级以提交和清单为准，不能将绝对路径当成版本。

## 服务端边界

生产目录只承载 IKEv1、NAT-T ESP、L2TP、PPP/MS-CHAPv2 与每会话内存设备。没有 standalone cmd、runtime/manager/client 注册、子进程、主机 TUN、NAT 或防火墙修改。

`internal/l2tp/client_fixture_test.go` 是移植回归所需的测试夹具，仅参与 Go 测试；不进入生产二进制。PPP 客户端状态机同样用于协议对端回归。迁入的数据面只保留服务端依赖，不复制客户端路由/DNS/kill-switch。

## 本地补丁

1. 导入路径改为 `github.com/alireza0/s-ui/core/protocol/l2tp`，保持 Go internal 可见性。
2. 重写 server.go 为面板服务封装；UDP4 独占绑定 IKE 和 4500，内存设备 factory 为必需项，绑定失败关闭已开 socket。
3. sing-box 入站注册、Scope 生命周期、Linux/with_gvisor 支持与其他平台明确失败 stub。
4. 空用户为健康 dormant 入站；首次添加监听、最后移除停止，Close 后不复活；监听意外退出暴露 HealthError。
5. 账号表版本化、原地 UpdateUsers；改密/改名/删除撤销相应 call，其他账号/共享 SA 保留；清理候选证明。
6. Auth、IP 分配、认证回调、NetworkUp、异步设备完成和 carrier commit 核对账号代际。撤销先分离 call 状态，再在锁外取消/关闭设备和 PPP。
7. 保留每会话网络栈、路由 User、源 IPv4 检查、流量/会话预算及幂等回收。
8. 对 Options 严格拒绝未知代理/TLS 字段；保留非空旧 PSK，自定义密码不改写。
9. 移植 synthetic tests 改用显式测试账号认证 helper，生产不允许 version=0 绕过认证。

## 本次验证范围

初次接入仅交付前后端源代码和测试源码，执行了格式化和静态检查。后续按用户请求通过前端类型检查与生产构建，并将产物复制到 `web/html`；Linux amd64 精简二进制构建记录见 `bin/BUILD.md`。**未启动服务、未运行 Go/前端测试套件、未做爱快实机验收**。参考独立项目此前的测试结果不能作为本次接入通过的证据。

发布前按 `doc/l2tp/upgrade-checklist.md` 完整验证，不可直接将本次源码改动视为已验收产物。
