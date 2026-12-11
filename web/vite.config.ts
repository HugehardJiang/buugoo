import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// 开发时把 /api 代理到本地 buugoo serve。
export default defineConfig({
  plugins: [vue()],
  server: {
    proxy: {
      '/api': 'http://127.0.0.1:8080',
      '/healthz': 'http://127.0.0.1:8080',
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    chunkSizeWarningLimit: 800,
    rollupOptions: {
      output: {
        manualChunks(id) {
          const norm = id.replace(/\\/g, '/')
          if (norm.includes('/src/liquid-glass/')) {
            return 'vendor-liquid-glass'
          }
          if (!norm.includes('/node_modules/')) return
          if (
            norm.includes('/node_modules/vue/') ||
            norm.includes('/node_modules/vue-router/') ||
            norm.includes('/node_modules/@vue/')
          ) {
            return 'vendor-vue'
          }
          if (norm.includes('/node_modules/markdown-it/') || norm.includes('/node_modules/dompurify/')) {
            return 'vendor-markdown'
          }
          if (norm.includes('/node_modules/katex/')) {
            return 'vendor-katex'
          }
          if (norm.includes('/node_modules/highlight.js/')) {
            return 'vendor-hljs'
          }
          if (norm.includes('/node_modules/@tiptap/') || norm.includes('/node_modules/prosemirror')) {
            return 'vendor-editor'
          }
        },
      },
    },
  },
})
