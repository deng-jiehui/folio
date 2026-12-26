import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// 开发和本机演示共用同源代理。模型、内部回查、调试变量不向 Web 暴露。
const target = process.env.XNS_API || 'http://127.0.0.1:18080'
if (!/^http:\/\/127\.0\.0\.1:\d+$/.test(target)) throw Error('本机预览请指定回环 API 地址')
const proxy = { '^/api/v1/': { target, changeOrigin: true, timeout: 30000 } }
const headers = {
  'X-Content-Type-Options':'nosniff',
  'Referrer-Policy':'no-referrer',
  'Content-Security-Policy': "base-uri 'none'; object-src 'none'; frame-ancestors 'none'; script-src 'self'; img-src 'self' blob:; form-action 'self'",
}
export default defineConfig({
  plugins:[vue()],
  server:{host:'127.0.0.1',proxy,headers,strictPort:true},
  preview:{host:'127.0.0.1',proxy,headers,strictPort:true},
  build:{chunkSizeWarningLimit:600},
})
