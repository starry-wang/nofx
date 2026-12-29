# Starry · 模型直连与研究引擎对照（2026-12-29）

NOFX 修改版，保留 [AGPL-3.0](../LICENSE) 与原作者声明。[本次版本源码](https://github.com/starry-wang/nofx/tree/starry-direct-20261229)。本次只对照外部项目，不复制其代码。构建参考[升级记录](starry-upgrade-20261228.md)。

登录 `/models`，选择 Chat Completions、Responses 或 Anthropic Messages，填写配置名、模型 ID、API Key 和 HTTPS 基地址，例如 `https://gateway.example.com/v1`。不要填写末尾的 `/chat/completions`、`/responses` 或 `/messages`。不支持任意内网或回环地址；不要关闭网络校验。可创建同协议多实例，改地址需重填密钥。保存后手动测试可能产生供应商费用。到 `/paper` 新建回放时再选择模型。未实测企业网关，三协议由 TLS 模拟端点验证；流输出为整段回调，不代表兼容所有厂商的扩展字段。直连失败不转 Claw402；专属商业数据、钱包引导不是自有模型能力。多实例自动启动有歧义时不猜测。

## 先 Fork 后评估

OKX BTC-USDT UTC 已闭合日线 2023-06-13 至 2026-12-28，200 天预热，2023-12-30 起 1095 日。CSV SHA256 `117ea7204a0ce67a0d42c43901d60663bcb91aaaa4f721973801b87562dd95dc`。昨日收盘严格大于含昨日的 200 日均线则次开全仓，否则空仓。初始 10000，手续费单边 10bp，滑点单边 5bp，日收净值回撤。对照时不启用永久回撤锁。

- [QuantDinger d942475](https://github.com/starry-wang/QuantDinger/tree/d942475)：外部信号 + 官方 MultiAssetDataPortal、MultiAssetSimulationBroker。策略沙箱在 macOS 无法施加内存限制，未绕过。模型设置及 LiteLLM 的 49 项测试通过，未证明完整原生三协议。
- [Hyper Alpha Arena 2b5c064](https://github.com/starry-wang/Hyper-Alpha-Arena/tree/2b5c064)：注入 CSV，走程序回测事件循环及虚拟账户。看期末权益而不是毛利字段。离线请求构造支持 Chat、Messages；Responses 路径被追加了 Chat 后缀。
- [OctoBot 55dbd2f](https://github.com/starry-wang/OctoBot/tree/55dbd2f)：外部信号及成交，官方 SpotPortfolio 冻结和更新账本，另有 17 项模拟相关测试通过。源码中 Responses 有条件启用，未核实原生 Messages。

三者模块对照均为 15340.59、最大回撤 31.97%，不能据此判定三套产品等价。Starry 关闭回撤锁的隔离对照同值；保留默认 15% 触发、下一期开盘退出并持有现金时为 9379.18，最大回撤 15.85%。不改默认风控，不据此推断未来。无 Docker 全栈、长期在线、真实模型付费或实盘验证。建议保留当前系统，优先验证真实模型并研究回撤锁退出后的行为。
