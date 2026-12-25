import { useEffect, useState } from 'react'
import type { StrategyConfig } from '../../types'
import { useLanguage } from '../../contexts/LanguageContext'

type Config = NonNullable<StrategyConfig['extensions']>
type Item = { id: string; name: string }
const base = `${import.meta.env.VITE_API_BASE || ''}/api/extensions/templates`

export function ExtensionLibrary({
  token,
  config,
  issue,
  onLoad,
}: {
  token: string
  config: Config
  issue: string
  onLoad: (value: Config) => void
}) {
  const { language } = useLanguage()
  const t = (zh: string, en: string) => (language === 'zh' ? zh : en)
  const [items, setItems] = useState<Item[]>([])
  const [id, setID] = useState('')
  const [name, setName] = useState('')
  const [message, setMessage] = useState('')
  const [active, setActive] = useState(false)
  const [busy, setBusy] = useState(false)
  const selected = items.find((i) => i.id === id)
  useEffect(() => {
    if (!active) return
    const ctrl = new AbortController()
    setBusy(true)
    setMessage('')
    fetch(base, {
      headers: { Authorization: `Bearer ${token}` },
      signal: ctrl.signal,
    })
      .then(async (r) => {
        const data = await r.json()
        if (!r.ok) throw Error(data.error || `HTTP ${r.status}`)
        if (!ctrl.signal.aborted) {
          setItems(data.templates)
          setID('')
        }
      })
      .catch((e) => {
        if (!ctrl.signal.aborted) setMessage(String(e))
      })
      .finally(() => {
        if (!ctrl.signal.aborted) setBusy(false)
      })
    return () => ctrl.abort()
  }, [active, token])
  async function request(action: 'POST' | 'GET' | 'DELETE') {
    const save = action === 'POST'
    if (!save && !selected) return
    if (
      !save &&
      !window.confirm(
        action === 'DELETE'
          ? t(
              `删除「${selected?.name}」？不影响已应用的策略。`,
              'Delete this template? Existing strategies are unaffected.'
            )
          : t(
              '覆盖当前编辑的扩展配置？载入后默认关闭。',
              'Replace extension settings? Review and enable after loading.'
            )
      )
    )
      return
    setBusy(true)
    setMessage('')
    try {
      const r = await fetch(save ? base : `${base}/${encodeURIComponent(id)}`, {
        method: action,
        headers: {
          Authorization: `Bearer ${token}`,
          'Content-Type': 'application/json',
        },
        body: save ? JSON.stringify({ name: name.trim(), config }) : undefined,
      })
      const data = await r.json()
      if (!r.ok) throw Error(data.error || `HTTP ${r.status}`)
      if (save) {
        setItems([data, ...items])
        setID(data.id)
        setName('')
        setMessage(t('已保存至当前账号。', 'Saved to your account.'))
      } else if (action === 'DELETE') {
        setItems(items.filter((i) => i.id !== id))
        setID('')
        setMessage(t('已删除模板。', 'Template deleted.'))
      } else {
        onLoad({ ...data.config, enabled: false })
        setMessage(
          t(
            '已载入，核对后请手动启用并保存策略。',
            'Loaded. Review, enable and save the strategy.'
          )
        )
      }
    } catch (e) {
      setMessage(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }
  const btn =
    'rounded-md bg-[#2B3139] px-3 py-1.5 text-[#F0B90B] disabled:opacity-40 hover:bg-white/10 whitespace-nowrap'
  const field =
    'min-w-0 flex-1 bg-[#0B0E11] border border-[#2B3139] rounded-md px-2 py-1.5'
  return (
    <details
      className="rounded-md border border-[#2B3139] p-3"
      onToggle={(e) => setActive(e.currentTarget.open)}
    >
      <summary className="cursor-pointer text-[#F0B90B]">
        {t('我的 MCP + Skill 模板库', 'My MCP + Skill templates')}
      </summary>
      <fieldset disabled={busy} className="mt-3 min-w-0 space-y-2">
        <div className="flex gap-2">
          <select
            className={field}
            aria-label={t('选择模板', 'Select template')}
            value={id}
            onChange={(e) => setID(e.target.value)}
          >
            <option value="">
              {busy
                ? t('处理中…', 'Working…')
                : items.length
                  ? t('选择模板', 'Select template')
                  : t('暂无模板', 'No templates yet')}
            </option>
            {items.map((i) => (
              <option value={i.id} key={i.id}>
                {i.name}
              </option>
            ))}
          </select>
          <button
            type="button"
            className={btn}
            disabled={!id}
            onClick={() => request('GET')}
          >
            {t('载入', 'Load')}
          </button>
          <button
            type="button"
            className={btn}
            disabled={!id}
            onClick={() => request('DELETE')}
          >
            {t('删除', 'Delete')}
          </button>
        </div>
        <div className="flex gap-2">
          <input
            className={field}
            placeholder={t('模板名称', 'Template name')}
            maxLength={60}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <button
            type="button"
            className={btn}
            disabled={!name.trim() || !!issue}
            onClick={() => request('POST')}
          >
            {t('存为模板', 'Save as template')}
          </button>
        </div>
        <p className="text-[#848E9C]">
          {t(
            '保存当前扩展与勾选的附件，供本人其他策略复制使用。请勿包含密钥。',
            'Copies settings and selected files for your other strategies. Do not include secrets.'
          )}
        </p>
        {message && (
          <p role="status" className="text-[#F0B90B]">
            {message}
          </p>
        )}
      </fieldset>
    </details>
  )
}
