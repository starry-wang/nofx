import { useState } from 'react'
import useSWR from 'swr'
import type { DecisionRecord } from '../../types'
import { useAuth } from '../../contexts/AuthContext'

import { History, LockKeyhole, Maximize2, Minimize2 } from 'lucide-react'
import './decision-review.css'

// Keep masking local to the view. Never persist full prompts or responses in browser storage.
function mask(s: string) {
  return s
    .replace(
      /-----BEGIN [^\r\n]*PRIVATE KEY-----[\s\S]*?(?:-----END [^\r\n]*PRIVATE KEY-----|$)/gi,
      '••••'
    )
    .replace(
      /((?:api[_ -]?key|secret(?:[_ -]?key)?|authorization|access[_ -]?token|refresh[_ -]?token|private[_ -]?key|password|passphrase|signature)["']?\s*[:=]\s*)(?:"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|(?:Bearer\s+|Basic\s+)?[^\s"',}&]+)/gi,
      '$1••••'
    )
    .replace(
      /\b(?:Bearer\s+[^\s"',}]+|sk-[\w-]{10,}|0x[0-9a-f]{40,}|[\w.+-]+@[\w.-]+\.[a-z]{2,})/gi,
      '••••'
    )
}
const recordKey = (x: DecisionRecord) => `${x.timestamp}-${x.cycle_number}`
function stamp(x: DecisionRecord) {
  const d = new Date(x.timestamp)
  return isNaN(d.getTime())
    ? '时间未知'
    : d.toLocaleString('zh-CN', {
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
        hour12: false,
      })
}
function pretty(s?: string) {
  if (!s) return ''
  try {
    return JSON.stringify(JSON.parse(s), null, 2)
  } catch {
    return s
  }
}
export function DecisionReview({
  records,
  error = false,
}: {
  records?: DecisionRecord[]
  error?: boolean
}) {
  const [selected, select] = useState('')
  const [tab, show] = useState(0)
  const [expanded, expand] = useState(false)
  const r = records?.find((row) => recordKey(row) === selected) || records?.[0]
  const entries = r
    ? [
        ['模型回复', r.raw_response],
        ['用户输入', r.input_prompt],
        ['系统提示', r.system_prompt],
        ['解析结果', pretty(r.decision_json)],
        [
          '执行日志',
          [r.error_message, ...(r.execution_log || [])]
            .filter(Boolean)
            .join('\n'),
        ],
        [
          '工具记录',
          r.tool_trace?.length ? JSON.stringify(r.tool_trace, null, 2) : '',
        ],
      ]
    : []
  const text = mask(entries[tab]?.[1] || '')
  return (
    <section className="dr-panel" aria-label="AI 决策回放">
      <div className="dr-head">
        <strong>
          <History size={16} />
          AI 决策回放
        </strong>
        {r && <span>最近 {records!.length} 轮 · 本地时间</span>}
        <small>
          <LockKeyhole size={13} />
          只读 · 不调用模型或下单 · 含账户信息，请勿分享
        </small>
      </div>
      {error && (
        <div role="alert" className="dr-warning">
          决策读取失败。请检查登录状态和网络后刷新。
          {r ? '下方为上次读取的记录。' : ''}
        </div>
      )}
      {!r ? (
        !error && (
          <div className="dr-empty" role="status">
            {records
              ? '暂无已保存的决策，首轮分析完成后将在这里显示。'
              : '尚未获取决策记录'}
          </div>
        )
      ) : (
        <div className="dr-grid">
          <div className="dr-timeline" role="group" aria-label="决策轮次">
            {records!.map((row) => (
              <button
                type="button"
                className="dr-cycle"
                key={recordKey(row)}
                aria-pressed={row === r}
                onClick={() => select(recordKey(row))}
              >
                <span>
                  <b>#{row.cycle_number}</b>
                  <em data-state={row.success ? 'ok' : 'fail'}>
                    {row.success ? '成功' : '异常'}
                  </em>
                </span>
                <time dateTime={row.timestamp}>{stamp(row)}</time>
              </button>
            ))}
          </div>
          <div className="dr-view">
            <div className="dr-summary">
              <strong>第 {r.cycle_number} 轮</strong>
              <span>{stamp(r)}</span>
              <span>
                {r.ai_request_duration_ms
                  ? (r.ai_request_duration_ms / 1000).toFixed(2) + ' s'
                  : '耗时未知'}
              </span>
              <button
                type="button"
                aria-expanded={expanded}
                onClick={() => expand(!expanded)}
              >
                {expanded ? <Minimize2 size={13} /> : <Maximize2 size={13} />}
                {expanded ? '收起' : '展开阅读'}
              </button>
            </div>
            {!r.success && tab !== 4 && (
              <div role="status" className="dr-warning">
                {mask(r.error_message || '本轮异常，请查看执行日志。')}
              </div>
            )}
            <div className="dr-tabs" role="group" aria-label="记录内容">
              {entries.map(([label], i) => (
                <button
                  type="button"
                  key={label}
                  aria-pressed={i === tab}
                  onClick={() => show(i)}
                >
                  {label}
                </button>
              ))}
            </div>
            {text ? (
              <pre
                key={recordKey(r) + tab}
                tabIndex={0}
                aria-label={entries[tab][0]}
                className="dr-body"
                data-expanded={expanded}
              >
                {text}
              </pre>
            ) : (
              <div role="status" className="dr-empty">
                本轮没有记录此项
              </div>
            )}
          </div>
        </div>
      )}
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
