import { expect, it, vi, afterEach } from 'vitest'
import { render, screen, fireEvent, cleanup } from '@testing-library/react'
import PaperLab, { rolling } from './PaperLab'
vi.mock('../contexts/AuthContext', () => ({
  useAuth: () => ({ token: 'mock' }),
}))
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})
it('counts windows using starting equity; ties are not wins', () => {
  const b = Array(29).fill(10000)
  expect(rolling(b, b)).toBeNull()
  expect(rolling([...b, 11000, 9000], [...b, 10000, 10000])).toMatchObject({
    count: 2,
    rate: 0.5,
  })
  expect(rolling([...b, 9000], [...b, 9000])?.worst).toBeCloseTo(-0.1)
  expect(rolling([...b, 9000], [...b, 9000])?.rate).toBe(0)
})
it('requires explicit confirmation before a paid step', async () => {
  const run = {
    id: 'demo',
    version: 1,
    name: '实验',
    symbol: 'BTC-USDT',
    model: 'mock',
    cost: 0.01,
    cap: 0.5,
    fee: 10,
    slip: 5,
    day: '2026-01-01',
    remaining: 60,
    accounts: [
      {
        mode: 'hold',
        cash: 1e4,
        qty: 0,
        nav: 1e4,
        peak: 1e4,
        cost: 0,
        aicost: 0,
        history: [],
      },
    ],
  }
  const fetcher = vi
    .fn()
    .mockResolvedValue({
      ok: true,
      json: async () => ({ runs: [run], models: [] }),
    })
  vi.stubGlobal('fetch', fetcher)
  const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
  render(<PaperLab />)
  fireEvent.click(await screen.findByText('推进 1 日'))
  expect(confirm).toHaveBeenCalledOnce()
  expect(fetcher).toHaveBeenCalledOnce()
  expect(screen.queryByText('推进 20 日')).toBeNull()
})
