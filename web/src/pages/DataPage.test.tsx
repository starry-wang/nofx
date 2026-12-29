import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react'
import { beforeEach, afterEach, it, expect, vi } from 'vitest'
import { DataPage } from './DataPage'
vi.mock('../contexts/AuthContext', () => ({
  useAuth: () => ({ token: 'fixture' }),
}))
const posts: Record<string, unknown>[] = []
beforeEach(() => {
  posts.length = 0
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, options: RequestInit) => {
      const body = options.body ? JSON.parse(String(options.body)) : null
      if (body) posts.push(body)
      const data = url.startsWith('/api/public-data')
        ? {
            venue: url.includes('binance') ? 'binance' : 'okx',
            symbol: 'BTCUSDT',
            paidEnabled: false,
            metrics: [
              { label: 'OI', key: 'oi', value: null },
              { label: '费率', key: 'rate', value: 0, unit: '%' },
            ],
            warnings: ['持仓数据缺失'],
          }
        : url === '/api/public-strategy'
          ? body
            ? { name: 'new' }
            : { legacy: [{ id: 'old', name: '历史' }] }
          : url === '/api/paper'
            ? {
                models: [
                  { id: 'own', provider: 'directchat', name: '自有' },
                  { id: 'paid', provider: 'claw402', name: '付费钱包' },
                ],
              }
            : body
              ? {
                  id: 'study',
                  ...body,
                  oracle: body.oracle ? 'snapshot' : '',
                  base: '基础',
                  enhanced: body.oracle ? '增强' : '',
                }
              : []
      return { ok: true, json: async () => data }
    })
  )
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})
it('distinguishes null from zero and creates a separate template with selected venue', async () => {
  render(<DataPage />)
  await screen.findByText('暂无数据')
  screen.getByText('0')
  screen.getByText('持仓数据缺失')
  screen.getByText('商业数据已关闭')
  await screen.findByText('旧策略 · 历史')
  fireEvent.change(screen.getByLabelText('行情来源'), {
    target: { value: 'binance' },
  })
  fireEvent.change(screen.getByLabelText('迁移参考'), {
    target: { value: 'old' },
  })
  fireEvent.click(screen.getByText('迁移为新模板'))
  await screen.findByText(/已创建/)
  expect(posts).toEqual([{ venue: 'binance', legacyId: 'old' }])
})
it('defaults to data only and does not offer wallet inference', async () => {
  render(<DataPage />)
  await screen.findByText('自有')
  expect(screen.queryByText('付费钱包')).toBeNull()
  fireEvent.click(screen.getByText('保存快照'))
  await screen.findByText('基础')
  expect(posts).toEqual([
    { symbol: 'BTCUSDT', venue: 'okx', model: '', oracle: false },
  ])
})
it.each([true, false])(
  'requires confirmation before calling model with oracle=%s',
  async (oracle) => {
    const confirm = vi.fn().mockReturnValueOnce(false).mockReturnValueOnce(true)
    vi.stubGlobal('confirm', confirm)
    render(<DataPage />)
    await screen.findByText('自有')
    fireEvent.change(screen.getByLabelText('研究模型'), {
      target: { value: 'own' },
    })
    if (oracle) fireEvent.click(screen.getByRole('checkbox'))
    fireEvent.click(screen.getByText('分析并保存'))
    expect(posts).toHaveLength(0)
    fireEvent.click(screen.getByText('分析并保存'))
    await waitFor(() =>
      expect(posts).toEqual([
        {
          symbol: 'BTCUSDT',
          venue: 'okx',
          model: 'own',
          oracle,
          confirmedCalls: oracle ? 2 : 1,
        },
      ])
    )
    await screen.findByText(oracle ? '增强' : '基础')
  }
)
