import type { ToolTraceEntry } from '../types'
import type { Language } from '../i18n/translations'

export function ToolTrace({
  entries,
  language,
}: {
  entries?: ToolTraceEntry[]
  language: Language
}) {
  if (!Array.isArray(entries)) return null
  const zh = language === 'zh'
  if (!entries.length) {
    return (
      <p className="px-2 py-1 text-xs text-[#848E9C]">
        {zh ? '本轮未调用工具' : 'No tools called this round'}
      </p>
    )
  }
  const errors = entries.filter((entry) => entry.status !== 'ok').length
  return (
    <details
      open
      className="rounded-lg border border-[#2B3139] bg-[#0B0E11] px-3 text-xs"
    >
      <summary className="cursor-pointer py-2 font-semibold text-[#EAECEF]">
        {zh
          ? `工具调用轨迹 · ${entries.length} 次`
          : `Tool calls · ${entries.length}`}
        {errors > 0 && (
          <span className="ml-2 text-[#F6465D]">
            {zh ? `${errors} 次失败` : `${errors} failed`}
          </span>
        )}
      </summary>
      <ol className="tabular-nums">
        {entries.map(({ kind, name, status, duration_ms, bytes }, index) => (
          <li
            key={index}
            className="flex flex-wrap items-center gap-2 border-t border-[#2B3139] py-2 text-[#B7BDC6]"
          >
            <span className="text-[#848E9C]">{index + 1}.</span>
            <span className="text-[#F0B90B]">
              {kind === 'skill' ? 'Skill' : 'MCP'}
            </span>
            <code className="min-w-0 flex-1 break-all text-[#EAECEF]">
              {name}
            </code>
            <span className="flex items-center gap-2 whitespace-nowrap">
              <span
                className={
                  status === 'ok' ? 'text-[#0ECB81]' : 'text-[#F6465D]'
                }
              >
                {status === 'ok' ? (zh ? '成功' : 'OK') : zh ? '失败' : 'Error'}
              </span>
              {duration_ms} ms · {bytes.toLocaleString()} B
            </span>
          </li>
        ))}
      </ol>
    </details>
  )
}
