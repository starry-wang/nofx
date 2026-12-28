# Starry Quant Lab：同步 NOFX 与本机切换记录

2026-12-28 修改版，基于 [NoFxAiOS/nofx](https://github.com/NoFxAiOS/nofx/commit/2edc4b5)。保留上游作者、版权及许可声明，整个修改版按 [GNU AGPL v3](../LICENSE) 提供，不附带担保。修改包括日线模拟与跟踪、MCP/Skill、工具轨迹、旧账号 OTP 兼容、研究模式及前端适配。不是上游官方发行。

## 代码合并不能代替升级验收

原版 `98ebe1c` 标为 `starry-pre-sync-20261228`。在单独 worktree 合并官方 dev，保留双亲，检查旧分支提交均可达。431 个上游独有提交、27 个冲突文件，核心变化是 decision → kernel、SQLite 访问改为 GORM、前端路由和登录重构。用 `git diff upstream/dev HEAD` 复核自研改动，勿直接覆盖旧目录。

用 Go 1.26.10 或兼容新版，SQLite 需 CGO 和 C 编译器。`go build -o starry .`，`go test ./api ./store ./kernel ./mcp ./paper ./toolbridge`。在 web 目录以 Node 22+ 执行 `npm ci --legacy-peer-deps --ignore-scripts`、`npm run build`。不分发未获授权的图表库；没有子模块时使用降级构建，Frontier 高级图表不可用。旧回测、AI 辩论和旧预览界面不在新版中，日线研究使用 `/paper`。新版默认 AI 流程面向 Claw402，不能据此认定所有自有模型均可直接使用。规则模拟不需要钱包。禁止用真实交易或扣费验证升级。

## 数据与切换

1. 先检查交易员、订单及其他写入进程。用 SQLite 在线备份创建受限副本，单独保管原配置及密钥。不要复制运行中的裸数据库文件，不要上传任何运行数据。生产原库不直接做自动建表迁移。
2. 本次旧库副本直接迁移报 `NOT NULL constraint failed: users__temp.email`。失败副本不可继续使用。指定全新 `DB_PATH`，`DB_TYPE=sqlite API_SERVER_PORT=18080 NOFX_API_BIND_ADDRESS=127.0.0.1 STARRY_RESEARCH_ONLY=1` 启动新版建表后停止，离线导入。
3. 逐表盘点非空表，本次只有 users、strategies、system_config。显式映射共有字段，保留原用户 ID、密码哈希、已绑定 OTP、时间、策略归属、配置和安装标识；新增权限不放宽。若存在其他非空表、交易员、已加密凭据或历史订单，暂停并另外设计映射，绝不能直接套用这份范围。逐字段比对仅输出一致性结果，检查 `PRAGMA integrity_check`。不要把原账号的 OTP 或口令写进测试。
4. 独立端口启动副本，前端 `STARRY_PREVIEW=1 npm run dev -- --port 13000 --strictPort`。验证 health、config、旧账号 OTP 测试和日线接口。新库初始化采用上游 setup token，不能照旧按开放注册流程操作。完整模式 `STARRY_RESEARCH_ONLY=0` 仅用于已确认不会自动启动交易员的环境。正式切换前停旧写入，复核快照无变化；指定新版独立 DB_PATH，移除预览标志，切回 8080/3000。不要将开发服务器公开到互联网。
5. 回退时先停新服务，备份新库及新增记录，使用旧标签、原配置和未迁移的旧库整体重启。旧程序不得直接打开新库。切换后新增数据不会自动回流，需单独核对。

## 发布检查

本版[对应源代码和构建说明](https://github.com/starry-wang/nofx/tree/starry-sync-20261228)公开免费提供。网络用户可从页面源码链接获取。后续修改及部署时同步更新日期、修改说明、可见链接和精确版本标签，保留完整对应源代码、构建与安装脚本、原作者声明和许可证。第三方组件另核其许可，勿将私有子模块、账号数据、密钥或账本放进发布包。此次为本机原生升级，非 Docker 或公网环境验收。
