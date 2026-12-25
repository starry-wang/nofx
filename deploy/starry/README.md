# Starry Quant Lab · Linux 单机部署

**主库是 SQLite。** 本分叉 `main.go:43–56` 使用 `data/data.db` 或首个命令行参数，`store/store.go:38` 调用 `sql.Open("sqlite", dbPath)`。设置 `DB_TYPE=postgres` 无法切换主库。下文 PostgreSQL 仅是可选、独立的统计副本。

## 运行边界

本部署包的镜像和 Compose 均固定 `STARRY_RESEARCH_ONLY=1`。后端不加载或自动恢复交易员，不启动交易所持仓同步，不提供交易员、交易所配置、下单、平仓、辩论执行、第三方工具直接调用和旧版回测等 API。保留账户认证、模型配置、策略编辑与预览、扩展模板、模拟研究、币安现货测试网验单。测试网验单不撮合，模型调用仍可能计费；研究模式不等于断网。某些上游界面仍可能显示不可用的操作。请勿导入任何实盘凭据。

从源码直接运行时 **必须显式设置 `STARRY_RESEARCH_ONLY=1`**：未设置或为 `0` 时为上游兼容模式，已有交易员可能自动恢复。研究模式不会替你取消交易所既有订单或清除数据库里的自动启动标记。升级前先确认没有真实持仓、挂单、运行中的交易员或其他服务实例。本包不支持实盘升级或实盘恢复。

## 首次部署（全新库，不带交易凭据）

使用独立非 root 用户，需 Docker Engine + BuildKit、Compose v2.24+、Python 3.10+、OpenSSL、curl。用干净、固定提交的仓库构建，避免把本地资料带入镜像。以下命令均在 `deploy/starry/` 执行。

```sh
python3 -B -m unittest -v test_ops
python3 ops.py init                 # 只执行一次；拒绝覆盖现有配置与数据
docker compose config --quiet
REGISTRATION_ENABLED=true docker compose up -d --wait --build
curl -fsS http://127.0.0.1:8980/api/health
curl -fsS http://127.0.0.1:8980/api/config | python3 -c 'import json,sys; assert json.load(sys.stdin)["research_only"] is True'
curl -fsS http://127.0.0.1:8980/paper -o /dev/null
for feed in okx panews tech kr; do curl -fsS "http://127.0.0.1:8980/pulse/$feed" -o /dev/null || break; done
```

仅在受控主机上开放第一次注册；从自己的电脑 `ssh -N -L 8980:127.0.0.1:8980 user@server`，访问 `http://127.0.0.1:8980`，注册首个账号后立即在服务器执行 `docker compose up -d --wait --force-recreate api` 关闭注册。检查 `/api/config` 和重新登录。只发布回环地址，禁止直接把 API、数据库或当前 HTTP 服务暴露到公网。对外部署前需额外 HTTPS 网关、限流、认证审计、可用性监控及提供运行版本对应源码。系统具有实盘功能，不要导入真实交易密钥。

- `web` 提供静态资源和 SPA 回退，Caddy 转发 `/api/*` 至 `api`，`/pulse/*` 至 `pulse`；后者复用 `web/publicFeeds.ts` 固定四路源及缓存。`pulse` 不可用时单独查看 `docker compose logs --tail=80 pulse` 和外网访问情况。
- `api` 仅单实例，不横向扩展、不把 SQLite 放 NFS。`state/app/` 持久化数据、日志及应用 `.env`。容器内回环不等于宿主机。
- 部署前单独加密保管 `state/app/.env`（含 RSA、数据密钥、JWT）、部署 `.env` 和 `state/pg`，不可随代码上传。密钥遗失会影响历史配置解密。`docker compose down` 不删除绑定目录；不要使用 `down -v`。升级先备份，再在对应提交运行 `docker compose up -d --wait --build`。

## 首次使用与跨日验收

登录 `/paper`，确认顶部「仅研究」。创建 BTC-USDT、365 日、无模型的回放，跑完后选一条规则开始跟踪。新账户有独立的 10,000 虚拟资金；持有基准只买一次，策略会再平衡，策略回撤达到 15% 后下一期开盘退出锁定，不保证最大损失。历史表现不预测未来。

- 关闭浏览器，15–30 分钟后重开、刷新，查看最近检查时间。`docker compose restart api` 后账户应仍在且同日不会重复结算。
- 创建日不参与。比如 UTC 25 日创建，26 日为第一个完整模拟日，27 日 UTC 00:00（北京时间 08:00）后检查 26 日的首条记录。比较日期、流水与净值。首次结算前不要判断是否成功跨日。
- 这不是实时撮合。后台每 15 分钟检查，按已闭合日线补记（最多遗漏 1095 日），按前收信号、次日开盘参考价、固定费用滑点算账。无新日线时不写交易。检查时间停滞先排查服务；行情缺失检查服务器到 OKX 的网络、时钟和接口。永久停止后不再更新。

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
