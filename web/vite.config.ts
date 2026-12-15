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
    rolldownOptions: {
      output: {
        codeSplitting: {
          includeDependenciesRecursively: false,
          groups: [
            {
              name: 'vendor-vue',
              test: /[\\/]node_modules[\\/](vue|vue-router|@vue)[\\/]/,
              priority: 30,
            },
            {
              name: 'vendor-markdown',
              test: /[\\/]node_modules[\\/](markdown-it|dompurify)[\\/]/,
              priority: 20,
            },
            {
              name: 'vendor-katex',
              test: /[\\/]node_modules[\\/]katex[\\/]/,
              priority: 20,
            },
            {
              name: 'vendor-hljs',
              test: /[\\/]node_modules[\\/]highlight\.js[\\/]/,
              priority: 20,
            },
            {
              name: 'vendor-editor',
              test: /[\\/]node_modules[\\/](@tiptap|prosemirror[^\\/]*)[\\/]/,
              priority: 10,
            },
          ],
        },
      },
    },
  },
})
