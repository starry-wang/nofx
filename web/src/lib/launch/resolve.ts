import { api } from '../api'
import type { AIModel, Exchange } from '../../types'

export function modelHasCredential(model: AIModel) {
  return Boolean(
    model.has_api_key ||
    model.apiKey ||
    (model.provider === 'claw402' && model.walletAddress)
  )
}

export function exchangeHasKey(exchange: Exchange) {
  return Boolean(exchange.has_api_key || exchange.apiKey)
}

export function isHyperliquidExchange(exchange: Exchange) {
  return exchange.exchange_type === 'hyperliquid'
}

/** Never switch a configured direct model to paid inference when disabled. */
export function pickTradingModel(models: AIModel[]) {
  const direct = models.filter(m => m.provider !== 'claw402')
  const candidates = direct.length ? direct : models
  const active = candidates.filter(m => m.enabled && modelHasCredential(m))
  return active.length === 1 ? active[0] : null
}

export function pickTradingExchange(exchanges: Exchange[]) {
  return (
    exchanges.find(
      (exchange) =>
        isHyperliquidExchange(exchange) &&
        exchange.enabled &&
        exchangeHasKey(exchange) &&
        Boolean(exchange.hyperliquidBuilderApproved) &&
        (exchange.hyperliquidWalletAddr || '').trim() !== ''
    ) || null
  )
}

export async function resolveLaunchModel(): Promise<AIModel | null> {
  return pickTradingModel(await api.getModelConfigs())
}

/**
 * Resolves a launch-capable exchange. Returns the exchange or a message
 * explaining the most specific missing prerequisite.
 */
export async function resolveLaunchExchange(): Promise<
  { exchange: Exchange } | { exchange: null; reason: string }
> {
  const exchanges = await api.getExchangeConfigs()
  const ready = pickTradingExchange(exchanges)
  if (ready) return { exchange: ready }

  const hyperliquid = exchanges.find(isHyperliquidExchange)
  if (!hyperliquid) {
    return {
      exchange: null,
      reason:
        'No Hyperliquid account is connected. Connect Hyperliquid and authorize the NOFX agent first.',
    }
  }
  if (!hyperliquid.enabled) {
    return {
      exchange: null,
      reason: 'The Hyperliquid account is disabled. Enable it first.',
    }
  }
  if (!exchangeHasKey(hyperliquid)) {
    return {
      exchange: null,
      reason:
        'The Hyperliquid agent key is missing. Reconnect Hyperliquid and save the agent wallet.',
    }
  }
  if (!hyperliquid.hyperliquidBuilderApproved) {
    return {
      exchange: null,
      reason:
        'Hyperliquid builder authorization is not complete. Finish wallet authorization first.',
    }
  }
  return {
    exchange: null,
    reason:
      'The Hyperliquid wallet address is missing. Reconnect Hyperliquid first.',
  }
}
