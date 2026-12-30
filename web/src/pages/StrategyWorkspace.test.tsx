import { it, expect, vi } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { StrategyWorkspace } from './StrategyWorkspace'
const save = vi.hoisted(() => vi.fn().mockResolvedValue({ id: 'copy' }))
vi.mock('../lib/api', () => ({
  api: {
    createStrategy: save,
    getStrategies: async () => [
      {
        id: 'old',
        name: 'test',
        config: {
          public_venue: 'okx',
          ai_config: {
            coin_source: { source_type: 'static' },
            risk_control: {
              max_positions: 1,
              btc_eth_max_leverage: 1,
              max_margin_usage: 0.1,
            },
          },
        },
      },
    ],
  },
}))
vi.mock('./DataPage', () => ({ PublicStrategyCreator: () => null }))
vi.mock('../components/strategy/ExtensionsEditor', () => ({
  ExtensionsEditor: () => null,
  extensionIssue: () => '',
}))
it('saves a new private strategy with Oracle without activating the trader', async () => {
  render(<StrategyWorkspace />)
  fireEvent.click(await screen.findByText('使用 Oracle 快照'))
  fireEvent.click(screen.getByText('保存为私有副本'))
  await waitFor(() => expect(save).toHaveBeenCalledOnce())
  expect(save.mock.calls[0][0].config).toMatchObject({
    public_venue: 'okx',
    extensions: {
      tool: 'oracle_snapshot',
      enabled: true,
      arguments: { topic: 'btc' },
    },
    publish_config: { is_public: false, config_visible: false },
    ai_config: { risk_control: { max_margin_usage: 0.1 } },
  })
})
