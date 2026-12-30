import { useEffect, useState } from 'react'
import { api } from '../lib/api'
import { PublicStrategyCreator } from './DataPage'
import type { Strategy, StrategyConfig } from '../types'
import {
  ExtensionsEditor,
  extensionIssue,
} from '../components/strategy/ExtensionsEditor'
const panel = 'rounded-2xl border border-slate-200 bg-white p-5 space-y-4'
const field =
  'mt-1 block w-full rounded-lg border border-slate-300 bg-white p-2 text-slate-900'
const primary =
  'rounded-lg bg-blue-700 px-4 py-2 font-semibold text-white disabled:opacity-40'
const oracle = 'https://oracle.komako.me/mcp'
export function StrategyWorkspace() {
  const [items, list] = useState<Strategy[]>([]),
    [id, choose] = useState(''),
    [msg, status] = useState(''),
    [busy, setBusy] = useState(false)
  async function load(preferred = '') {
    try {
      const rows = await api.getStrategies()
      list(rows)
      choose(
        preferred ||
          rows.find((s) => s.config?.public_venue)?.id ||
          rows[0]?.id ||
          ''
      )
    } catch {
      status('读取策略失败，请刷新后重试')
    }
  }
  useEffect(() => {
    void load()
  }, [])
  const current = items.find((x) => x.id === id)
  return (
    <main className="mx-auto max-w-7xl space-y-5 px-5 py-8 text-sm text-slate-800">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold">策略工作室</h1>
          <p className="mt-2 text-slate-600">
            选择行情和规则 → 测试 → 在配置中绑定交易员。这里不会启动交易。
          </p>
        </div>
        <a className={primary} href="#new">
          ＋ 新建策略
        </a>
      </header>
      {msg && (
        <div role="status" className="rounded-lg bg-blue-50 p-3">
          {msg}
        </div>
      )}
      <div className="grid items-start gap-5 lg:grid-cols-[260px_minmax(0,1fr)]">
        <aside className={panel}>
          <h2 className="font-semibold">我的策略 · {items.length}</h2>
          {items.map((x) => (
            <button
              key={x.id}
              disabled={busy}
              onClick={() => {
                choose(x.id)
                status('')
              }}
              className={
                'block w-full rounded-xl p-3 text-left ' +
                (x.id === id ? 'bg-blue-50 text-blue-800' : 'bg-slate-50')
              }
            >
              <strong className="block break-words">{x.name}</strong>
              <small>
                {x.config?.public_venue?.toUpperCase() || '其他数据源'} ·{' '}
                {x.is_active ? '已激活' : '未激活'}
              </small>
            </button>
          ))}
          <a className="block text-blue-700" href="/traders">
            配置模型与扫描频率 →
          </a>
        </aside>
        <div className="min-w-0 space-y-4">
          {current?.config?.public_venue ? (
            <Editor
              key={id}
              row={current}
              busy={busy}
              onSave={async (name, config) => {
                setBusy(true)
                try {
                  const result = await api.createStrategy({
                    name,
                    description: '公开行情 · 私有策略副本',
                    config: {
                      ...config,
                      publish_config: {
                        is_public: false,
                        config_visible: false,
                      },
                    },
                  })
                  await load(result.id)
                  status('已保存为私有副本。原策略与交易员绑定不变。')
                } catch {
                  status('未能确认保存，请刷新核对策略列表。')
                } finally {
                  setBusy(false)
                }
              }}
            />
          ) : (
            <div className={panel}>
              {current
                ? '该策略不是公开行情模板，保留原配置。商业信号板未启用，不会请求付费数据。'
                : '请先创建一个公开行情模板。'}
            </div>
          )}
          <div className={panel}>
            <h2 className="font-bold">策略测试</h2>
            <div className="grid gap-3 sm:grid-cols-2">
              <a href="/paper" className="rounded-xl bg-slate-50 p-4">
                <b className="text-blue-700">规则回测与模拟 →</b>
                <p>
                  MA200、动量与基础模型回放。不会执行当前策略的 MCP 或实盘规则。
                </p>
              </a>
              <a href="/market?tab=data" className="rounded-xl bg-slate-50 p-4">
                <b className="text-blue-700">实时研究对照 →</b>
                <p>用同一行情比较是否加入 Oracle 的模型回复，不是收益回测。</p>
              </a>
            </div>
          </div>
          <div id="new" className="scroll-mt-24">
            <PublicStrategyCreator
              onCreated={(next) => {
                void load(next)
                status('模板已创建。请在上方查看，尚未绑定交易员。')
                window.scrollTo(0, 0)
              }}
            />
          </div>
        </div>
      </div>
    </main>
  )
}
function Editor({
  row,
  busy,
  onSave,
}: {
  row: Strategy
  busy: boolean
  onSave: (name: string, c: StrategyConfig) => void
}) {
  const [config, edit] = useState(row.config),
    [name, rename] = useState(row.name + ' · 副本'),
    [raw, args] = useState(
      JSON.stringify(row.config.extensions?.arguments || {}, null, 2)
    )
  const ai = config.ai_config,
    ext = config.extensions
  if (!ai?.risk_control) return <p>旧版配置仅供查看，请新建模板。</p>
  const risk = ai.risk_control
  const issue = extensionIssue(ext, raw, true)
  const connected =
    ext?.enabled &&
    ext.endpoint === oracle &&
    ext.tool === 'oracle_snapshot' &&
    ext.mode !== 'auto'
  return (
    <form
      className={panel}
      onSubmit={(e) => {
        e.preventDefault()
        if (!issue && !busy && name.trim()) onSave(name.trim(), config)
      }}
    >
      <div className="flex flex-wrap justify-between gap-2">
        <h2 className="text-lg font-bold">{row.name}</h2>
        <span className="text-slate-500">BTC / ETH · 公开行情</span>
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <label>
          副本名称
          <input
            className={field}
            value={name}
            maxLength={80}
            required
            onChange={(e) => rename(e.target.value)}
          />
        </label>
        <label>
          衍生品参考行情（不改变下单交易所）
          <select
            className={field}
            value={config.public_venue}
            onChange={(e) =>
              edit({
                ...config,
                public_venue: e.target.value as 'okx' | 'binance',
              })
            }
          >
            <option value="okx">OKX</option>
            <option value="binance">Binance</option>
          </select>
        </label>
      </div>
      <h3 className="font-bold">风险与执行</h3>
      <div className="grid gap-3 sm:grid-cols-3">
        {(
          [
            ['max_positions', '最大持仓数', 1, 2, 1],
            ['btc_eth_max_leverage', '建议杠杆上限（倍）', 1, 100, 1],
            ['max_margin_usage', '最大保证金占比（%）', 1, 100, 100],
          ] as const
        ).map(([k, label, min, max, factor]) => (
          <label key={k}>
            {label}
            <input
              type="number"
              required
              min={min}
              max={max}
              className={field}
              defaultValue={Math.round(risk[k] * factor)}
              onChange={(e) =>
                edit({
                  ...config,
                  ai_config: {
                    ...ai,
                    risk_control: {
                      ...risk,
                      [k]: Number(e.target.value) / factor,
                    },
                  },
                })
              }
            />
          </label>
        ))}
      </div>
      <p className="rounded-lg bg-amber-50 p-3 text-amber-950">
        AI 交易员没有账户最大回撤硬停机。Paper 的 15%
        回撤锁只用于模拟，提示词不能替代止损。扫描间隔在{' '}
        <a href="/traders" className="underline">
          配置 → 交易员编辑
        </a>{' '}
        中设置。
      </p>
      <label className="block">
        策略补充提示
        <textarea
          className={field}
          rows={3}
          value={ai.custom_prompt || ''}
          onChange={(e) =>
            edit({
              ...config,
              ai_config: { ...ai, custom_prompt: e.target.value },
            })
          }
        />
      </label>
      <div className="rounded-xl border border-slate-200 p-4">
        <strong>Digital Oracle · BTC 市场背景</strong>
        <p className="my-2 text-slate-600">
          实时决策前获取快照并加入模型输入，不用于历史回放。启用会替换当前副本的
          MCP 工具配置。
        </p>
        <button
          type="button"
          className="text-blue-700"
          onClick={() => {
            if (connected) {
              edit({ ...config, extensions: { ...ext, enabled: false } })
              return
            }
            if (
              ext?.enabled &&
              !window.confirm('替换当前草稿中的工具配置？不会修改原策略。')
            )
              return
            args('{"topic":"btc"}')
            edit({
              ...config,
              extensions: {
                enabled: true,
                mode: 'fixed',
                endpoint: oracle,
                tool: 'oracle_snapshot',
                arguments: { topic: 'btc' },
                skill: ext?.skill || '',
              },
            })
          }}
        >
          {connected ? '已开启 · 关闭此扩展' : '使用 Oracle 快照'}
        </button>
      </div>
      <details>
        <summary className="cursor-pointer font-medium">
          高级 · MCP 与 Skill {ext?.enabled ? '已启用' : '未启用'}
        </summary>
        <div className="mt-2 rounded-xl bg-slate-900 p-4">
          <ExtensionsEditor
            config={ext}
            raw={raw}
            disabled={busy}
            onChange={(extensions, text) => {
              edit({ ...config, extensions })
              args(text)
            }}
          />
        </div>
      </details>
      {issue && <p role="alert">{issue}</p>}
      <button
        className={primary}
        disabled={busy || !!issue || !name.trim()}
        type="submit"
      >
        保存为私有副本
      </button>
      <span className="ml-3 text-slate-500">不覆盖原策略，不启动交易</span>
    </form>
  )
}
