# Starry Quant Lab · Linux 单机部署

**主库是 SQLite。** 本分叉 `main.go:43–56` 使用 `data/data.db` 或首个命令行参数，`store/store.go:38` 调用 `sql.Open("sqlite", dbPath)`。设置 `DB_TYPE=postgres` 无法切换主库。下文 PostgreSQL 仅是可选、独立的统计副本。

## 首次部署（全新库，不带交易凭据）

使用独立非 root 用户，需 Docker Engine + BuildKit、Compose v2.24+、Python 3.10+、OpenSSL、curl。用干净、固定提交的仓库构建，避免把本地资料带入镜像。以下命令均在 `deploy/starry/` 执行。

```sh
python3 -B -m unittest -v test_ops
python3 ops.py init                 # 只执行一次；拒绝覆盖现有配置与数据
docker compose config --quiet
REGISTRATION_ENABLED=true docker compose up -d --wait --build
curl -fsS http://127.0.0.1:8980/api/health
curl -fsS http://127.0.0.1:8980/strategy -o /dev/null
for feed in okx panews tech kr; do curl -fsS "http://127.0.0.1:8980/pulse/$feed" -o /dev/null || break; done
```

仅在受控主机上开放第一次注册；从自己的电脑 `ssh -N -L 8980:127.0.0.1:8980 user@server`，访问 `http://127.0.0.1:8980`，注册首个账号后立即在服务器执行 `docker compose up -d --wait --force-recreate api` 关闭注册。检查 `/api/config` 和重新登录。只发布回环地址，禁止直接把 API、数据库或当前 HTTP 服务暴露到公网。对外部署前需额外 HTTPS 网关、限流、认证审计、可用性监控及提供运行版本对应源码。系统具有实盘功能，不要导入真实交易密钥。

- `web` 提供静态资源和 SPA 回退，Caddy 转发 `/api/*` 至 `api`，`/pulse/*` 至 `pulse`；后者复用 `web/publicFeeds.ts` 固定四路源及缓存。`pulse` 不可用时单独查看 `docker compose logs --tail=80 pulse` 和外网访问情况。
- `api` 仅单实例，不横向扩展、不把 SQLite 放 NFS。`state/app/` 持久化数据、日志及应用 `.env`。官方 Oracle 端点可走 HTTPS，容器内回环不等于宿主机。
- 部署前单独加密保管 `state/app/.env`（含 RSA、数据密钥、JWT）、部署 `.env` 和 `state/pg`，不可随代码上传。密钥遗失会影响历史配置解密。`docker compose down` 不删除绑定目录；不要使用 `down -v`。升级先备份，再在对应提交运行 `docker compose up -d --wait --build`。

## 验证备份与恢复

```sh
python3 ops.py backup       # SQLite 在线备份，输出快照路径和决策记录数
SNAP=state/backups/实际文件名.db
python3 ops.py verify "$SNAP"
python3 ops.py restore "$SNAP" state/drill/data.db
python3 ops.py verify state/drill/data.db
```

核对 `integrity_check` 与记录数，对副本做加密异机留存。若备份中含运行中交易员，恢复会被拒绝：原程序启动会自动恢复交易。先在 UI 停止交易员并确认无挂单及外部风险，再重新备份。正式恢复前停止所有写入（`docker compose down`），把原 `state/app/data` **整个目录**留作回滚，换用空目录，将上面 restore 的输出改为 `state/app/data/data.db`，确保持有配套原密钥及正确 UID/GID。验证后再启动同版本，检查健康、登录和决策记录。失败先停机，恢复原目录与版本。脚本不会覆盖目标或自动启动应用；每轮演练使用新路径。

## 可选：PostgreSQL 17 聚合报表

```sh
docker compose --profile analytics up -d --wait reports
python3 ops.py sync
docker compose --profile analytics exec -T reports sh -c 'PGPASSWORD="$(cat /run/secrets/reader)" psql -h 127.0.0.1 -U starry_reader -d starry -c "SHOW transaction_read_only" -c "TABLE public.decision_daily"'
```

手动全量快照：只读打开 SQLite，按 UTC 日期汇总所有账号的决策次数、成功次数和平均请求毫秒，不复制原始输入输出、凭据或账号标识。每次以事务替换 `decision_daily`；重复执行不累加。适合管理员汇总，**不是**面向租户的明细接口或实时同步。同步使用容器内 postgres 管理连接，外部分析客户端只能使用 `starry_reader`（仅 SELECT），需在受控 `starry_reporting` 内部网络中，不发布 5432。首次初始化脚本仅在 PG 空卷执行。报表可由 SQLite 重建，不能用于恢复主库。
