import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react'
import { beforeEach, afterEach, it, expect, vi } from 'vitest'
import { DataPage, PublicStrategyCreator } from './DataPage'
import MarketPulse from './MarketPulse'
import { MemoryRouter } from 'react-router-dom'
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
            ? { name: 'new', id: 'copy' }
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
it('opens market research without fetching templates or triggering model calls', async () => {
  render(
    <MemoryRouter initialEntries={['/market?tab=data']}>
      <MarketPulse />
    </MemoryRouter>
  )
  await screen.findByText('暂无数据')
  screen.getByText('0')
  screen.getByText('持仓数据缺失')
  screen.getByText('商业数据已关闭')
  expect(screen.getByText('合约与研究').getAttribute('aria-current')).toBe(
    'page'
  )
  expect(screen.getByText('现货与资讯').getAttribute('href')).toBe('/market')
  expect(screen.getByText(/去策略工作室/).getAttribute('href')).toBe(
    '/strategy'
  )
  expect(screen.queryByLabelText('迁移参考')).toBeNull()
  expect(
    vi
      .mocked(fetch)
      .mock.calls.some(
        ([url]) =>
          url === '/api/public-strategy' || String(url).startsWith('/pulse/')
      )
  ).toBe(false)
  expect(posts).toHaveLength(0)
})
it('creates a separate template from strategy studio with selected venue', async () => {
  const created = vi.fn()
  render(<PublicStrategyCreator onCreated={created} />)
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
  expect(created).toHaveBeenCalledWith('copy')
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
