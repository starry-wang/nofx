import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it } from 'vitest'
import { ToolTrace } from './ToolTrace'

it('distinguishes old decisions from explicit zero calls', () => {
  expect(renderToStaticMarkup(<ToolTrace language="zh" />)).toBe('')
  expect(
    renderToStaticMarkup(<ToolTrace language="zh" entries={[]} />)
  ).toContain('本轮未调用工具')
})

it('renders ordered metadata without tool inputs and outputs', () => {
  const data = [
    {
      kind: 'skill',
      name: 'SKILL.md',
      status: 'ok',
      duration_ms: 0,
      bytes: 123,
      args: 'secret-1',
    },
    {
      kind: 'mcp',
      name: 'oracle_snapshot',
      status: 'error',
      duration_ms: 43,
      bytes: 0,
      result: 'secret-2',
    },
  ]
  const html = renderToStaticMarkup(<ToolTrace language="zh" entries={data} />)
  expect(html.indexOf('SKILL.md')).toBeLessThan(html.indexOf('oracle_snapshot'))
  expect(html).toContain('1 次失败')
  expect(html).toContain('43 ms · 0 B')
  expect(html).not.toContain('secret-')
})
