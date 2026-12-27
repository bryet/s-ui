## 当前总目标与验收标准

继续审查和修复 s-ui 的工程可靠性风险，先用隔离回归验证数据库恢复、定时任务和流量计数在失败或重启时的行为，验收要求已确认问题有针对性测试、现有功能保持兼容、项目标签下的全仓测试与构建通过，并明确未实测的边界。

触发原因为自动交接预警，首次实测达到 80 次模型调用、175,205 tokens。用户最后要求“继续直到交接”。初次接手时仓库内没有 HANDOFF.md，本记录是本任务的首次交接。工作区为 /root/repos/s-ui，起点为本地 main 的 b67f7d54，交接提交由旧会话在写入本文件后进行。

## 已完成改动清单

- `service/update.go`、`service/upgrade.go`、`service/update_test.go` 统一指向 bryet/s-ui，精确核对版本与发布文件。面板只在标准 systemd 安装上原地更新，先校验并暂存再调度同版本安装脚本。调度失败保留旧程序，安装器在停服前退出并清理暂存目录后允许重试。
- `install.sh`、`s-ui.sh`、`tests/test_install.py` 修正架构选择和失败退出。停服前检查包、校验和和程序版本，安装互斥，停服后备份旧文件、数据库与伴随文件，保留原 systemd 单元。迁移或健康检查失败会报告失败并保留恢复材料。新装使用随机管理员密码，先在隔离目录完成初始化。管理脚本不再把下载失败当成功。
- `.github/workflows/release-build.yml` 在打包前运行安装测试，归档加入 install.sh，发布版本经链接参数注入。`config/config.go`、`service/setting.go`、`cmd/migration/main.go`、`cmd/migration/migrate_db_test.go`、`database/import_tls_test.go` 分开 GetVersion 和 GetSchemaVersion。首个 L2TP 工作流在 1.6.11 基础上把默认标签 latest 写进 version，历史 latest 按该基线迁移，避免重复改写 TLS 配置。其他任意旧自定义标签未推断其实际数据库版本。
- `docker-compose.yml`、`frontend/src/layouts/modals/Update.vue`、`frontend/src/locales/{en,fa,ru,vi,zhcn,zhtw}.ts` 改为本地源码构建镜像并更新六种语言的提示。`README.md` 更新部署、备份、恢复说明和测试命令。
- `cmd/backup.go`、`cmd/backup_test.go`、`cmd/cmd.go` 处理备份错误退出、标准输出、拒绝源库和伴随文件冲突、同目录 0600 临时文件同步写入及原子更名。
- `database/backup.go`、`database/schema.go`、`database/backup_test.go`、`database/import_tls_test.go` 以只读方式附加源库，在一个事务内按目标列逐表复制，避免 SQL 变量超限和 ORM 对零值的改写。备份与恢复之间使用 backupMu，导入使用独立临时目录、唯一回退文件，核对 WAL 检查点和连接关闭后的伴随文件。此锁没有覆盖普通业务访问。
- 预警前最后一步只读检查了 `app/app.go`、`cronjob/cronJob.go`、`cronjob/statsJob.go`、`service/stats.go`、`service/stats_test.go`、`database/db.go` 和 `api/apiService.go`。这些文件没有改动，下节中的并发事项没有实测或修复。

## 已运行验证与真实结果

- 隔离环境为 Linux arm64、Go 1.27.5、CGO_ENABLED=1、GOMAXPROCS=2、Node 26。缓存和日志在忽略路径 `.cache/verify/`，其中 `build` 是 GOCACHE，`modules` 是 GOMODCACHE，`tmp` 是 GOTMPDIR 和 TMPDIR，`gopath` 是 GOPATH，GOWORK=off。复用这些目录可节省时间，系统 /tmp 空间较紧。前端依赖与产物在忽略目录 frontend/node_modules、frontend/dist、web/html。
- 最终以 `. ./build-tags.sh`、`TAGS=$(tags_for test)`、`LDFLAGS=$(ldflags_for test)` 执行 `go test -mod=readonly -count=1 -tags "$TAGS" -ldflags "$LDFLAGS" -skip '^TestSessionStackICMPRealPingPort$' -json ./...`，25 个有测试的包通过，17 个包无测试，含子测试 1,167 项通过，无失败。真实 ICMP 用例按 README 显式排除。日志为 `.cache/verify/backup-go-test.jsonl`。同标签 go vet -mod=readonly ./... 及 go build -mod=readonly main.go 均通过。git diff --check 和改动 Go 文件的 gofmt 检查通过。初次并行编译与源码变更重叠出现 `undefined: config.GetSchemaVersion`，完整重编已通过。
- `npm ci --prefix frontend`、`npm test --prefix frontend`、`npm run lint --prefix frontend`、`npm run build --prefix frontend` 均通过，8 个测试文件 158 项通过，已复制产物到 web/html。两份 Bash 脚本语法检查和 `python3 tests/test_install.py` 的 17 项隔离测试通过。初次测试暴露 armv5tel 未识别和测试目录创建遗漏，均已修复。
- 从工作流提取打包和校验命令，用实际 ARM64 程序、模拟下载和 systemd、本地回环监听器验证了安装、命令行升级、后台安装阶段和 SQLite 原库及备份 quick_check。测试注入面板版本 1.6.12，数据库保持 1.6.11，没有对外发布。最后备份改动后再次构建的程序显示 1.6.11。
- 原程序缺参数或写入错误返回 0，源库缺失会初始化空库，允许覆盖源库，12,000 条统计报 `backup failed: backing up stats: too many SQL variables`。修复后 `go test` 针对 database、cmd 的回归和 `.cache/verify/cli-check.py` 实际二进制检查通过，验证大表、停用状态、输出权限、标准输出、排除表、保留旧文件、忙检查点和连续恢复等。未验证真实断电、全量 -race、正式 systemd、Docker 容器、跨架构发布、实际爱快设备及真实网络 ICMP。

## 未完成事项与下一步第一条指令

1. 先执行 `git status --short --branch && git log -2 --oneline && sed -n '32,161p' service/stats.go && cat service/stats_test.go cronjob/statsJob.go cronjob/cronJob.go`。聚焦 SaveStats 的事务错误和重试。该方法返回未命名 error，defer 内的 tx.Commit().Error 只修改局部 err，可能使调用方收到 nil，尽管批次回到 pendingStats。用隔离测试模拟提交失败，验证错误向上传递、重试只计一次、没有丢失待保存流量，检查 Begin 失败及并发重叠行为。只读发现，尚未通过故障注入确认。
2. 核对 `api/apiService.go` 的 ImportDb、`database/backup.go` 的 importDB/SendSighup、`database/db.go` 的 OpenDB/GetDB、`app/app.go` 的 Stop/RestartApp 与 cron 的先后顺序。当前先替换数据库再延迟 3 秒发 SIGHUP，cronJob.Stop 忽略 cron.Stop 返回的等待上下文。验证恢复期间在途业务、旧定时任务和待重试计数是否可能落入新库，特别注意同名客户端。考虑用可控的同步点及隔离 -race 测试复现后再修改，不要只在重启时等待就宣布覆盖了导入期间。
3. 完成上述审查后复验相关测试、完整标签测试、构建与 vet，按需再核对到期停用和流量重置、L2TP 热更新资源释放。汇报已验证项和剩余边界。后台会话按根 AGENTS.md 交由调度器处理提交及结束。

## 关键约束与已排雷结论

- 首批命令按本仓库 AGENTS.md 只统计当前线程用量。后台会话不自行暂存、提交、启动脚本或等待下一轮，遵守至少 16 次有效调度和预警交接规则。不得推送或切换分支。
- 原有未跟踪文件为 `AGENTS.md`、`scripts/continue-handoff.sh`、`scripts/handoff.py`、`scripts/test_handoff.py`，保留原样，勿纳入任务的提交清单。测试、缓存和日志不用提交。不读取其他仓库的交接记录。
- 只用隔离测试数据库和模拟服务验证工程可靠性。不要在真实主机执行安装、停服、迁移或重写数据库。迁移开始后不要自动以旧库覆盖新写入。面板监听检查仅说明端口可连接，不能作为协议运行健康或真实部署验收。
- 备份仍需将最终 SQLite 文件读入内存。backupMu 只保护本进程面板备份与恢复的互斥，不能替代对业务写入和全局连接池生命周期的验证。避免将没有实际复现的并发后果写成已发生的数据丢失。
