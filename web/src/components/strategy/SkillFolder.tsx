import { useState } from 'react'

type Files = Record<string, string>
export const byteCount = (s: string) => new TextEncoder().encode(s).length
export const maxFile = 65536
const maxTotal = 4 * maxFile
const maxCount = 32
type T = (zh: string, en: string) => string
export function allowedPath(path: string) {
  if (byteCount(path) > 240) return false
  return (
    /^(references|scripts|assets)\//.test(path) &&
    !path.includes('..') &&
    !/[\\\x00-\x1f\x7f]/.test(path) &&
    path.split('/').every((part) => part && !part.startsWith('.')) &&
    /\.(md|txt|json|yaml|yml|csv|py|js|ts|sh|go|sql)$/i.test(path)
  )
}
export function fileIssue(files: Files, t: T) {
  const entries = Object.entries(files)
  if (
    entries.length > maxCount ||
    entries.reduce((sum, [, s]) => sum + byteCount(s), 0) > maxTotal
  )
    return t(
      '最多 32 份配套文件，合计 256 KiB。',
      'Up to 32 companion files, 256 KiB total.'
    )
  if (
    entries.some(
      ([path, text]) =>
        !allowedPath(path) ||
        typeof text !== 'string' ||
        text.includes('\0') ||
        byteCount(text) > maxFile
    )
  )
    return t(
      '配套文件路径、格式或大小无效。',
      'Invalid companion file path, content or size.'
    )
  return ''
}
export async function readText(file: File) {
  if (file.size > maxFile) throw Error(file.name)
  const text = new TextDecoder('utf-8', { fatal: true }).decode(
    await file.arrayBuffer()
  )
  if (text.includes('\0')) throw Error(file.name)
  return text
}
type Candidate = { path: string; file: File }
export function SkillFolder({
  files,
  t,
  btn,
  apply,
  remove,
}: {
  files: Files
  t: T
  btn: string
  apply: (skill: string, files: Files) => void
  remove: (files: Files) => void
}) {
  const [batch, setBatch] = useState<{
    root: File
    extras: Candidate[]
    ignored: number
  } | null>(null)
  const [chosen, choose] = useState<string[]>([])
  const [issue, fail] = useState('')
  const [peek, show] = useState<{ path: string; text: string } | null>(null)
  const [busy, lock] = useState(false)
  function cancel() {
    setBatch(null)
    choose([])
    fail('')
    show(null)
  }
  function select(input: File[]) {
    cancel()
    const all = input.map((file) => ({
      path: file.webkitRelativePath.split('/').slice(1).join('/'),
      file,
    }))
    const root = all.find((v) => v.path === 'SKILL.md')?.file
    if (!root || root.size > maxFile)
      return fail(
        t(
          '目录根部需要 SKILL.md，最大 64 KiB。',
          'Select a folder with root SKILL.md, up to 64 KiB.'
        )
      )
    const extras = all.filter(
      (v) => allowedPath(v.path) && v.file.size <= maxFile
    )
    setBatch({ root, extras, ignored: all.length - extras.length - 1 })
  }
  const picked = batch?.extras.filter((v) => chosen.includes(v.path)) || []
  const size = picked.reduce((n, v) => n + v.file.size, 0)
  const invalid = t(
    '请选择不含二进制内容的 UTF-8 文本。',
    'Only plain UTF-8 text is supported.'
  )
  async function inspect(v: Candidate) {
    fail('')
    lock(true)
    show(null)
    try {
      show({ path: v.path, text: await readText(v.file) })
    } catch {
      fail(v.path + ': ' + invalid)
    } finally {
      lock(false)
    }
  }
  async function confirm() {
    if (!batch || size > maxTotal || picked.length > maxCount) return
    fail('')
    lock(true)
    try {
      const skill = await readText(batch.root)
      if (!skill.trim()) return fail(t('SKILL.md 为空。', 'Empty SKILL.md.'))
      const selected: Files = {}
      for (const v of picked) {
        try {
          selected[v.path] = await readText(v.file)
        } catch {
          return fail(v.path + ': ' + invalid)
        }
      }
      const error = fileIssue(selected, t)
      if (error) return fail(error)
      apply(skill, selected)
      cancel()
    } catch {
      fail('SKILL.md: ' + invalid)
    } finally {
      lock(false)
    }
  }
  return (
    <fieldset className="min-w-0 space-y-2" disabled={busy}>
      <p className="text-[#9DA8B7] leading-relaxed">
        {t(
          '选目录后在本机预览，配套文件默认不选。仅支持 references/、scripts/、assets/ 下的 UTF-8 文本，每份 ≤64 KiB。脚本只供读取，不执行；如需执行，请另行封装为受控 MCP 服务。',
          'Preview locally. Companion files are opt-in: UTF-8 text in references/, scripts/ or assets/, ≤64 KiB each. Scripts are read-only. For execution use a separately controlled MCP service.'
        )}
      </p>
      <label className={btn + ' cursor-pointer inline-block'}>
        {t('选择 Skill 文件夹', 'Select Skill folder')}
        <input
          type="file"
          multiple
          className="sr-only"
          ref={(el) => {
            el?.setAttribute('webkitdirectory', '')
          }}
          onChange={(e) => {
            const list = Array.from(e.target.files || [])
            e.target.value = ''
            if (list.length) select(list)
          }}
        />
      </label>
      {batch && (
        <div className="space-y-2 rounded-md bg-[#0B0E11] p-3">
          <p>
            {t(
              '目录预览 · 不支持或过大的文件已忽略：',
              'Preview · unsupported or oversized files skipped: '
            )}
            {batch.ignored}
          </p>
          <div className="max-h-52 overflow-auto">
            {[{ file: batch.root, path: 'SKILL.md' }, ...batch.extras].map(
              (v) => (
                <div key={v.path} className="flex gap-2 py-1.5 items-center">
                  <label className="flex-1 min-w-0 break-all">
                    <input
                      type="checkbox"
                      disabled={v.file === batch.root}
                      checked={v.file === batch.root || chosen.includes(v.path)}
                      onChange={(e) =>
                        choose(
                          e.target.checked
                            ? [...chosen, v.path]
                            : chosen.filter((x) => x !== v.path)
                        )
                      }
                    />{' '}
                    {v.path} · {v.file.size} B
                  </label>
                  <button
                    type="button"
                    className="text-[#F0B90B]"
                    onClick={() => void inspect(v)}
                  >
                    {t('预览', 'View')}
                  </button>
                </div>
              )
            )}
          </div>
          {peek && (
            <div>
              <p className="break-all">{peek.path}</p>
              <pre className="overflow-auto max-h-40 whitespace-pre-wrap break-words">
                {peek.text}
              </pre>
            </div>
          )}
          <p>
            {t('配套文件', 'Companions')} {picked.length}/32 ·{' '}
            {(size / 1024).toFixed(1)}/256 KiB
          </p>
          <p className="text-[#F0B90B]">
            {t(
              '确认将替换当前 Skill 和配套文件。保存、预览或测试会将已导入内容发送到 NOFX 后端，请排除私密信息。',
              'Confirm to replace the current Skill and files. Saving, previewing or testing sends imported content to NOFX. Exclude private data.'
            )}
          </p>
          <div className="flex gap-2">
            <button
              type="button"
              className={btn}
              disabled={size > maxTotal || picked.length > maxCount}
              onClick={() => void confirm()}
            >
              {t('确认导入', 'Confirm import')}
            </button>
            <button className={btn} type="button" onClick={cancel}>
              {t('取消', 'Cancel')}
            </button>
          </div>
        </div>
      )}
      {issue && (
        <p role="alert" className="text-red-400 break-words">
          {issue}
        </p>
      )}
      {Object.entries(files).map(([path, text]) => (
        <div key={path} className="flex items-start gap-2">
          <details className="flex-1 min-w-0">
            <summary className="cursor-pointer break-all">
              {path} · {byteCount(text)} B
            </summary>
            <pre className="max-h-40 overflow-auto whitespace-pre-wrap break-words">
              {text}
            </pre>
          </details>
          <button
            type="button"
            className="text-red-400"
            onClick={() => {
              const copy = { ...files }
              delete copy[path]
              remove(copy)
            }}
          >
            {t('删除', 'Remove')}
          </button>
        </div>
      ))}
    </fieldset>
  )
}
