import { useState } from 'react'
import useSWR from 'swr'
import type { DecisionRecord } from '../../types'
import { useAuth } from '../../contexts/AuthContext'

function mask(s: string) {
  return s
    .replace(
      /((?:api[_ -]?key|secret|authorization|access_token|private_key)["']?\s*[:=]\s*["']?)(?:Bearer\s+)?[^\s"',}]+/gi,
      '$1••••'
    )
    .replace(/\bsk-[\w-]{10,}/g, '••••')
}
export function DecisionReview({ records }: { records?: DecisionRecord[] }) {
  const [selected, set] = useState('')
  const [tab, show] = useState(0)
  const key = (x: DecisionRecord) => `${x.timestamp}-${x.cycle_number}`
  const r = records?.find((x) => key(x) === selected) || records?.[0]
  if (!r)
    return (
      <section className="p-4">
        AI 决策回放 · {records ? '暂无已保存的决策' : '尚未获取决策记录'}
      </section>
    )
  const entries = [
    ['模型回复', r.raw_response],
    ['用户输入', r.input_prompt],
    ['系统提示', r.system_prompt],
    ['解析结果', r.decision_json],
    [
      '执行日志',
      [r.error_message, ...(r.execution_log || [])].filter(Boolean).join('\n'),
    ],
    [
      '工具记录',
      r.tool_trace?.length ? JSON.stringify(r.tool_trace, null, 2) : '',
    ],
  ]
  return (
    <section
      className="p-4 border-b border-slate-200"
      style={{ background: '#fff', color: '#192434' }}
    >
      <div className="flex flex-wrap items-center gap-3">
        <strong>AI 决策回放</strong>
        <select
          aria-label="决策轮次"
          value={key(r)}
          onChange={(e) => set(e.target.value)}
        >
          {records?.map((x) => (
            <option key={key(x)} value={key(x)}>
              #{x.cycle_number} · {new Date(x.timestamp).toLocaleString()}
            </option>
          ))}
        </select>
        <span>
          {r.success ? '决策成功' : '本轮异常'} ·{' '}
          {r.ai_request_duration_ms
            ? (r.ai_request_duration_ms / 1000).toFixed(2) + ' s'
            : '耗时未知'}
        </span>
        <small>
          最近 {records?.length} 轮 · 仅回看，不调用模型或下单 ·
          内容含账户信息，请勿公开分享
        </small>
      </div>
      <div className="flex flex-wrap gap-2 my-3">
        {entries.map(([label], i) => (
          <button
            key={label}
            type="button"
            aria-pressed={i === tab}
            className="rounded px-3 py-1"
            style={{
              background: i === tab ? '#224fc5' : '#eef2fa',
              color: i === tab ? 'white' : '#25395c',
            }}
            onClick={() => show(i)}
          >
            {label}
          </button>
        ))}
      </div>
      <pre
        key={key(r) + tab}
        style={{
          whiteSpace: 'pre-wrap',
          overflowWrap: 'anywhere',
          maxHeight: 285,
          overflow: 'auto',
          fontSize: 13,
          lineHeight: 1.65,
          background: '#f6f8fc',
          padding: 12,
          color: '#192434',
        }}
      >
        {mask(entries[tab][1] || '本轮没有记录此项')}
      </pre>
    </section>
  )
}
interface Quote {
  venue: string
  asOf: string
  metrics: { key: string; label: string; value: number | null; unit: string }[]
  warnings: string[]
}
export function PublicPanel({ symbol }: { symbol: string }) {
  const { token } = useAuth()
  const [venue, set] = useState('okx')
  const supported = ['BTC', 'ETH'].includes(symbol)
  const { data, error } = useSWR<Quote>(
    supported && token
      ? `/api/public-data?symbol=${symbol}USDT&venue=${venue}`
      : null,
    async (url: string) => {
      const res = await fetch(url, {
        headers: { Authorization: `Bearer ${token}` },
      })
      if (!res.ok) throw Error('行情不可用')
      return res.json()
    },
    { refreshInterval: 60000, shouldRetryOnError: false }
  )
  return (
    <div style={{ height: '100%', overflow: 'auto' }}>
      <strong>公开永续行情 · {symbol}</strong>{' '}
      <select
        aria-label="行情交易所"
        value={venue}
        onChange={(e) => set(e.target.value)}
      >
        <option value="okx">OKX</option>
        <option value="binance">Binance</option>
      </select>
      <p className="my-3 text-xs">独立参考行情，不是成交价或清算分布</p>
      {!supported ? (
        '当前支持 BTC 和 ETH'
      ) : error ? (
        '行情暂不可用'
      ) : !data ? (
        '读取中…'
      ) : (
        <>
          {data.metrics.map((m) => (
            <div
              key={m.key}
              className="flex justify-between flex-wrap gap-1 py-3 border-b border-slate-200"
            >
              <span>{m.label}</span>
              <b>
                {m.value == null
                  ? '—'
                  : m.value.toLocaleString(undefined, {
                      maximumFractionDigits: 7,
                    }) +
                    ' ' +
                    m.unit}
              </b>
            </div>
          ))}
          <p className="mt-3 text-xs">
            {new Date(data.asOf).toLocaleString()} · {data.warnings?.join('；')}
          </p>
        </>
      )}
      <a href="/data" className="text-blue-700">
        查看数据研究 →
      </a>
    </div>
  )
}
