import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// 开发时仍走同源路径，静态部署也可直接复用 /api 反向代理。
export default defineConfig({
  plugins: [react()],
  server: {
    host: '127.0.0.1',
    port: 5174,
    strictPort: true,
    proxy: {
      '/api': { target: process.env.FINSIGHT_DEV_API || 'http://127.0.0.1:8080', changeOrigin: false },
    },
  },
  build: { sourcemap: false },
})
