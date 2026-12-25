import { useState } from 'react'
import { useAuth } from '../../contexts/AuthContext'
import { useLanguage } from '../../contexts/LanguageContext'
import type { StrategyConfig } from '../../types'

type Config = NonNullable<StrategyConfig['extensions']>
type Tool = { name: string; description?: string; inputSchema?: unknown }
const oracle = 'http://127.0.0.1:8010/mcp'
const limit = 65536
const empty: Config = {
  enabled: false,
  endpoint: '',
  tool: '',
  arguments: {},
  skill: '',
}
const bytes = (s: string) => new TextEncoder().encode(s).length
function parse(raw: string): Record<string, unknown> | null {
  try {
    const v = JSON.parse(raw)
    return v && typeof v === 'object' && !Array.isArray(v) ? v : null
  } catch {
    return null
  }
}
function validEndpoint(endpoint: string) {
  if (endpoint === oracle) return true
  try {
    const u = new URL(endpoint)
    return u.protocol === 'https:' && !u.username && !u.password && !u.hash
  } catch {
    return false
  }
}
export function extensionIssue(
  c: Config | undefined,
  raw: string,
  zh: boolean
) {
  if (!parse(raw))
    return zh
      ? '工具参数必须是 JSON 对象，例如 {}。'
      : 'Arguments must be a JSON object, e.g. {}.'
  if (!c) return ''
  if (bytes(c.skill || '') > limit)
    return zh ? 'Skill 超过 64 KiB。' : 'Skill exceeds 64 KiB.'
  if (c.endpoint && !validEndpoint(c.endpoint))
    return zh
      ? '请使用公开 HTTPS 地址或本机 Digital Oracle。'
      : 'Use public HTTPS or local Digital Oracle.'
  if (
    c.enabled &&
    (!!c.endpoint !== !!c.tool?.trim() || (!c.endpoint && !c.skill?.trim()))
  )
    return zh
      ? '请填写 Skill 或完整的 MCP 地址和工具名。'
      : 'Provide a Skill or both endpoint and tool.'
  return ''
}
export function ExtensionsEditor({
  config,
  raw,
  disabled,
  onChange,
}: {
  config?: Config
  raw: string
  disabled: boolean
  onChange: (c: Config, raw: string) => void
}) {
  const { token } = useAuth()
  const { language } = useLanguage()
  const t = (zh: string, en: string) => (language === 'zh' ? zh : en)
  const c = { ...empty, ...config }
  const [tools, setTools] = useState<Tool[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [result, setResult] = useState<string | null>(null)
  const selected = tools.find((v) => v.name === c.tool)
  function patch(fields: Partial<Config>, text = raw) {
    setError('')
    setResult(null)
    if (fields.endpoint !== undefined) setTools([])
    onChange({ ...c, ...fields, arguments: parse(text) || {} }, text)
  }
  async function request(action: 'list' | 'call') {
    const args = parse(raw)
    if (
      !token ||
      !validEndpoint(c.endpoint) ||
      (action === 'call' && (!args || !c.tool.trim()))
    )
      return
    setBusy(true)
    setError('')
    setResult(null)
    try {
      const r = await fetch(
        `${import.meta.env.VITE_API_BASE || ''}/api/extensions/${action}`,
        {
          method: 'POST',
          headers: {
            Authorization: `Bearer ${token}`,
            'Content-Type': 'application/json',
          },
          body: JSON.stringify(
            action === 'list'
              ? { endpoint: c.endpoint }
              : { endpoint: c.endpoint, tool: c.tool, arguments: args }
          ),
        }
      )
      const body = await r.json()
      if (!r.ok) throw Error(body.error || `HTTP ${r.status}`)
      if (action === 'list') {
        setTools(body.tools || [])
        if (!body.tools?.length) setError(t('未发现工具', 'No tools found'))
      } else setResult(body.result)
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }
  async function upload(file: File) {
    setBusy(true)
    try {
      if (!/\.md$/i.test(file.name) || file.size > limit) throw Error()
      const skill = new TextDecoder('utf-8', { fatal: true }).decode(
        await file.arrayBuffer()
      )
      if (skill.includes('\0')) throw Error()
      patch({ skill })
    } catch {
      setError(
        t(
          '请上传 UTF-8 Markdown 文件，最大 64 KiB。',
          'Upload UTF-8 Markdown, up to 64 KiB.'
        )
      )
    } finally {
      setBusy(false)
    }
  }
  const input =
    'w-full rounded-md bg-[#0B0E11] border border-[#2B3139] px-2 py-2 text-[#EAECEF] font-mono focus:border-[#F0B90B] outline-none'
  const btn =
    'text-xs rounded-md bg-[#2B3139] px-3 py-1.5 text-[#F0B90B] disabled:opacity-40 hover:bg-white/10'
  return (
    <fieldset
      className="min-w-0 space-y-3 text-xs text-[#EAECEF]"
      disabled={disabled || busy}
    >
      <label className="flex items-center gap-2">
        <input
          type="checkbox"
          checked={!!c.enabled}
          onChange={(e) => patch({ enabled: e.target.checked })}
        />
        {t('启用策略扩展', 'Enable strategy extensions')}
      </label>
      <p className="text-[#9DA8B7] leading-relaxed">
        {t(
          '随当前用户策略保存。MCP 和 Skill 可单独使用。启用后，预览、测试与实时 AI 决策会向工具发送指定参数，将结果和 Skill 加入用户提示词。回测不调用。仅使用可信只读工具，请勿填写密钥。',
          'Saved with your strategy. Use either or both. When enabled, preview, tests and live AI decisions send the configured arguments to the tool and include results and Skill in the user prompt. No backtest calls. Trusted read-only tools only; no secrets.'
        )}
      </p>
      {disabled && (
        <p>
          {t('复制默认策略后可编辑。', 'Copy the default strategy to edit.')}
        </p>
      )}
      <div className="flex items-center justify-between gap-2 flex-wrap">
        <span>MCP · Streamable HTTP</span>
        <button
          type="button"
          className={btn}
          onClick={() =>
            patch(
              { endpoint: oracle, tool: 'oracle_snapshot' },
              JSON.stringify({ topic: 'btc_crypto' }, null, 2)
            )
          }
        >
          Digital Oracle · BTC
        </button>
        <button
          type="button"
          className={btn}
          onClick={() => patch({ endpoint: '', tool: '' }, '{}')}
        >
          {t('清除 MCP', 'Clear MCP')}
        </button>
      </div>
      <input
        aria-label="MCP URL"
        className={input}
        placeholder="https://example.com/mcp"
        value={c.endpoint || ''}
        onChange={(e) =>
          patch({ endpoint: e.target.value.trim(), tool: '' }, '{}')
        }
      />
      <div className="flex gap-2 flex-wrap">
        <button
          type="button"
          className={btn}
          disabled={!validEndpoint(c.endpoint)}
          onClick={() => request('list')}
        >
          {t('发现工具', 'Discover tools')}
        </button>
        {tools.length > 0 && (
          <select
            className="min-w-0 flex-1 bg-[#0B0E11] rounded-md"
            aria-label="MCP tools"
            value={selected?.name || ''}
            onChange={(e) => patch({ tool: e.target.value }, '{}')}
          >
            <option value="">
              {t('选择工具', 'Select tool')} ({tools.length})
            </option>
            {tools.map((v) => (
              <option key={v.name} value={v.name}>
                {v.name}
              </option>
            ))}
          </select>
        )}
      </div>
      <input
        className={input}
        aria-label="MCP tool"
        placeholder={t('工具名', 'Tool name')}
        value={c.tool || ''}
        onChange={(e) => patch({ tool: e.target.value.trim() })}
      />
      {selected && (
        <details>
          <summary className="cursor-pointer text-[#F0B90B]">
            inputSchema · {selected.name}
          </summary>
          <p className="break-words my-2">{selected.description}</p>
          <pre className="max-h-44 overflow-auto">
            {JSON.stringify(selected.inputSchema || {}, null, 2)}
          </pre>
        </details>
      )}
      <label className="block">
        {t('工具参数', 'Arguments')} · JSON
        <textarea
          className={input + ' mt-1'}
          rows={4}
          value={raw}
          aria-invalid={!parse(raw)}
          onChange={(e) => patch({}, e.target.value)}
        />
      </label>
      <button
        type="button"
        className={btn}
        disabled={!validEndpoint(c.endpoint) || !c.tool?.trim() || !parse(raw)}
        onClick={() => request('call')}
      >
        {t('试调用（立即发送参数）', 'Test call (sends arguments now)')}
      </button>
      {busy && <span role="status"> {t('处理中…', 'Working…')}</span>}
      {result !== null && (
        <pre className="max-h-60 overflow-auto whitespace-pre-wrap break-words p-2 bg-[#0B0E11]">
          {result}
        </pre>
      )}
      <div className="flex gap-2 justify-between items-center flex-wrap">
        <span>Skill · Markdown</span>
        <label className={btn + ' cursor-pointer'}>
          {t('导入 SKILL.md', 'Import SKILL.md')}
          <input
            type="file"
            accept=".md,text/markdown"
            className="sr-only"
            onChange={(e) => {
              const file = e.target.files?.[0]
              e.target.value = ''
              if (file) void upload(file)
            }}
          />
        </label>
      </div>
      <textarea
        aria-label="Skill Markdown"
        className={input}
        rows={6}
        placeholder={t(
          '输入方法论，仅使用文本，不执行脚本。',
          'Instructions as text only. No scripts executed.'
        )}
        value={c.skill || ''}
        onChange={(e) => patch({ skill: e.target.value })}
      />
      <p className="text-[#9DA8B7]">
        UTF-8 · {bytes(c.skill || '')} / 65536 bytes
      </p>
      {error && (
        <p role="alert" className="text-red-400 break-words">
          {error}
        </p>
      )}
    </fieldset>
  )
}
