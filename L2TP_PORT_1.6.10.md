# S-UI v1.6.10 定制功能移植记录

日期：2026-12-04。目标目录：`s-ui-1.6.10/`。

## 1. 基线与范围

依据相邻参考目录 `s-ui/UPSTREAM_UPGRADE_PLAN.md`，在新版原版上做三方语义合并，不以旧 fork 快照替换整个项目。

| 对象 | 固定基线 |
| --- | --- |
| 目标原版后端 | `1a25db5f0c103ab8411bc601efcffea16d2a242c`，v1.6.10 |
| 目标原版前端 | `4fc9c33f3f793218d2268389c4261435a480478a`，v1.6.10 |
| 参考定制版 | `ba2d11f56d0d06450f0043c09e0712e0d6684660` 及其实际源码 |
| 三方比较的旧原版后端 | `b659142befa4881a889b6c6735b966febc966fd9`，v1.6.8 |
| 三方比较的旧原版前端 | `461ec847b354d9c98ba80f2c74adc83eee3abade`，v1.6.8 |

本次修改前后端生产源码、本地维护依赖和回归源码；另附此记录和文件摘要清单。没有修改安装脚本、服务单元、Docker、CI 或部署发布配置；没有生成 `frontend/dist/`、`web/html/` 或二进制。

初次移植时目标 `frontend/` 使用独立 Git checkout/gitlink。静态复核发现主仓提交未包含本地前端移植后，已按用户要求移除 gitlink 和 `.gitmodules`，将现有前端源码作为主仓普通目录纳入版本控制；不再依赖原版作者的前端子模块。当前 `main` 已指向 L2TP/IPsec 移植提交，旧 `main` 保留为 `backup-main-before-l2tp`。此次目录跟踪转换随本次修正提交保存，前端源码可随主仓一并克隆；尚未推送到远端。

## 2. 已接入的定制源码

### L2TP/IPsec 与爱快兼容

- 新增 `core/protocol/l2tp/`，在 Linux 且启用 `with_gvisor` 时注册完整实现；其他构建条件保留明确的不可用提示。
- 每个认证 PPP 会话使用独立 userspace gVisor 栈，TCP/UDP/DNS 携带认证用户身份进入 sing-box 路由与统计链。
- 保留 IKE peer、L2TP control 和 PPP call 的分离，支持同一 IP/NAT/SA 下的多账号/多 call。
- 新增 `deps/veepin/` 本地维护子集，保留来源、许可证、模块文件和相关回归；使用固定 veepin 版本及本地 replace。
- 保留 DH15/MODP3072 和受限的爱快零秒生命周期兼容，不放宽 PSK 校验、源地址检查及其他算法约束。
- ICMP 使用 `PreMatch` 和支持 ICMP Socket 的出站进行真实转发，不本地伪造 Echo 成功。
- 前端补充 L2TP 入站、用户凭据及管理端连接说明。公共代理订阅不生成 L2TP 凭据/PSK 节点。

### 策略代际与保存协调

- 接入稳定的 access router/DNS 包装器、policy generation 引用及退休资源回收。
- 配置、出站等受支持改动先准备候选策略，再提交数据库并发布；监听器及拨号会话不随纯策略更新直接替换。
- 入站、用户、TLS、端点和服务等变动使用生命周期锁及运行态快照/恢复协调。
- 配额停用和流量重置使用同一协调流程；仅显式 `resetUsage: true` 重置用量，不从过时表单的零计数推断重置。
- 前后端同步采用服务端 `revision` 游标；入站开关使用小型 toggle 请求。
- 移植应用内升级的文件校验、替换和恢复源码，更新源保持参考 fork 的 `bryet/s-ui`。没有修改安装/服务脚本，也没有实际执行升级。

### 订阅与前端配套

- 禁用入站过滤覆盖 raw、Happ、JSON 和 Clash；不删除持久化链接，不按同名 tag 误删 external/sub 链接。
- 补充 GET/HEAD、显式格式与 `Vary: User-Agent` 的一致处理及回归源码。
- 保留/适配 ECH、Gecko、WS 等转换修复、Happ 二维码、WireGuard 空端口数字零、Snell 多地址入口。
- ECH 生成响应有效后再写回，失败保留原值；异步二维码加载防过期结果覆盖。
- 接入参考版简中默认语言和 L2TP 文案、前端表单失败处理及服务端 revision store；没有整体覆盖新版 store 或前端类型定义。

## 3. 针对 v1.6.10 的关键适配

### 入站开关：保留原版 Enable 列

本次不能直接照搬旧 fork 的 `Options.enable` 唯一真值方案。目标 v1.6.10 已有独立 `inbounds.enable` 列，因此保留此列为唯一状态来源，`IsEnabled`/`SetEnabled` 只访问该列。

`database/inbound_compat.go` 在 AutoMigrate 前处理旧定制库：

1. 没有 enable 列时，在事务中加列，将旧 `Options.enable` 导入；没有旧值或为 null 时默认启用，非法旧布尔值报错并回滚。
2. 已有 enable 列时，列值优先；残留旧 metadata 不覆盖列值，并从 Options 移除。
3. 协议字段保持不变；面板 metadata 不发送给 sing-box。
4. 新建/备份保存禁用记录后显式写入 false，避免 GORM `default:true` 将零值改为启用。
5. 备份复制只在内存转换源记录，不修改源 schema 或 Options；目标入站行的复制使用事务，失败不留下部分入站数据。

导入数据库继续沿用原版的验证、迁移、InitDB、失败恢复及 TLS 路径清理流程。此处描述的是代码路径，未操作实际数据库。

### sing-box 1.14.7 的构造和接口

- 保留出站和 DNS 默认 fallback 在构造阶段初始化、`Initialize` 返回错误的新版行为。
- 候选策略在构造出站/DNS 后执行 DNS 规则初始化及 `router.ValidateRuleActions()`，不退回旧的局部手写引用检查。
- 自定义 DNS transport manager 保留依赖排序、缺失依赖及循环依赖检查，同时纳入候选资源作用域。
- 显式实现新增的 `LookupECHPublicName`，通过代际获取和释放转发，避免嵌入接口自动转发绕过代际保护。

### 保留的新版功能

- 保留被路由引用的 outbound/endpoint 的删除和重命名保护。
- 保留数据库恢复时不可加载 TLS 路径清理、`panelMoved`/面板地址反馈及前端重启跟随。
- 保留 main/app 的重启错误处理、面板 IP/SNI/Host 行为。
- 保留 Naive TLS 字段过滤、Ghostlane 二维码、新版 AnyTLS padding 默认与 helper、TUN 新字段、Settings 仅提交变化字段等。

## 4. 版本与依赖

- `config/version` 和前端 package version 保持 **1.6.10**。
- 根模块保持 **Go 1.27.4、sing-box v1.14.7** 及原版全部已声明依赖版本。
- 新增 `github.com/wanan9999/veepin v0.0.0-20261005034428-70e1d01ad0d4`，replace 到 `./deps/veepin`。
- `miekg/dns` 和 `sagernet/gvisor` 因直接导入从 indirect 移至 direct，版本不变。
- 根 `go.sum` 保持原版；新增本地模块的外部导入主要为原版已包含的 x/crypto、x/sys，嵌套模块保留其自己的 go.mod/go.sum。未运行 tidy、模块解析或下载式构建来确认完整模块图。
- 保留原版前端 dependencies、devDependencies、overrides、allowScripts 和所有已解析锁条目，仅补 Node engines 及配套 lock 根 metadata；新增 `.nvmrc` 为 26。

## 5. 本轮实际检查与未执行事项

已执行：

- 固定旧原版/参考 fork/目标新版的源码对照及重叠改动合并。
- 对照写入前 SHA-256 基线：参考目录 770 个基线文件无变化；目标修改无预定清单之外的文件变化。
- 检查 389 个功能/依赖/回归变更文件；其中 335 个 Go 文件经已有 gofmt 解析、格式检查。
- 主仓和前端分别 `git diff --check`；冲突标记、版本字段及 manifest/lock 差异检查。
- 回读关键接口、初始化顺序、关闭路径、开关保存和备份只读转换代码。

**没有执行**：Go 编译、go run、go test、race、vet、模块图解析、前端类型检查/测试/lint/build、漏洞扫描、完整服务启动、数据库迁移演练、真实拨号或在线升级。没有安装编译器或依赖，没有提交、推送或发布。

`gofmt` 能证明 Go 源码可被格式化工具解析，不能证明符号、类型、新依赖 API、运行时并发或协议兼容正确。新增及迁移的回归源码不等于已通过测试。

详细功能文件摘要见 `L2TP_PORT_1.6.10_FILES.tsv`；摘要清单不包含本说明和清单自身，避免自引用。它记录原版目标文件摘要（新增文件为 `-`）及最终源码摘要，便于后续核对，并不是可独立应用的补丁。

## 6. 仍需后续验收的边界

- 默认 `/24` 池预留网络、广播、网关，最多 **253 个客户端地址**，不能据此宣称支持并验收了 254 用户。
- 修改 L2TP 用户列表仍可能重建该入站并打断其会话，不是原地无损用户更新。
- ICMP 不走现有 TCP/UDP 面板计费路径；不支持固定地址隧道出站的 ICMP 转发或 IPv6 转发。
- 策略热更新仍有配置限制：TUN、Endpoint、Service、provider、部分原生引用、NTP、cache 等场景可能要求停核保存。
- 数据库 commit 后若策略 publish 自身失败，不能宣称数据库会自动回滚；已断开的业务连接/拨号会话也不能由快照恢复。
- ECH 手动 inline config 的非空检测不等于全面格式验证。
- 爱快 3.7.14、多 PPP call、长时间 rekey、真实 ICMP/路由/配额以及应用内升级恢复，需要隔离环境和实机验收。

获准运行验证后，应先按现有 `build-tags.sh` 的 profile/ldflags 配对检查根 Go 模块，再单独检查嵌套 veepin 模块；前端由用户自行进行类型检查和构建。之后才能生成嵌入资源和最终二进制。部署容器若未复制本地依赖目录需单独适配，但 Docker/部署文件不属于本次修改范围。
