import { useCallback, useEffect, useState } from 'react'
import { useAuth } from '../contexts/AuthContext'

type Named = { id: string; name: string }
type Quote = {
  symbol: string
  venue: string
  asOf: string
  paidEnabled: boolean
  warnings: string[]
  metrics: {
    key: string
    label: string
    unit: string
    asOf: string
    window: string
    value: number | null
  }[]
}
type Study = {
  id: string
  created: string
  symbol: string
  venue: string
  model: string
  modelName?: string
  base: string
  enhanced: string
  oracle: string
  snapshot?: Quote
}
const input =
  'rounded-lg border border-[#a2b1c6] bg-[#ffffff] px-3 py-2 text-sm min-w-0 max-w-full'
const box =
  'rounded-xl border border-[#d7e0ee] bg-[#ffffff] p-4 sm:p-5 space-y-4 min-w-0'
const button =
  'rounded-lg bg-[#214fc9] text-white px-4 py-2 text-sm font-semibold disabled:opacity-45'
const note = 'text-xs text-[#50627a] leading-5'
const stamp = (value: string) =>
  value && Number.isFinite(Date.parse(value)) && Date.parse(value) > 0
    ? new Date(value).toLocaleString('zh-CN', { hour12: false })
    : '时间未知'
const format = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 10 })
const message = (e: unknown) =>
  e instanceof Error ? e.message : '请求失败，请刷新重试'

function Metrics({ quote: q }: { quote: Quote }) {
  return (
    <div className="space-y-3">
      <p className={note}>
        {q.venue.toUpperCase()} · {q.symbol} · 快照 {stamp(q.asOf)}（本地时间）
      </p>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {(q.metrics || []).map((m) => (
          <div className="rounded-lg bg-[#f2f6fc] p-3" key={m.key}>
            <p className="text-sm">
              {m.label} <span className={note}>{m.window}</span>
            </p>
            <div className="my-2 break-words text-xl font-semibold tabular-nums">
              {m.value != null && Number.isFinite(m.value) ? (
                <>
                  {format.format(m.value)}{' '}
                  <span className={note}>{m.unit}</span>
                </>
              ) : (
                <span className="text-sm text-amber-800">暂无数据</span>
              )}
            </div>
            <p className={note}>
              {q.venue.toUpperCase()} · {stamp(m.asOf)}
            </p>
          </div>
        ))}
      </div>
      {!q.metrics?.length && <p>没有可用指标</p>}
      {q.warnings?.map((w, i) => (
        <p key={i} className="text-sm text-amber-800">
          {w}
        </p>
      ))}
    </div>
  )
}

function RecordCard({ record: r, open }: { record: Study; open: boolean }) {
  return (
    <details className="rounded-lg border border-[#d7e0ee] p-3" open={open}>
      <summary className="cursor-pointer text-sm text-[#253757]">
        {r.symbol} · {r.venue.toUpperCase()} · {stamp(r.created)} ·{' '}
        {r.model ? r.modelName || '模型研究' : '仅数据'}
        {r.oracle ? ' + Oracle' : ''}
      </summary>
      {r.snapshot?.metrics && <Metrics quote={r.snapshot} />}
      <div className="mt-3 grid gap-3 md:grid-cols-2">
        {[
          ['基础分析', r.base],
          ['加入 Oracle 后', r.enhanced],
        ].map(
          ([label, text]) =>
            text && (
              <div key={label} className="min-w-0">
                <h4 className="text-sm font-bold text-[#214fc9]">{label}</h4>
                <p className="mt-2 whitespace-pre-wrap break-words text-sm leading-6">
                  {text}
                </p>
              </div>
            )
        )}
      </div>
      {r.oracle && (
        <details className="mt-2 text-sm">
          <summary className="cursor-pointer">Digital Oracle 快照</summary>
          <pre className="mt-2 max-h-72 overflow-auto whitespace-pre-wrap break-words text-xs">
            {r.oracle}
          </pre>
        </details>
      )}
    </details>
  )
}

function useStudyRequest() {
  const { token } = useAuth()
  return useCallback(
    async <T,>(
      path: string,
      body?: object,
      signal?: AbortSignal
    ): Promise<T> => {
      if (!token) throw new Error('请重新登录')
      const res = await fetch('/api/' + path, {
        method: body ? 'POST' : 'GET',
        headers: {
          Authorization: `Bearer ${token}`,
          'Content-Type': 'application/json',
        },
        signal,
        body: body ? JSON.stringify(body) : undefined,
      })
      const result = await res.json().catch(() => null)
      if (!res.ok || result == null)
        throw new Error(result?.error || '数据请求失败，请检查连接')
      return result
    },
    [token]
  )
}

export function PublicStrategyCreator({
  onCreated,
}: {
  onCreated?: (id: string) => void
}) {
  const request = useStudyRequest()
  const [venue, setVenue] = useState('okx')
  const [pending, setPending] = useState(false)
  const [error, setError] = useState('')
  const [legacy, setLegacy] = useState<Named[]>([]),
    [legacyId, setLegacyId] = useState(''),
    [saved, setSaved] = useState('')
  useEffect(() => {
    const ctrl = new AbortController()
    request<{ legacy: Named[] }>('public-strategy', undefined, ctrl.signal)
      .then((v) => {
        if (!ctrl.signal.aborted) setLegacy(v.legacy || [])
      })
      .catch(() => {
        if (!ctrl.signal.aborted) setError('旧策略读取失败，仍可创建基础模板。')
      })
    return () => ctrl.abort()
  }, [request])
  async function create() {
    if (pending) return
    setPending(true)
    setSaved('')
    setError('')
    try {
      const v = await request<Named>('public-strategy', {
        venue,
        legacyId: legacyId || undefined,
      })
      setSaved(v.name)
      onCreated?.(v.id)
    } catch (e) {
      setError(message(e))
    } finally {
      setPending(false)
    }
  }
  return (
    <fieldset disabled={!!pending} className={box}>
      <h2 className="font-semibold">公开数据策略模板</h2>
      <p className={note}>
        固定 BTC 与 ETH，来源 {venue.toUpperCase()}
        。迁移仅新建未激活的私有模板，不覆盖原策略，也不复制旧选币算法、信号或参数。
      </p>
      <select
        aria-label="行情来源"
        className={input + ' w-full'}
        value={venue}
        onChange={(e) => {
          setVenue(e.target.value)
          setSaved('')
        }}
      >
        <option value="okx">OKX</option>
        <option value="binance">Binance</option>
      </select>
      <select
        aria-label="迁移参考"
        className={input + ' w-full'}
        value={legacyId}
        onChange={(e) => {
          setLegacyId(e.target.value)
        }}
      >
        <option value="">直接创建基础模板</option>
        {legacy.map((x) => (
          <option key={x.id} value={x.id}>
            旧策略 · {x.name}
          </option>
        ))}
      </select>
      <button className={button} type="button" onClick={create}>
        {pending ? '正在创建…' : legacyId ? '迁移为新模板' : '创建私有模板'}
      </button>
      {saved && (
        <p role="status" className="text-sm text-emerald-800">
          已创建「{saved}」，未激活。
        </p>
      )}
      {error && (
        <p className="text-sm text-amber-800" role="alert">
          {error}
        </p>
      )}
    </fieldset>
  )
}

export function DataPage() {
  const request = useStudyRequest()
  const [symbol, setSymbol] = useState('BTCUSDT'),
    [venue, setVenue] = useState('okx'),
    [refresh, reload] = useState(0)
  const [quote, setQuote] = useState<Quote>(),
    [quoteError, setQuoteError] = useState('')
  const [models, setModels] = useState<Named[]>([]),
    [model, setModel] = useState(''),
    [oracle, setOracle] = useState(false)
  const [studies, setStudies] = useState<Study[]>([]),
    [recent, setRecent] = useState('')
  const [error, setError] = useState(''),
    [pending, setPending] = useState(''),
    [issues, setIssues] = useState<string[]>([])
  useEffect(() => {
    const ctrl = new AbortController(),
      signal = ctrl.signal
    const warn = (label: string) => {
      if (!signal.aborted)
        setIssues((x) => [...x, label + '读取失败，请重新加载页面'])
    }
    setIssues([])
    request<{ models: (Named & { provider: string })[] }>(
      'paper',
      undefined,
      signal
    )
      .then((v) => {
        if (!signal.aborted)
          setModels(
            (v.models || []).filter((m) =>
              ['directchat', 'directresponses', 'directanthropic'].includes(
                m.provider
              )
            )
          )
      })
      .catch(() => warn('模型'))
    request<Study[]>('public-study', undefined, signal)
      .then((v) => {
        if (!signal.aborted)
          setStudies((prev) => [
            ...prev,
            ...v.filter((x) => !prev.some((y) => x.id === y.id)),
          ])
      })
      .catch(() => warn('研究记录'))
    return () => ctrl.abort()
  }, [request])
  useEffect(() => {
    const ctrl = new AbortController()
    setQuote(undefined)
    setQuoteError('')
    request<Quote>(
      `public-data?symbol=${symbol}&venue=${venue}`,
      undefined,
      ctrl.signal
    )
      .then((q) => {
        if (!ctrl.signal.aborted) {
          if (q.symbol !== symbol || q.venue !== venue)
            throw new Error('返回数据与所选市场不一致')
          setQuote(q)
        }
      })
      .catch((e) => {
        if (!ctrl.signal.aborted) setQuoteError(message(e))
      })
    return () => ctrl.abort()
  }, [request, symbol, venue, refresh])
  async function create() {
    if (pending) return
    if (
      model &&
      !window.confirm(
        `将向 ${models.find((m) => m.id === model)?.name || model} 发送市场数据并请求 ${oracle ? '2' : '1'} 次分析，供应商可能计费。确认继续？`
      )
    )
      return
    setPending('study')
    setError('')
    try {
      const v = await request<Study>('public-study', {
        symbol,
        venue,
        oracle,
        model,
        confirmedCalls: model ? (oracle ? 2 : 1) : undefined,
      })
      setStudies((prev) => [v, ...prev.filter((r) => r.id !== v.id)])
      setRecent(v.id)
    } catch (e) {
      setError(message(e))
    } finally {
      setPending('')
    }
  }
  return (
    <div className="mp-content text-[#192434]">
      <div className="space-y-4">
        <header className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-lg font-semibold">永续合约行情</h2>
            <p className={note}>
              只读研究，不下单或自动切换到付费数据。{' '}
              <a href="/strategy" className="text-[#214fc9]">
                去策略工作室创建模板 →
              </a>
            </p>
          </div>
          <fieldset className="flex flex-wrap gap-2" disabled={!!pending}>
            <select
              aria-label="交易对"
              className={input}
              value={symbol}
              onChange={(e) => setSymbol(e.target.value)}
            >
              <option>BTCUSDT</option>
              <option>ETHUSDT</option>
            </select>
            <select
              aria-label="行情来源"
              className={input}
              value={venue}
              onChange={(e) => {
                setVenue(e.target.value)
              }}
            >
              <option value="okx">OKX</option>
              <option value="binance">Binance</option>
            </select>
            <button className={button} onClick={() => reload((n) => n + 1)}>
              刷新行情
            </button>
          </fieldset>
        </header>
        <section className={box} aria-live="polite">
          {quoteError ? (
            <p role="alert" className="text-amber-800">
              {quoteError}
            </p>
          ) : quote ? (
            <>
              <div className="flex flex-wrap justify-between gap-2">
                <h2>交易所公开指标</h2>
                <span className="text-xs text-[#116241]">
                  {quote.paidEnabled
                    ? '商业数据已开启，本页仅用公开接口'
                    : '商业数据已关闭'}
                </span>
              </div>
              <Metrics quote={quote} />
            </>
          ) : (
            <p>正在获取行情…</p>
          )}
          <p className={note}>
            缺失值不计作零。主动成交净额是主动买入与卖出之差，不是链上净流入。各交易所合约单位、统计范围和时间窗口可能不同，不宜直接相加。
          </p>
        </section>
        {issues.map((x) => (
          <p key={x} className="text-sm text-amber-800">
            {x}
          </p>
        ))}
        <fieldset disabled={!!pending} className={box}>
          <div className="flex justify-between">
            <h2 className="font-semibold">快照研究</h2>
            <a href="/models" className="text-sm text-[#214fc9]">
              管理模型 →
            </a>
          </div>
          <select
            aria-label="研究模型"
            className={input + ' w-full'}
            value={model}
            onChange={(e) => setModel(e.target.value)}
          >
            <option value="">仅保存数据，不调用模型</option>
            {models.map((x) => (
              <option key={x.id} value={x.id}>
                {x.name}
              </option>
            ))}
          </select>
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={oracle}
              onChange={(e) => setOracle(e.target.checked)}
            />
            附加 Digital Oracle 实时快照（BTC 市场背景）
          </label>
          <p className={note}>
            提交时重新获取市场数据。
            {model
              ? (oracle
                  ? '同一份数据分别做基础和增强分析，调用模型 2 次。'
                  : '基础分析调用模型 1 次。') + '供应商可能计费。'
              : '不消耗模型额度。'}
            结果供研究，不是历史回测。
          </p>
          <button className={button} disabled={!quote} onClick={create}>
            {pending === 'study'
              ? '正在保存…'
              : model
                ? '分析并保存'
                : '保存快照'}
          </button>
        </fieldset>
        {error && (
          <p role="alert" className="text-amber-800">
            {error}
          </p>
        )}
        <section className={box}>
          <h2>研究记录</h2>
          {studies.length ? (
            studies.map((r) => (
              <RecordCard key={r.id} record={r} open={r.id === recent} />
            ))
          ) : (
            <p className={note}>尚无记录。先选择交易对与来源，再保存快照。</p>
          )}
        </section>
      </div>
    </div>
  )
}
