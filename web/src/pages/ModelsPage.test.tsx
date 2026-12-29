import { beforeEach, describe, it, vi, expect, afterEach } from 'vitest'
import {
  render,
  screen,
  fireEvent,
  waitFor,
  cleanup,
} from '@testing-library/react'
import ModelsPage from './ModelsPage'
const api = vi.hoisted(() => ({
  getModelConfigs: vi.fn(),
  updateModelConfigs: vi.fn(),
  testDirectModel: vi.fn(),
}))
vi.mock('../lib/api', () => ({ api }))
vi.mock('../contexts/LanguageContext', () => ({
  useLanguage: () => ({ language: 'zh' }),
}))
const saved = {
  name: 'Team A',
  id: 'instance',
  provider: 'directchat',
  enabled: true,
  customApiUrl: 'https://example.org/v1',
  customModelName: 'llm',
  has_api_key: true,
}
const fill = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } })
beforeEach(() => {
  vi.clearAllMocks()
  api.getModelConfigs.mockResolvedValue([saved])
})
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})
describe('Direct models', () => {
  it.each(['directchat', 'directresponses', 'directanthropic'])(
    'creates %s without running inference',
    async (provider) => {
      render(<ModelsPage />)
      await screen.findByText('Team A')
      fill('配置名称', 'Team B')
      fill('模型 ID', 'sample')
      fill('协议', provider)
      fill('Base URL', 'https://gw.example.org/v1/')
      fill('API Key', 'fixture')
      fireEvent.click(screen.getByText('保存配置'))
      await waitFor(() =>
        expect(api.updateModelConfigs).toHaveBeenCalledWith({
          models: {
            [provider]: {
              name: 'Team B',
              enabled: true,
              custom_model_name: 'sample',
              custom_api_url: 'https://gw.example.org/v1',
              api_key: 'fixture',
            },
          },
        })
      )
      expect(api.testDirectModel).not.toHaveBeenCalled()
    }
  )
  it('requires confirmation before testing a saved model', async () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    render(<ModelsPage />)
    const test = await screen.findByText('测试连接')
    fireEvent.click(test)
    expect(api.testDirectModel).not.toHaveBeenCalled()
    confirm.mockReturnValue(true)
    fireEvent.click(test)
    expect(api.testDirectModel).toHaveBeenCalledWith('instance')
    await screen.findByText(/连接成功/)
  })
  it('requires a new key when changing destination', async () => {
    render(<ModelsPage />)
    fireEvent.click(await screen.findByText('编辑'))
    fill('Base URL', 'https://new.example.org/v1')
    fireEvent.click(screen.getByText('保存配置'))
    expect(api.updateModelConfigs).not.toHaveBeenCalled()
    fill('API Key', 'new-fixture')
    fireEvent.click(screen.getByText('保存配置'))
    await waitFor(() =>
      expect(api.updateModelConfigs).toHaveBeenCalledWith({
        models: {
          instance: expect.objectContaining({ api_key: 'new-fixture' }),
        },
      })
    )
  })
})
