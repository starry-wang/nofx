import { useState, type FormEvent } from 'react'
import { useAuth } from '../contexts/AuthContext'

type Rules = {
  symbol: string
  status: string
  base: string
  quote: string
  time: number
  enabled?: boolean
  tick: string
  step: string
  minQty: string
  minNotional?: string
}
const field =
  'rounded border border-[#343c47] bg-[#0B0E11] px-3 py-2 min-w-0 text-sm text-[#EAECEF]'
const action =
  'rounded px-3 py-2 bg-[#f0b90b] text-black font-medium disabled:opacity-40'
export default function SpotTestnet() {
  const { token } = useAuth()
  const [pair, setPair] = useState('BTCUSDT'),
    [rules, setRules] = useState<Rules>(),
    [busy, setBusy] = useState(false),
    [message, setMessage] = useState('')
  async function request(path: string, payload?: unknown) {
    const response = await fetch('/api/spot-testnet/' + path, {
      method: payload ? 'POST' : 'GET',
      headers: {
        Authorization: `Bearer ${token}`,
        'Content-Type': 'application/json',
      },
      body: payload ? JSON.stringify(payload) : undefined,
      redirect: 'error',
      cache: 'no-store',
      signal: AbortSignal.timeout(13000),
    })
    const body = await response.json()
    if (!response.ok) throw Error(body.error || '请重新登录并检查测试网连接')
    return body
  }
  async function check() {
    setBusy(true)
    setMessage('')
    setRules(undefined)
    try {
      setRules(await request('rules?symbol=' + encodeURIComponent(pair)))
    } catch (e) {
      setMessage(e instanceof Error ? e.message : '查询失败')
    } finally {
      setBusy(false)
    }
  }
  async function validate(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!rules?.enabled || busy) return
    const form = e.currentTarget
    const read = (id: string) =>
      (form.elements.namedItem(id) as HTMLInputElement).value.trim()
    const key = read('apiKey'),
      secret = read('secret'),
      price = read('price'),
      quantity = read('quantity'),
      side = read('side')
    for (const id of ['apiKey', 'secret'])
      (form.elements.namedItem(id) as HTMLInputElement).value = ''
    setBusy(true)
    setMessage('')
    try {
      if (!crypto.subtle)
        throw Error('请通过 localhost 或 HTTPS 进行浏览器本地签名')
      const current: Rules = await request(
        'rules?symbol=' + encodeURIComponent(pair)
      )
      if (!current.enabled) throw Error('该币对未开放限价单')
      const timestamp = current.time
      const params = new URLSearchParams({
        symbol: pair,
        side,
        quantity,
        price,
        timeInForce: 'GTC',
        type: 'LIMIT',
        recvWindow: '5000',
        timestamp: String(timestamp),
      })
      params.sort()
      const encoder = new TextEncoder()
      const signingKey = await crypto.subtle.importKey(
        'raw',
        encoder.encode(secret),
        { name: 'HMAC', hash: 'SHA-256' },
        false,
        ['sign']
      )
      const signature = Array.from(
        new Uint8Array(
          await crypto.subtle.sign(
            'HMAC',
            signingKey,
            encoder.encode(params.toString())
          )
        ),
        (b) => b.toString(16).padStart(2, '0')
      ).join('')
      const out = await request('validate', {
        symbol: pair,
        side,
        quantity,
        price,
        key,
        timestamp,
        signature,
      })
      setMessage(
        out.validated ? '测试网校验通过。未挂单，未成交。' : '未通过校验'
      )
    } catch (e) {
      setMessage(e instanceof Error ? e.message : '连接失败')
    } finally {
      setBusy(false)
    }
  }
  return (
    <details
      className="rounded-xl border border-[#2B3139] bg-[#101418] p-4 text-sm text-[#B7BDC6]"
      onToggle={(e) => {
        if (!e.currentTarget.open) {
          e.currentTarget.querySelector('form')?.reset()
          setMessage('')
        }
      }}
    >
      <summary className="cursor-pointer text-[#EAECEF] font-medium">
        Binance 现货测试网 · 仅校验，不下单
      </summary>
      <div className="mt-3 flex flex-wrap gap-2">
        <input
          className={field}
          aria-label="测试网交易对"
          value={pair}
          disabled={busy}
          onChange={(e) => {
            setPair(e.target.value.toUpperCase())
            setRules(undefined)
            setMessage('')
          }}
        />
        <button
          className={action}
          type="button"
          disabled={busy || !token}
          onClick={check}
        >
          检查连接与规则
        </button>
      </div>
      {rules && (
        <p className="my-3">
          已连接 · {rules.symbol} {rules.status}　价格步长 {rules.tick}
          　数量步长 {rules.step}　最小数量 {rules.minQty} {rules.base}
          　最小金额 {rules.minNotional || '—'} {rules.quote}
        </p>
      )}
      {rules?.enabled && (
        <form autoComplete="off" onSubmit={validate}>
          <p className="my-3 text-xs">
            仅填 testnet.binance.vision 的 HMAC 测试密钥，勿填实盘密钥。Secret
            留在浏览器签名，提交后清空密钥输入。仅验证 LIMIT GTC
            格式与权限，不改变模拟账本。
          </p>
          <fieldset disabled={busy} className="grid gap-2 sm:grid-cols-3">
            <select className={field} name="side" aria-label="方向">
              <option value="BUY">买入</option>
              <option value="SELL">卖出</option>
            </select>
            <input
              className={field}
              name="price"
              placeholder={`限价 (${rules.quote})`}
              required
              inputMode="decimal"
            />
            <input
              className={field}
              name="quantity"
              placeholder={`数量 (${rules.base})`}
              required
              inputMode="decimal"
            />
            <input
              type="password"
              className={field}
              name="apiKey"
              autoComplete="new-password"
              placeholder="测试网 API Key"
              required
            />
            <input
              type="password"
              className={field}
              name="secret"
              autoComplete="new-password"
              placeholder="测试网 Secret"
              required
            />
            <button className={action} type="submit">
              仅校验订单
            </button>
          </fieldset>
        </form>
      )}
      <div role="status" className="mt-2 text-xs">
        {busy ? '连接测试网…' : message}
      </div>
    </details>
  )
}
