import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import { publicFeeds } from './publicFeeds'

export default defineConfig({
  plugins: [react(), publicFeeds()],
  server: {
    host: '0.0.0.0',
    port: 3000,
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
    },
  },
})
