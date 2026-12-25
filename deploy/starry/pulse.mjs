import { createServer } from 'node:http'
import { publicFeeds } from './publicFeeds.ts'

const plugin = publicFeeds()
plugin.configureServer({
  middlewares: {
    use(prefix, handler) {
      createServer((req, res) => {
        if (!req.url.startsWith(prefix + '/')) {
          res.writeHead(404).end()
          return
        }
        req.url = req.url.slice(prefix.length)
        handler(req, res)
      }).listen(8090, '0.0.0.0')
    },
  },
})
