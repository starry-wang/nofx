import { useState } from 'react'
import useSWR from 'swr'
import { ArrowUpRight, RefreshCw } from 'lucide-react'
import { Link, useSearchParams } from 'react-router-dom'
import { DataPage } from './DataPage'
import './MarketPulse.css'

const ai =
  /人工智能|大模型|智能体|算力|英伟达|机器人|OpenAI|Claude|Gemini|DeepSeek|ChatGPT|\bAI\b|GPT-|Anthropic|推理模型|智谱|通义千问/i
async function feed(path: string) {
  const r = await fetch('/pulse/' + path, { credentials: 'omit' })
  if (!r.ok) throw Error(path)
  return r.text()
}
export async function news(path: string) {
  const xml = new DOMParser().parseFromString(
    await feed(path),
    'application/xml'
  )
  const source =
    path === 'panews' ? 'PANews' : path === 'kr' ? '36氪' : 'IT之家'
  const rows = Array.from(xml.querySelectorAll('item')).flatMap((item) => {
    const get = (k: string) => item.querySelector(k)?.textContent?.trim() || ''
    const title = get('title'),
      url = get('link'),
      time = Date.parse(get('pubDate').replace(/\s+/g, ' '))
    if (!title || !/^https:\/\//i.test(url) || !Number.isFinite(time)) return []
    return [{ title, url, time, source, isAI: ai.test(title) }]
  })
  if (!rows.length) throw Error(source)
  return rows.filter((r) => path === 'panews' || r.isAI)
}
export async function prices() {
  const body = JSON.parse(await feed('okx'))
  const rows = (body.data as Record<string, string>[])
    .map((t) => ({
      name: t.instId.replace('-USDT', ''),
      pair: t.instId,
      price: +t.last,
      change: (+t.last / +t.open24h - 1) * 100,
      vol: +t.volCcy24h,
      time: +t.ts,
    }))
    .filter(
      (t) =>
        t.pair.endsWith('-USDT') &&
        t.price > 0 &&
        t.vol > 0 &&
        Number.isFinite(t.change) &&
        t.time > 0 &&
        Date.now() - t.time < 120000
    )
    .sort((a, b) => b.vol - a.vol)
  if (!rows.length) throw Error('OKX')
  return rows
}
const pc = (x: number) => (x > 0 ? '+' : '') + x.toFixed(2) + '%'
const clock = (t: number) =>
  new Date(t).toLocaleTimeString('zh-CN', { hour12: false })
const amount = (v: number) =>
  v >= 1e8 ? (v / 1e8).toFixed(2) + '亿' : (v / 1e4).toFixed(1) + '万'
const price = (v: number) =>
  v.toLocaleString('en-US', { maximumSignificantDigits: 7 })
const opts = { refreshInterval: 60000, errorRetryCount: 2 }
export default function MarketPulse() {
  const [params] = useSearchParams()
  const research = params.get('tab') === 'data'
  return (
    <div className="mp-shell">
      <nav aria-label="市场视图" className="mp-tabs">
        <h1>市场</h1>
        <Link to="/market" aria-current={!research ? 'page' : undefined}>
          现货与资讯
        </Link>
        <Link
          to="/market?tab=data"
          aria-current={research ? 'page' : undefined}
        >
          合约与研究
        </Link>
      </nav>
      {research ? <DataPage /> : <Overview />}
    </div>
  )
}

function Overview() {
  const q = useSWR('okx', prices, { ...opts, refreshInterval: 10000 }),
    p = useSWR('panews', news, opts),
    k = useSWR('kr', news, opts),
    t = useSWR('tech', news, opts)
  const [tab, set] = useState('全部'),
    [rank, sort] = useState('成交额'),
    [query, search] = useState('')
  const list = q.data || [],
    top = list.slice(0, 50),
    up = top.filter((x) => x.change > 0).length
  const coins = list
    .filter((c) => c.name.toLowerCase().includes(query.trim().toLowerCase()))
    .sort((a, b) =>
      rank === '成交额'
        ? b.vol - a.vol
        : rank === '涨幅'
          ? b.change - a.change
          : a.change - b.change
    )
  const items = [...(p.data || []), ...(k.data || []), ...(t.data || [])]
    .filter(
      (x) =>
        tab === '全部' || (tab === 'AI 快讯' ? x.isAI : x.source === 'PANews')
    )
    .sort((a, b) => b.time - a.time)
  const feeds = [q, p, k, t],
    errors = feeds.flatMap((f, i) =>
      f.error ? [['OKX', 'PANews', '36氪', 'IT之家'][i]] : []
    )
  const mover = [...top].sort(
    (a, b) => Math.abs(b.change) - Math.abs(a.change)
  )[0]
  return (
    <div className="mp-root">
      <div className="mp-content">
        {errors.length > 0 && (
          <p role="alert">
            {errors.join('、')} 暂不可用，已显示的数据可能过期。
          </p>
        )}
        <div className="mp-major">
          {['BTC', 'ETH', 'SOL', 'XRP'].map((name) => {
            const x = list.find((c) => c.name === name)
            return (
              <div key={name}>
                {name} <small>/ USDT</small>
                <b>{x ? price(x.price) : '—'}</b>
                {x && (
                  <em className={x.change < 0 ? 'fall' : 'rise'}>
                    {pc(x.change)}
                  </em>
                )}
              </div>
            )
          })}
        </div>
        {mover && (
          <div className="mp-brief">
            <strong>24h 异动</strong>成交额前 {top.length} 个交易对中，{up}{' '}
            个上涨；涨跌幅绝对值最大的是 {mover.name}（{pc(mover.change)}）。{' '}
            <small>按行情计算</small>
          </div>
        )}
        <div className="mp-grid">
          <section>
            <div className="mp-title">
              <h2>现货市场</h2>
              <input
                placeholder="搜索币种"
                aria-label="搜索币种"
                value={query}
                onChange={(e) => search(e.target.value)}
              />
            </div>
            <small>
              OKX · USDT　每 10 秒刷新　
              {list.length ? clock(list[0].time) : '—'}
            </small>
            <nav>
              {['成交额', '涨幅', '跌幅'].map((x) => (
                <button
                  key={x}
                  aria-pressed={rank === x}
                  onClick={() => sort(x)}
                >
                  {x}
                </button>
              ))}
            </nav>
            <div className="mp-scroll">
              <table>
                <thead>
                  <tr>
                    <th>币种</th>
                    <th>最新价</th>
                    <th>24h 涨跌</th>
                    <th>24h 成交额</th>
                  </tr>
                </thead>
                <tbody>
                  {coins.map((x) => (
                    <tr key={x.name}>
                      <td>{x.name}</td>
                      <td>{price(x.price)}</td>
                      <td className={x.change < 0 ? 'fall' : 'rise'}>
                        {pc(x.change)}
                      </td>
                      <td>{amount(x.vol)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
              {!coins.length && (
                <small>{q.isLoading ? '行情加载中…' : '暂无匹配行情'}</small>
              )}
            </div>
          </section>
          <section>
            <div className="mp-title">
              <h2>快讯</h2>
              <button
                aria-label="刷新行情和快讯"
                onClick={() => feeds.forEach((f) => void f.mutate())}
              >
                <RefreshCw size={15} /> 刷新行情和快讯
              </button>
            </div>
            <small>媒体原文 · AI 栏按标题关键词筛选</small>
            <nav>
              {['全部', '加密市场', 'AI 快讯'].map((x) => (
                <button key={x} aria-pressed={tab === x} onClick={() => set(x)}>
                  {x}
                </button>
              ))}
            </nav>
            <div className="mp-scroll">
              {items.map((x) => (
                <a
                  className="mp-story"
                  key={x.url}
                  href={x.url}
                  target="_blank"
                  rel="noreferrer"
                >
                  <small>
                    {new Date(x.time).toLocaleString('zh-CN', {
                      month: '2-digit',
                      day: '2-digit',
                      hour: '2-digit',
                      minute: '2-digit',
                      hour12: false,
                    })}
                    　{x.source} {x.isAI ? ' · AI' : ''}{' '}
                    <ArrowUpRight size={14} />
                  </small>
                  {x.title}
                </a>
              ))}
              {!items.length && (
                <small>
                  {[p, k, t].some((f) => f.isLoading)
                    ? '快讯加载中…'
                    : '暂无快讯'}
                </small>
              )}
            </div>
          </section>
        </div>
      </div>
    </div>
  )
}
