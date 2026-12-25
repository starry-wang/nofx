import { it, expect } from 'vitest'
import { allowedPath, fileIssue } from './SkillFolder'
import { extensionIssue } from './ExtensionsEditor'

const base = {
  enabled: true,
  endpoint: '',
  tool: '',
  arguments: {},
  skill: '分析',
  mode: 'auto' as const,
}
it('accepts skill-only and requires opt-in tools on an MCP endpoint', () => {
  expect(extensionIssue(base, '{}', true)).toBe('')
  const enabled = { ...base, endpoint: 'https://oracle.komako.me/mcp' }
  expect(extensionIssue(enabled, '{}', true)).not.toBe('')
  expect(
    extensionIssue({ ...enabled, allowed_tools: ['a', 'b'] }, '{}', true)
  ).toBe('')
  expect(
    extensionIssue(
      { ...enabled, allowed_tools: Array(13).fill('a') },
      '{}',
      true
    )
  ).not.toBe('')
})
it('restricts companions to allowed folders and bounded text', () => {
  expect(allowedPath('references/data.md')).toBe(true)
  for (const path of [
    'references/.private.txt',
    'scripts/../x.py',
    'assets/a.bin',
    'src/a.js',
  ])
    expect(allowedPath(path)).toBe(false)
  expect(
    fileIssue({ 'scripts/file.py': '汉'.repeat(24000) }, (a) => a)
  ).not.toBe('')
  expect(
    fileIssue(
      Object.fromEntries(
        Array.from({ length: 33 }, (_, i) => [`assets/${i}.txt`, 'text'])
      ),
      (a) => a
    )
  ).not.toBe('')
  expect(
    extensionIssue(
      { ...base, mode: 'fixed', files: { 'references/a.md': 'demo' } },
      '{}',
      true
    )
  ).not.toBe('')
})
