import { useEffect, useState, type FormEvent } from 'react'
import { api } from '../lib/api'
import type { AIModel } from '../types'
import { useLanguage } from '../contexts/LanguageContext'

const protocols = {
  directchat: ['OpenAI Chat Completions', '/chat/completions'],
  directresponses: ['OpenAI Responses', '/responses'],
  directanthropic: ['Anthropic Messages', '/messages'],
} as const
type Protocol = keyof typeof protocols
const input =
  'mt-1 block w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900 focus:ring-2 focus:ring-amber-400'
const btn =
  'rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm font-medium hover:border-amber-500 disabled:opacity-50'
const clean = (url: string) => url.trim().replace(/\/+$/, '')

export default function ModelsPage({
  research = false,
}: {
  research?: boolean
}) {
  const { language } = useLanguage()
  const t = (zh: string, en: string) => (language === 'zh' ? zh : en)
  const [models, setModels] = useState<AIModel[]>([])
  const [busy, setBusy] = useState(true)
  const [message, setMessage] = useState('')
  const [edit, setEdit] = useState<AIModel>()
  const [protocol, setProtocol] = useState<Protocol>('directchat')
  const [url, setUrl] = useState('')
  const [name, setName] = useState('')
  const [model, setModel] = useState('')
  const [secret, setSecret] = useState('')
  const [enabled, setEnabled] = useState(true)
  const needsKey =
    !edit?.has_api_key || clean(url) !== clean(edit?.customApiUrl || '')
  function start(m?: AIModel) {
    setEdit(m)
    setSecret('')
    setMessage('')
    setName(m?.name || '')
    setProtocol((m?.provider as Protocol) || 'directchat')
    setModel(m?.customModelName || '')
    setUrl(m?.customApiUrl || '')
    setEnabled(m?.enabled ?? true)
  }
  async function load() {
    setBusy(true)
    try {
      setModels(
        (await api.getModelConfigs()).filter((m) =>
          Object.prototype.hasOwnProperty.call(protocols, m.provider)
        )
      )
    } catch {
      setMessage(
        t('读取失败，请刷新。', 'Could not load models. Refresh to retry.')
      )
    } finally {
      setBusy(false)
    }
  }
  useEffect(() => {
    void load()
  }, [])
  async function save(e: FormEvent) {
    e.preventDefault()
    if (busy) return
    const base = clean(url)
    if (
      !name.trim() ||
      !model.trim() ||
      (needsKey && !secret.trim()) ||
      !/^https:\/\/[^?#@\s]+$/i.test(base) ||
      Object.values(protocols).some(([, suffix]) => base.endsWith(suffix))
    ) {
      setMessage(
        t(
          '请检查必填项；仅填 HTTPS 基础地址，不含接口后缀、密钥或查询参数。',
          'Check required fields and HTTPS base URL. Omit endpoint suffix, credentials and query.'
        )
      )
      return
    }
    setBusy(true)
    setMessage('')
    try {
      await api.updateModelConfigs({
        models: {
          [edit?.id || protocol]: {
            name: name.trim(),
            enabled,
            api_key: secret.trim(),
            custom_api_url: base,
            custom_model_name: model.trim(),
          },
        },
      })
      start()
      setMessage(
        t(
          '已保存。测试连接需单独确认。',
          'Saved. Testing requires confirmation.'
        )
      )
      await load()
    } catch (err) {
      const reason = err instanceof Error ? err.message : ''
      setMessage(reason.includes('HTTPS') ? t('地址校验未通过。请检查 HTTPS 基础地址、DNS 和企业内网授权。', 'URL rejected. Check HTTPS base URL, DNS and private gateway approval.') :
        reason.includes('API Key') ? t('新增模型或更换地址需填写新密钥。','A new model or endpoint requires a new API key.') :
        t('保存未确认，请检查登录状态和服务端加密配置。','Save unconfirmed. Check sign-in and server encryption configuration.'))
    } finally {
      setBusy(false)
    }
  }
  async function test(m: AIModel) {
    if (
      busy ||
      !window.confirm(
        `${m.name} · ${m.customModelName}\n${m.customApiUrl}${protocols[m.provider as Protocol][1]}\n${t('使用已保存的配置发送测试请求，可能产生费用。继续？', 'Test the saved configuration? Provider charges may apply.')}`
      )
    )
      return
    setBusy(true)
    setMessage('')
    try {
      await api.testDirectModel(m.id)
      setMessage(m.name + ' · ' + t('连接成功', 'Connected'))
    } catch {
      setMessage(
        m.name +
          ' · ' +
          t(
            '测试失败，请检查协议、端点、模型和授权。',
            'Test failed. Check protocol, endpoint, model and credentials.'
          )
      )
    } finally {
      setBusy(false)
    }
  }
  return (
    <section className="mx-auto max-w-6xl px-4 py-10 text-slate-900">
      <div className="rounded-2xl border border-slate-200 bg-slate-50 p-5 sm:p-8">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <h1 className="text-2xl font-bold">
            {t('自有模型', 'Direct models')}
          </h1>
          <a className={btn} href="/paper">
            {t('进入日线模拟 →', 'Open paper lab →')}
          </a>
        </div>
        <p className="my-3 text-sm text-slate-600">
          {t(
            '直连你指定的 HTTPS 服务，不需要钱包。保存不会发起推理；在模拟实验中选择已启用的配置。',
            'Connect directly over HTTPS. No wallet required. Saving does not run inference. Select an enabled model in Paper.'
          )}
        </p>
        {message && (
          <div
            role="status"
            className="my-4 rounded-lg bg-amber-100 p-3 text-sm"
          >
            {message}
          </div>
        )}
        <div className="mt-6 grid gap-6 lg:grid-cols-2">
          <form onSubmit={save} autoComplete="off">
            <fieldset
              disabled={busy}
              className="grid min-w-0 gap-4 rounded-xl border border-slate-200 bg-white p-5 text-sm"
            >
              <h2 className="font-semibold">
                {edit
                  ? t('编辑配置', 'Edit model')
                  : t('添加模型', 'Add model')}
              </h2>
              <label>
                {t('配置名称', 'Display name')}
                <input
                  className={input}
                  required
                  value={name}
                  maxLength={64}
                  onChange={(e) => setName(e.target.value)}
                />
              </label>
              <label>
                {t('协议', 'Protocol')}
                <select
                  className={input}
                  disabled={!!edit}
                  value={protocol}
                  onChange={(e) => setProtocol(e.target.value as Protocol)}
                >
                  {Object.entries(protocols).map(([id, [title]]) => (
                    <option key={id} value={id}>
                      {title}
                    </option>
                  ))}
                </select>
              </label>
              <div>
                <label>
                  Base URL
                  <input
                    className={input}
                    required
                    type="url"
                    value={url}
                    onChange={(e) => setUrl(e.target.value)}
                    placeholder="https://gateway.example.com/v1"
                  />
                </label>
                <p className="mt-2 text-xs text-slate-500">
                  {t(
                    '包含版本路径（如 /v1），自动追加',
                    'Include version (e.g. /v1). Appended:'
                  )}{' '}
                  <code>{protocols[protocol][1]}</code>
                </p>
              </div>
              <label>
                {t('模型 ID', 'Model ID')}
                <input
                  className={input}
                  required
                  value={model}
                  onChange={(e) => setModel(e.target.value)}
                />
              </label>
              <label>
                API Key
                <input
                  type="password"
                  className={input}
                  autoComplete="new-password"
                  value={secret}
                  required={needsKey}
                  placeholder={
                    needsKey
                      ? t(
                          '新增或更换地址必须填写',
                          'Required for new endpoints'
                        )
                      : t('留空保留原密钥', 'Leave empty to keep existing key')
                  }
                  onChange={(e) => setSecret(e.target.value)}
                />
              </label>
              <label className="flex items-center gap-2">
                <input
                  type="checkbox"
                  checked={enabled}
                  onChange={(e) => setEnabled(e.target.checked)}
                />
                {t('启用', 'Enabled')}
              </label>
              <div className="flex gap-3">
                <button
                  type="submit"
                  className="rounded-lg bg-amber-400 px-5 py-2 font-semibold"
                >
                  {t('保存配置', 'Save')}
                </button>
                <button className={btn} type="button" onClick={() => start()}>
                  {t('重置表单', 'Reset form')}
                </button>
              </div>
            </fieldset>
          </form>
          <div className="min-w-0 space-y-3">
            <h2 className="font-semibold">
              {t('已保存的配置', 'Saved models')} · {models.length}
            </h2>
            {!models.length && !busy && (
              <p className="text-sm text-slate-500">
                {t(
                  '尚无直连模型。可以添加多个同协议配置。',
                  'No direct models yet. You can add multiple models per protocol.'
                )}
              </p>
            )}
            {models.map((m) => (
              <article
                key={m.id}
                className="space-y-2 break-words rounded-xl border border-slate-200 bg-white p-5"
              >
                <div className="flex justify-between gap-4">
                  <strong>{m.name}</strong>
                  <span className="shrink-0 text-sm">
                    {m.enabled
                      ? t('已启用', 'Enabled')
                      : t('已停用', 'Disabled')}
                  </span>
                </div>
                <p className="text-sm">
                  {protocols[m.provider as Protocol][0]} · {m.customModelName}
                </p>
                <p className="break-all text-xs text-slate-500">
                  {m.customApiUrl}
                </p>
                <div className="flex gap-3">
                  <button
                    className={btn}
                    disabled={busy}
                    onClick={() => start(m)}
                  >
                    {t('编辑', 'Edit')}
                  </button>
                  <button
                    className={btn}
                    disabled={busy}
                    onClick={() => test(m)}
                  >
                    {t('测试连接', 'Test connection')}
                  </button>
                </div>
              </article>
            ))}
            {!research && (
              <a
                className="inline-block text-sm text-slate-500 underline"
                href="/welcome"
              >
                {t('可选：Claw402 钱包服务', 'Optional: Claw402 wallet')}
              </a>
            )}
          </div>
        </div>
      </div>
    </section>
  )
}
