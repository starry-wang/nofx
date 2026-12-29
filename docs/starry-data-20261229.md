# Starry 公开数据研究 · 2026-12-29

[NOFX 修改版源码](https://github.com/starry-wang/nofx/tree/starry-data-20261229)，保留上游作者和 [AGPL-3.0](../LICENSE)。构建参考 [升级手册](starry-upgrade-20261228.md)。

## 使用与设计
登录 `/data`，选择 OKX 或 Binance 的 BTC/ETH USDT 永续。公开 API → 统一快照 → 研究记录 / 实时策略提示。数据不作为下单报价，不注入历史回测。读数含时间、窗口、单位；短缓存，缺失不补零，不切换供应商。主动成交净额是上一完整小时主动买卖成交额之差，不是链上充值提现。资金费率不能与 Oracle 年化指标直接相减。

旧 CoinPool 不会自动映射成 AI500。选择来源后创建新的私有未激活 BTC/ETH 模板，不覆盖旧规则，不启动交易。公开策略的市场补充数据不等同于执行市场；专有排名和胜率地图不伪造。NOFXOS、Vergex 的商业数据出口默认关闭，只有显式设置 STARRY_PAID_DATA=1 才允许，模型调用费用另计。

可选 Digital Oracle 的 BTC 环境快照；ETH 研究也只作为 BTC 背景。无模型时仅保存快照。指定本人直连模型须确认次数：基础一次；对照两次，用相同交易所快照，第二次添加 Oracle。不会自动重试。按账号读取最近 30 条，非收益回测，不能证明增量收益。记录保存在本机数据库，注意限制备份访问。

## 验收
`STARRY_PAID_DATA=0 CHECK_STUDY=1 CHECK_PUBLICDATA=1 go test ./api ./kernel ./provider/publicdata ./provider/nofxos ./provider/vergex ./provider/paidgate ./paper ./store -count=1`。公开端点为实时测试；付费拦截、模型对照使用替身。前端在 web 下 `npx vitest run DataPage ModelsPage PaperLab`、`npm run build`。本机沿用原端口、完整模式及独立 SQLite 库。回退先停写备份，使用上一标签 starry-direct-20261229 及兼容快照，核对升级后的新增数据。
