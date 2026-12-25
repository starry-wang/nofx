import { useState, useEffect, type FormEvent } from 'react'
import {
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
  CartesianGrid,
} from 'recharts'
import { useAuth } from '../contexts/AuthContext'

const labels = {
  hold: '持有基准',
  ma200: '均线趋势',
  momentum: '动量',
  ai: '纯 AI',
  hybrid: '混合策略',
}
const colors = {
  hold: '#9baabd',
  ma200: '#f0b90b',
  momentum: '#27c2c9',
  ai: '#be9bff',
  hybrid: '#fa8763',
}
type Mode = keyof typeof labels
type Entry = {
  day: string
  nav: number
  trade: number
  cost: number
  target: number
  aicost: number
  reason: string
}
type Account = {
  mode: Mode
  cash: number
  qty: number
  nav: number
  peak: number
  dd: number
  cost: number
  aicost: number
  halt: boolean
  history: Entry[]
}
type Run = {
  id: string
  version: number
  engine?: string
  days?: number
  start?: string
  follow?: boolean
  stopped?: boolean
  checked?: string
  warning?: string
  rule?: string
  parent?: string
  name: string
  symbol: string
  cap: number
  fee: number
  slip: number
  model: string
  cost: number
  day: string
  remaining: number
  accounts: Account[]
}
type Model = { id: string; name: string }
const money = (n: number) =>
  n.toLocaleString('en-US', {
    maximumFractionDigits: 4,
    minimumFractionDigits: 2,
  })
const pct = (n: number) => (n * 100).toFixed(2) + '%'
const panel = 'rounded-xl border border-[#2b3139] bg-[#12161c] p-4 sm:p-5'
const input =
  'rounded-lg border border-[#363c46] bg-[#0b0e11] text-[#eaecef] py-2 px-3 max-w-full'
const button =
  'rounded-lg bg-[#f0b90b] px-4 py-2 text-sm font-semibold text-black disabled:opacity-40'
const muted = 'text-xs text-[#929eae] leading-5'
const tone = (n: number) =>
  n < 0 ? 'text-[#f6465d]' : n > 0 ? 'text-[#0ecb81]' : ''

export function rolling(values: number[], baseline: number[]) {
  const v = [10000, ...values],
    b = [10000, ...baseline]
  if (v.length < 31 || b.length !== v.length) return null
  const returns = v.slice(30).map((n, i) => n / v[i] - 1)
  const wins = returns.filter((r, i) => r > b[i + 30] / b[i] - 1).length
  return {
    count: returns.length,
    rate: wins / returns.length,
    worst: Math.min(...returns),
  }
}

function Results({ run }: { run: Run }) {
  const [mode, setMode] = useState<Mode>('hold'),
    [traded, filter] = useState(false)
  const accounts = run.accounts.map((a) => ({ ...a, history: a.history || [] }))
  const base = accounts.find((a) => a.mode === 'hold')!,
    selected = accounts.find((a) => a.mode === mode) || base
  const points = [
    {
      day: '起始',
      ...Object.fromEntries(accounts.map((a) => [a.mode, 10000])),
    },
    ...base.history.map((h, i) => ({
      day: h.day,
      ...Object.fromEntries(accounts.map((a) => [a.mode, a.history[i]?.nav])),
    })),
  ]
  const ledger = selected.history
    .filter((h) => !traded || Math.abs(h.trade) > 1e-6)
    .reverse()
  const table =
    'w-full whitespace-nowrap text-right text-sm [&_td]:px-3 [&_th]:px-3 [&_td]:py-3 [&_th]:py-2 [&_th]:font-normal [&_th]:text-[#929eae] [&_tr]:border-b [&_tr]:border-[#252c36]'
  return (
    <>
      <section className={panel}>
        <div className="flex flex-wrap gap-3 items-center justify-between mb-4">
          <h2 className="font-semibold">净值对比 · USDT</h2>
          <div className="flex gap-4 flex-wrap text-xs">
            {accounts.map((a) => (
              <span key={a.mode} style={{ color: colors[a.mode] }}>
                ● {labels[a.mode]}
              </span>
            ))}
          </div>
        </div>
        {points.length === 1 ? (
          <p className="py-10 text-center text-[#929eae]">
            {run.follow
              ? run.stopped
                ? '停止前没有结算记录。'
                : '等待首个 UTC 记账日收盘后自动结算。'
              : '各组已独立建账，推进首日后展示净值曲线。'}
          </p>
        ) : (
          <div className="h-64">
            <ResponsiveContainer width="100%" height="100%">
              <LineChart data={points}>
                <CartesianGrid vertical={false} stroke="#27303a" />
                <XAxis
                  dataKey="day"
                  minTickGap={35}
                  stroke="#8491a2"
                  fontSize={11}
                />
                <YAxis
                  width={65}
                  domain={['auto', 'auto']}
                  stroke="#8491a2"
                  fontSize={11}
                />
                <Tooltip
                  contentStyle={{
                    background: '#151b23',
                    borderColor: '#333e4a',
                  }}
                  formatter={(v) => money(Number(v))}
                />
                {accounts.map((a) => (
                  <Line
                    key={a.mode}
                    type="linear"
                    name={labels[a.mode]}
                    dataKey={a.mode}
                    dot={false}
                    isAnimationActive={false}
                    strokeWidth={2}
                    stroke={colors[a.mode]}
                  />
                ))}
              </LineChart>
            </ResponsiveContainer>
          </div>
        )}
        <div className="overflow-x-auto mt-4">
          <table className={table}>
            <thead>
              <tr>
                {[
                  '净值排名',
                  '净值',
                  '累计收益',
                  '当前回撤',
                  '交易成本',
                  '模型估算费',
                  '30 日胜基准',
                  '最差 30 日',
                ].map((k) => (
                  <th key={k}>{k}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {[...accounts]
                .sort((a, b) => b.nav - a.nav)
                .map((a, i) => {
                  const roll = rolling(
                    a.history.map((h) => h.nav),
                    base.history.map((h) => h.nav)
                  )
                  return (
                    <tr key={a.mode}>
                      <td className="text-left">
                        <button
                          onClick={() => setMode(a.mode)}
                          style={{ color: colors[a.mode] }}
                        >
                          {i + 1}　{labels[a.mode]}
                        </button>
                        {a.halt && (
                          <span className="text-red-400"> · 已停机</span>
                        )}
                      </td>
                      <td>{money(a.nav)}</td>
                      <td className={tone(a.nav - 10000)}>
                        {pct(a.nav / 10000 - 1)}
                      </td>
                      <td>{pct(a.nav / a.peak - 1)}</td>
                      <td>{money(a.cost)}</td>
                      <td>{money(a.aicost)}</td>
                      <td>
                        {roll && a.mode !== 'hold' ? pct(roll.rate) : '—'}
                      </td>
                      <td>{roll ? pct(roll.worst) : '—'}</td>
                    </tr>
                  )
                })}
            </tbody>
          </table>
        </div>
        <p className={muted + ' mt-3'}>
          {base.history.length < 30
            ? '不足 30 日，暂不计算窗口统计。'
            : `${base.history.length - 29} 个 30 日窗口中，统计同期净值涨幅严格高于基准的比例。相邻窗口重叠，并非独立样本，不代表未来胜率。`}{' '}
          触及 15% 回撤，非基准组下一期开盘模拟退出；跳空可能扩大损失。
        </p>
      </section>
      <section className={panel}>
        <div className="flex flex-wrap items-center gap-3">
          <h2 className="font-semibold">决策流水</h2>
          <select
            className={input}
            aria-label="选择流水账户"
            value={selected.mode}
            onChange={(e) => setMode(e.target.value as Mode)}
          >
            {accounts.map((a) => (
              <option key={a.mode} value={a.mode}>
                {labels[a.mode]}
              </option>
            ))}
          </select>
          <label>
            <input
              type="checkbox"
              checked={traded}
              onChange={(e) => filter(e.target.checked)}
            />{' '}
            仅成交
          </label>
          <span className="ml-auto text-[#adb8c9]">
            现金 {money(selected.cash)} · 持仓 {selected.qty.toFixed(6)}{' '}
            {run.symbol.split('-')[0]}
          </span>
        </div>
        <div className="max-h-96 overflow-auto mt-3">
          <table className={table}>
            <thead>
              <tr>
                {[
                  '日期',
                  '净值',
                  '目标',
                  '成交额',
                  '交易成本',
                  '模型费',
                  '决策依据',
                ].map((t) => (
                  <th key={t}>{t}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {ledger.map((r) => (
                <tr key={r.day}>
                  <td>{r.day}</td>
                  <td>{money(r.nav)}</td>
                  <td>{pct(r.target)}</td>
                  <td className={tone(r.trade)}>
                    {Math.abs(r.trade) < 1e-6
                      ? '—'
                      : (r.trade > 0 ? '买 ' : '卖 ') +
                        money(Math.abs(r.trade))}
                  </td>
                  <td>{money(r.cost)}</td>
                  <td>{money(r.aicost)}</td>
                  <td className="whitespace-normal break-words text-left min-w-48">
                    {r.reason}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {!ledger.length && (
            <p className="text-center p-4 text-gray-400">暂无符合条件的记录</p>
          )}
        </div>
      </section>
    </>
  )
}

async function request(token: string, path = '', body?: unknown) {
  const res = await fetch(
    (import.meta.env.VITE_API_BASE || '') + '/api/paper' + path,
    {
      method: body ? 'POST' : 'GET',
      headers: {
        Authorization: 'Bearer ' + token,
        'Content-Type': 'application/json',
      },
      body: body ? JSON.stringify(body) : undefined,
    }
  )
  const data = await res.json()
  if (!res.ok || data.error)
    throw Error(data.error || '请求失败，请刷新核对状态')
  return data
}
export default function PaperLab() {
  const { token } = useAuth()
  return token ? <Workspace key={token} token={token} /> : null
}
function Workspace({ token }: { token: string }) {
  const [runs, setRuns] = useState<Run[]>([]),
    [models, setModels] = useState<Model[]>([]),
    [id, select] = useState(''),
    [model, choose] = useState(''),
    [revision, refresh] = useState(0),
    [busy, lock] = useState(true),
    [error, warn] = useState(''),
    [creating, create] = useState(false)
  const active = runs.find((r) => r.id === id) || runs[0]
  const source = active?.parent && runs.find((r) => r.id === active.parent)
  useEffect(() => {
    let alive = true
    lock(true)
    warn('')
    request(token)
      .then((data) => {
        if (alive) {
          setModels(data.models || [])
          setRuns(data.runs || [])
          create(!data.runs?.length)
        }
      })
      .catch((e) => {
        if (alive) warn(e.message)
      })
      .finally(() => {
        if (alive) lock(false)
      })
    return () => {
      alive = false
    }
  }, [token, revision])
  async function save(path: string, data: unknown) {
    if (busy) return
    lock(true)
    warn('')
    try {
      const r: Run = await request(token, path, data)
      setRuns((prev) => [r, ...prev.filter((x) => x.id !== r.id)])
      select(r.id)
      create(false)
      choose('')
    } catch (e) {
      warn(e instanceof Error ? e.message : '操作失败')
    } finally {
      lock(false)
    }
  }
  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const d = new FormData(e.currentTarget)
    const name = String(d.get('name')).trim()
    if (!name) return warn('请填写名称')
    void save('', {
      name,
      symbol: d.get('symbol'),
      days: Number(d.get('days')),
      cap: Number(d.get('cap')) / 100,
      fee: Number(d.get('fee')),
      slip: Number(d.get('slip')),
      model,
      cost: model ? Number(d.get('cost')) : 0,
    })
  }
  function step(steps: number) {
    if (active.follow || !active.remaining || (active.model && steps !== 1))
      return
    if (
      active.model &&
      !window.confirm(
        `将向 ${models.find((m) => m.id === active.model)?.name || active.model} 发送行情并请求模型建议，可能发生实际 API 费用（每次估算 $${active.cost}，非费用上限）。确认推进 1 日？`
      )
    )
      return
    void save('/' + encodeURIComponent(active.id) + '/step', {
      steps,
      version: active.version,
    })
  }
  function follow(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const rule = new FormData(e.currentTarget).get('rule')
    void save('/' + encodeURIComponent(active.id) + '/follow', {
      rule,
      version: active.version,
    })
  }
  function stop() {
    if (
      !window.confirm(
        '永久停止本组前向模拟？将保留现有账本，不再自动结算，无法恢复。'
      )
    )
      return
    void save('/' + encodeURIComponent(active.id) + '/stop', {
      version: active.version,
    })
  }
  return (
    <div className="max-w-7xl mx-auto space-y-4 text-sm tabular-nums">
      <div className="flex flex-wrap gap-4 items-center">
        <div>
          <h1 className="font-semibold text-xl mb-1">模拟实验室</h1>
          <p className={muted}>
            OKX 已收盘日线 · 每组起始 10,000 USDT · 不下真实订单
          </p>
        </div>
        <div className="flex flex-wrap ml-auto gap-2">
          {active && (
            <select
              className={input}
              disabled={busy}
              aria-label="选择实验"
              value={active.id}
              onChange={(e) => {
                select(e.target.value)
                create(false)
                warn('')
              }}
            >
              {runs.map((r) => (
                <option value={r.id} key={r.id}>
                  {r.follow ? (r.stopped ? '已停止' : '前向') : '回放'} ·{' '}
                  {r.name} · {r.symbol}
                </option>
              ))}
            </select>
          )}
          {active && (
            <button
              disabled={busy}
              className={button}
              onClick={() => {
                create(!creating)
                warn('')
              }}
            >
              {creating ? '返回实验' : '＋ 新建对照组'}
            </button>
          )}
        </div>
      </div>
      {error && (
        <p role="alert" className="text-red-400 break-words">
          {error}　
          <button
            className="underline"
            disabled={busy}
            onClick={() => refresh((n) => n + 1)}
          >
            刷新核对
          </button>
        </p>
      )}
      {busy && (
        <p role="status" className="text-yellow-400">
          正在同步，请勿重复提交…
        </p>
      )}
      {creating ? (
        <form onSubmit={submit} className={panel}>
          <h2 className="text-lg font-semibold">新建历史回放</h2>
          <p className={muted}>
            持有基准、MA200 与动量账户使用相同行情和费用。选择模型后增加 AI
            及混合账户。仅规则回放完成后，可选择一条规则开启独立的前向模拟。
          </p>
          <fieldset
            disabled={busy}
            className="grid sm:grid-cols-2 lg:grid-cols-3 gap-5 my-5"
          >
            <label className="grid gap-2">
              实验名称
              <input
                className={input}
                name="name"
                required
                maxLength={32}
                defaultValue="趋势对照实验"
              />
            </label>
            <label className="grid gap-2">
              现货标的
              <select className={input} name="symbol">
                <option>BTC-USDT</option>
                <option>ETH-USDT</option>
              </select>
            </label>
            <label className="grid gap-2">
              回放区间
              <select className={input} name="days" defaultValue="365">
                <option value="365">最近 365 日</option>
                <option value="1095">最近 1,095 日</option>
              </select>
            </label>
            {(
              [
                ['cap', '目标仓位上限 (%)', 60],
                ['fee', '单边手续费 (bp)', 10],
                ['slip', '单边滑点 (bp)', 5],
              ] as const
            ).map(([key, title, value]) => (
              <label key={key} className="grid gap-2">
                {title}
                <input
                  className={input}
                  name={key}
                  type="number"
                  min={key === 'cap' ? 1 : 0}
                  max={100}
                  step="any"
                  defaultValue={value}
                  required
                />
              </label>
            ))}
            <label className="grid gap-2">
              AI 模型
              <select
                className={input}
                value={model}
                onChange={(e) => choose(e.target.value)}
              >
                <option value="">仅规则 · 无模型费用</option>
                {models.map((m) => (
                  <option value={m.id} key={m.id}>
                    {m.name}
                  </option>
                ))}
              </select>
            </label>
            {model && (
              <label className="grid gap-2">
                每次调用估算费用 (USD)
                <input
                  className={input}
                  name="cost"
                  type="number"
                  min="0"
                  step="any"
                  required
                  placeholder="按实际模型价格估算"
                />
              </label>
            )}
          </fieldset>
          {model && (
            <p className="text-yellow-400 mb-3">
              实际调用可能收费。每次推进需确认，AI
              和混合组共用一份建议，分别按一次估算费用计账。历史回放可能受模型已有知识影响。
            </p>
          )}
          <button disabled={busy} className={button}>
            创建模拟实验
          </button>{' '}
          <span className={muted}> 1 bp = 0.01%</span>
        </form>
      ) : (
        active && (
          <>
            <div className={panel + ' flex flex-wrap items-center gap-4'}>
              <div>
                <strong>
                  {active.symbol} ·{' '}
                  {active.follow
                    ? `前向模拟 · ${active.stopped ? '已永久停止' : '自动结算已开启'}`
                    : `历史回放 · ${active.day} · 剩余 ${active.remaining} 日`}
                </strong>
                <p className={muted}>
                  {active.follow
                    ? `${active.rule === 'ma200' ? 'MA200' : '63 日动量'} · 首个记账日 ${active.start} UTC · ${active.accounts[0]?.history?.length ? `已结算至 ${active.day}` : '暂无结算'}`
                    : active.start &&
                      `起始 ${active.start} UTC · ${active.days} 日 · `}
                  {active.follow && ' · '}
                  {active.engine === 'daily-v2'
                    ? '基准按上限一次买入，之后不再平衡'
                    : '旧版基准每日再平衡至仓位上限'}
                </p>
                <p className={muted}>
                  上限 {pct(active.cap)}　手续费 {active.fee} bp　滑点{' '}
                  {active.slip} bp　
                  {active.model
                    ? `模型 ${models.find((m) => m.id === active.model)?.name || active.model} · 估算 $${active.cost}/次 · 可能产生实际费用`
                    : '规则实验'}
                </p>
              </div>
              {active.follow ? (
                <div className="ml-auto flex flex-wrap gap-2">
                  <button
                    disabled={busy}
                    className={input}
                    onClick={() => refresh((n) => n + 1)}
                  >
                    刷新状态
                  </button>
                  {!active.stopped && (
                    <button
                      disabled={busy}
                      className={input + ' text-red-400'}
                      onClick={stop}
                    >
                      永久停止
                    </button>
                  )}
                </div>
              ) : (
                <div className="flex flex-wrap ml-auto gap-2">
                  <button
                    disabled={busy || !active.remaining}
                    onClick={() => step(1)}
                    className={button}
                  >
                    {active.remaining ? '推进 1 日' : '回放结束'}
                  </button>
                  {!active.model && active.remaining >= 20 && (
                    <button
                      disabled={busy}
                      className={input}
                      onClick={() => step(20)}
                    >
                      推进 20 日
                    </button>
                  )}
                  {!active.model && active.remaining > 1 && (
                    <button
                      disabled={busy}
                      className={input}
                      onClick={() => step(1095)}
                    >
                      一次跑完
                    </button>
                  )}
                </div>
              )}
              {active.follow && (
                <div className={muted + ' w-full'}>
                  {source && (
                    <button
                      className="underline mr-3"
                      disabled={busy}
                      onClick={() => select(source.id)}
                    >
                      来源回放：{source.name}
                    </button>
                  )}
                  最近检查：
                  {active.checked
                    ? new Date(active.checked).toLocaleString() + '（本地时间）'
                    : '暂无'}
                  <p>
                    {active.stopped
                      ? '仅保留账本，不再自动结算。'
                      : '后端运行时每 15 分钟检查已收盘日线，按前一日收盘信号、次日开盘价格模拟。缺漏日期事后补算，不是实时成交。'}
                  </p>
                  {active.warning && (
                    <p role="alert" className="text-yellow-400 break-words">
                      {active.warning}
                    </p>
                  )}
                </div>
              )}
            </div>
            {!active.follow &&
              !active.model &&
              active.engine === 'daily-v2' &&
              active.remaining === 0 && (
                <form
                  key={active.id}
                  className={panel + ' flex flex-wrap gap-3 items-center'}
                  onSubmit={follow}
                >
                  <div className="flex-1 min-w-56">
                    <h2 className="font-semibold">前向模拟</h2>
                    <p className={muted}>
                      继承仓位和费用设置。基准与所选规则各从 10,000 USDT
                      重新开始，次日（UTC）起按日记账。不下单，不调用模型。
                    </p>
                  </div>
                  <select
                    name="rule"
                    aria-label="前向模拟规则"
                    disabled={busy}
                    className={input}
                  >
                    <option value="ma200">MA200 均线趋势</option>
                    <option value="momentum">63 日动量</option>
                  </select>
                  <button disabled={busy} className={button}>
                    开启前向模拟
                  </button>
                </form>
              )}
            <Results key={'results:' + active.id} run={active} />
          </>
        )
      )}
    </div>
  )
}
