import { execFile } from 'node:child_process'
import { promisify } from 'node:util'
import type { Plugin, Connect } from 'vite'

const sources = new Map([
  ['/okx', 'https://www.okx.com/api/v5/market/tickers?instType=SPOT'],
  ['/panews', 'https://www.panewslab.com/rss.xml?lang=zh&type=NEWS'],
  ['/tech', 'https://www.ithome.com/rss/'],
  ['/kr', 'https://www.36kr.com/feed'],
])
export function publicFeeds(): Plugin {
  const cache = new Map<string, { until: number; body: Promise<string> }>()
  const handle: Connect.NextHandleFunction = async (req, res) => {
    const path = req.url || ''
    const url = sources.get(path)
    if (!url || req.method !== 'GET') {
      res.writeHead(404)
      return res.end()
    }
    let item = cache.get(path)
    if (!item || item.until < Date.now()) {
      const body = promisify(execFile)(
        'curl',
        [
          '-qfsSL',
          '--proto',
          '=https',
          '--max-time',
          '9',
          '--max-filesize',
          '2000000',
          url,
        ],
        { maxBuffer: 2000000, encoding: 'utf8' }
      ).then((r) => r.stdout)
      item = { until: Date.now() + (path === '/okx' ? 9000 : 55000), body }
      cache.set(path, item)
    }
    res.setHeader('Content-Type', 'text/plain; charset=utf-8')
    res.setHeader('Cache-Control', 'no-store')
    res.setHeader('X-Content-Type-Options', 'nosniff')
    try {
      res.end(await item.body)
    } catch {
      res.writeHead(502)
      res.end()
    }
  }
  return {
    name: 'public-market-feeds',
    configureServer(s) {
      s.middlewares.use('/pulse', handle)
    },
    configurePreviewServer(s) {
      s.middlewares.use('/pulse', handle)
    },
  }
}
