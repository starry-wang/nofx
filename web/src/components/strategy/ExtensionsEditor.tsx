import { useState } from 'react'
import { useAuth } from '../../contexts/AuthContext'
import { useLanguage } from '../../contexts/LanguageContext'
import type { StrategyConfig } from '../../types'
import { SkillFolder, fileIssue } from './SkillFolder'
import { ExtensionLibrary } from './ExtensionLibrary'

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
    return (
      u.protocol === 'https:' &&
      !u.username &&
      !u.password &&
      !u.hash &&
      !u.search
    )
  } catch {
    return false
  }
}
export function extensionIssue(
  c: Config | undefined,
  raw: string,
  zh: boolean
) {
  if (c?.mode !== 'auto' && !parse(raw))
    return zh
      ? '工具参数必须是 JSON 对象，例如 {}。'
      : 'Arguments must be a JSON object, e.g. {}.'
  if (!c) return ''
  const files = c.files || {}
  if (Object.keys(files).length) {
    if (c.mode !== 'auto')
      return zh
        ? '配套文件仅支持自动模式，请切换或删除配套文件。'
        : 'Use auto mode or remove companion files.'
    if (!c.skill?.trim())
      return zh ? '请填写 SKILL.md 内容。' : 'Provide SKILL.md instructions.'
    const issue = fileIssue(files, (a, b) => (zh ? a : b))
    if (issue) return issue
  }
  if (bytes(c.skill || '') > limit)
    return zh ? 'Skill 超过 64 KiB。' : 'Skill exceeds 64 KiB.'
  if (c.endpoint && !validEndpoint(c.endpoint))
    return zh
      ? '请使用公开 HTTPS 地址或本机 Digital Oracle。'
      : 'Use public HTTPS or local Digital Oracle.'
  if (c.mode === 'auto') {
    if ((c.allowed_tools || []).length > 12)
      return zh ? '最多允许 12 个工具。' : 'Up to 12 tools.'
    if (c.enabled && (c.endpoint ? !c.allowed_tools?.length : !c.skill?.trim()))
      return zh
        ? '请发现并勾选工具；仅使用 Skill 时请清除 MCP 地址并填写 Skill。'
        : 'Discover and allow tools, or clear MCP and provide a Skill.'
    return ''
  }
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
  const { token, user } = useAuth()
  const { language } = useLanguage()
  const t = (zh: string, en: string) => (language === 'zh' ? zh : en)
  const c = { ...empty, ...config }
  const auto = c.mode === 'auto'
  const allowed = c.allowed_tools || []
  const [tools, setTools] = useState<Tool[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [result, setResult] = useState<string | null>(null)
  const selected = tools.find((v) => v.name === c.tool)
  function patch(fields: Partial<Config>, text = raw) {
    setError('')
    setResult(null)
    if (fields.endpoint !== undefined) {
      setTools([])
      fields.allowed_tools = []
    }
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
      if (!r.ok || body.error) throw Error(body.error || `HTTP ${r.status}`)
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
      {token && !disabled && (
        <ExtensionLibrary
          key={user?.id}
          token={token}
          config={c}
          issue={extensionIssue({ ...c, enabled: true }, raw, language === 'zh')}
          onLoad={(next) => {
            setError('')
            setTools([])
            setResult(null)
            onChange(next, JSON.stringify(next.arguments || {}, null, 2))
          }}
        />
      )}
      <label className="flex items-center gap-2">
        <input
          type="checkbox"
          checked={!!c.enabled}
          onChange={(e) => patch({ enabled: e.target.checked })}
        />
        {t('启用策略扩展', 'Enable strategy extensions')}
      </label>
      <div className="flex gap-2">
        {(['fixed', 'auto'] as const).map((mode) => (
          <button
            type="button"
            className={btn + ' aria-pressed:ring-1 aria-pressed:ring-[#F0B90B]'}
            aria-pressed={(c.mode || 'fixed') === mode}
            key={mode}
            onClick={() => {
              if ((c.mode || 'fixed') !== mode)
                patch({ mode, tool: '', allowed_tools: [] }, '{}')
            }}
          >
            {mode === 'auto'
              ? t('自动 · 模型按需调用', 'Auto · model chooses')
              : t('固定工具与参数', 'Fixed tool & arguments')}
          </button>
        ))}
      </div>
      <p className="text-[#9DA8B7] leading-relaxed">
        {auto
          ? t(
              '测试和实时决策时，模型按需读取 Skill 与配套文件，并可自行生成参数调用勾选的工具。预览不调用。切换模式或地址会重置工具及参数。',
              'During tests and live decisions the model may read Skill files and choose allowed tools and arguments. Preview does not call tools. Changing mode or URL resets selections and arguments.'
            )
          : t(
              '启用后，预览、测试和实时决策都会使用指定参数调用所选工具。配套文件请切换到自动模式。',
              'When enabled, preview, tests and live decisions call the configured tool with fixed arguments. Switch to auto for companion files.'
            )}
      </p>
      <p className="text-[#F0B90B] leading-relaxed">
        {t(
          '仅使用可信只读工具。参数可能包含策略数据并发往外部服务；工具结果和 Skill 内容可能发送给模型。请勿填入密钥或隐私。可仅使用 Skill；回测不调用。',
          'Trusted read-only tools only. Arguments may disclose strategy data to external services. Tool outputs and Skill content may reach your model. No secrets or private data. Skill-only supported. No backtest calls.'
        )}
      </p>
      {disabled && (
        <p>
          {t('复制默认策略后可编辑。', 'Copy the default strategy to edit.')}
        </p>
      )}
      <div className="flex items-center justify-between gap-2 flex-wrap">
        <span>MCP · Streamable HTTP</span>
        {[oracle, 'https://oracle.komako.me/mcp'].map((endpoint) => (
          <button
            key={endpoint}
            type="button"
            className={btn}
            onClick={() =>
              patch(
                { endpoint, tool: auto ? '' : 'oracle_snapshot' },
                auto ? '{}' : JSON.stringify({ topic: 'btc_crypto' }, null, 2)
              )
            }
          >
            Digital Oracle ·{' '}
            {endpoint === oracle ? t('本机', 'Local') : t('官方', 'Official')}
          </button>
        ))}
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
        {!auto && tools.length > 0 && (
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
      {auto ? (
        <div className="space-y-2">
          <p>
            {t('允许模型调用', 'Allowed tools')} · {allowed.length}/12
          </p>
          {allowed
            .filter((name) => !tools.some((v) => v.name === name))
            .map((name) => (
              <label key={name} className="block break-all">
                <input
                  type="checkbox"
                  checked
                  onChange={() =>
                    patch({ allowed_tools: allowed.filter((x) => x !== name) })
                  }
                />{' '}
                {name} ·{' '}
                {t('未重新确认，点击发现工具', 'Unverified; rediscover')}
              </label>
            ))}
          <div className="max-h-64 overflow-auto space-y-2">
            {tools.map((v) => (
              <div key={v.name} className="border-b border-[#2B3139] pb-2">
                <label className="break-all">
                  <input
                    type="checkbox"
                    checked={allowed.includes(v.name)}
                    disabled={!allowed.includes(v.name) && allowed.length >= 12}
                    onChange={(e) =>
                      patch({
                        allowed_tools: e.target.checked
                          ? [...allowed, v.name]
                          : allowed.filter((name) => name !== v.name),
                      })
                    }
                  />{' '}
                  {v.name}
                </label>
                <p className="text-[#9DA8B7] my-1 break-words">
                  {v.description}
                </p>
                <details>
                  <summary className="cursor-pointer text-[#F0B90B]">
                    inputSchema
                  </summary>
                  <pre className="max-h-40 overflow-auto">
                    {JSON.stringify(v.inputSchema || {}, null, 2)}
                  </pre>
                </details>
              </div>
            ))}
          </div>
        </div>
      ) : (
        <>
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
            disabled={
              !validEndpoint(c.endpoint) || !c.tool?.trim() || !parse(raw)
            }
            onClick={() => request('call')}
          >
            {t('试调用（立即发送参数）', 'Test call (sends arguments now)')}
          </button>
        </>
      )}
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
      {(auto || Object.keys(c.files || {}).length > 0) && (
        <SkillFolder
          files={c.files || {}}
          t={t}
          btn={btn}
          apply={(skill, files) => patch({ skill, files })}
          remove={(files) => patch({ files })}
        />
      )}
      {error && (
        <p role="alert" className="text-red-400 break-words">
          {error}
        </p>
      )}
    </fieldset>
  )
}
