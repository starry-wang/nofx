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
const response = (data: unknown) => ({ ok: true, json: async () => data })
it('requires explicit confirmation before a paid step', async () => {
  const fetcher = vi.fn().mockResolvedValue({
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
  expect(screen.queryByText('一次跑完')).toBeNull()
  expect(screen.getByText(/旧版基准每日再平衡/)).toBeTruthy()
})
it.each([365, 1095])(
  'creates a %i day replay and finishes it in one step',
  async (days) => {
    const rules = {
      ...run,
      engine: 'daily-v2',
      model: '',
      days,
      remaining: days,
      start: '2025-01-02',
    }
    const fetcher = vi
      .fn()
      .mockResolvedValueOnce(response({ runs: [] }))
      .mockResolvedValueOnce(response(rules))
      .mockResolvedValueOnce(response({ ...rules, version: 2, remaining: 0 }))
    vi.stubGlobal('fetch', fetcher)
    render(<PaperLab />)
    const select = (await screen.findByLabelText(
      '回放区间'
    )) as HTMLSelectElement
    expect(select.value).toBe('365')
    if (days !== 365)
      fireEvent.change(select, { target: { value: String(days) } })
    fireEvent.click(screen.getByText('创建模拟实验'))
    const finish = await screen.findByText('一次跑完')
    expect(JSON.parse(fetcher.mock.calls[1][1].body)).toMatchObject({
      days,
      model: '',
    })
    expect(screen.queryByText('开启前向模拟')).toBeNull()
    fireEvent.click(finish)
    await screen.findByText('开启前向模拟')
    expect(JSON.parse(fetcher.mock.calls[2][1].body)).toEqual({
      steps: 1095,
      version: 1,
    })
    expect(screen.getByText(/一次买入/)).toBeTruthy()
  }
)
it('keeps forward accounts separate, refreshes and permanently stops using the latest version', async () => {
  const done = { ...run, engine: 'daily-v2', model: '', remaining: 0 }
  const tracking = {
    ...done,
    id: 'child',
    parent: done.id,
    rule: 'momentum',
    follow: true,
    start: '2026-01-02',
    version: 0,
  }
  const fetcher = vi
    .fn()
    .mockResolvedValueOnce(response({ runs: [done] }))
    .mockResolvedValueOnce(response(tracking))
    .mockResolvedValueOnce(
      response({
        runs: [done, { ...tracking, version: 2, warning: '日线尚未闭合' }],
      })
    )
    .mockResolvedValueOnce(response({ ...tracking, version: 3, stopped: true }))
  vi.stubGlobal('fetch', fetcher)
  const confirm = vi
    .spyOn(window, 'confirm')
    .mockReturnValueOnce(false)
    .mockReturnValueOnce(true)
  render(<PaperLab />)
  fireEvent.change(await screen.findByLabelText('前向模拟规则'), {
    target: { value: 'momentum' },
  })
  fireEvent.click(screen.getByText('开启前向模拟'))
  const refresh = await screen.findByText('刷新状态')
  expect(fetcher.mock.calls[1][0]).toMatch(/\/demo\/follow$/)
  expect(JSON.parse(fetcher.mock.calls[1][1].body)).toEqual({
    rule: 'momentum',
    version: 1,
  })
  expect(screen.queryByText('回放结束')).toBeNull()
  expect(screen.queryByText('开启前向模拟')).toBeNull()
  fireEvent.click(refresh)
  await screen.findByText('日线尚未闭合')
  fireEvent.click(screen.getByText('永久停止'))
  expect(fetcher).toHaveBeenCalledTimes(3)
  fireEvent.click(screen.getByText('永久停止'))
  await screen.findByText(/已永久停止/)
  expect(confirm).toHaveBeenCalledTimes(2)
  expect(fetcher.mock.calls[3][0]).toMatch(/\/child\/stop$/)
  expect(JSON.parse(fetcher.mock.calls[3][1].body)).toEqual({ version: 2 })
  expect(screen.queryByText('永久停止')).toBeNull()
  fireEvent.click(screen.getByText(/来源回放/))
  expect(screen.getByText('回放结束')).toBeTruthy()
})
