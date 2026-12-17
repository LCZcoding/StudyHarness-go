import { cpSync, createReadStream, existsSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join } from 'node:path'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

function pdfAssets() {
  const require = createRequire(import.meta.url)
  const source = dirname(require.resolve('pdfjs-dist/package.json'))
  const directories = ['cmaps', 'iccs', 'standard_fonts', 'wasm']
  return {
    name: 'pdf-preview-assets',
    configureServer(server) {
      server.middlewares.use('/pdf-assets', (request, response, next) => {
        const asset = /^\/(cmaps|iccs|standard_fonts|wasm)\/([\w.-]+)$/.exec(request.url.split('?')[0])
        if (!asset || asset[2] === '.' || asset[2] === '..') return next()
        const path = join(source, asset[1], asset[2])
        if (!existsSync(path)) return next()
        response.setHeader('Content-Type', path.endsWith('.wasm') ? 'application/wasm' : 'application/octet-stream')
        createReadStream(path).on('error', next).pipe(response)
      })
    },
    writeBundle({ dir }) {
      for (const directory of directories) {
        cpSync(join(source, directory), join(dir, 'pdf-assets', directory), { recursive: true })
      }
    }
  }
}

// 后端地址 http://localhost:8123，context-path 为 /api
// 开发环境通过代理转发，避免跨域；代码中统一使用 /api 前缀
export default defineConfig({
  plugins: [vue(), pdfAssets()],
  build: {
    rollupOptions: {
      output: {
        // Static servers commonly recognize .js as JavaScript without extra MIME configuration.
        assetFileNames: asset => asset.name === 'pdf.worker.min.mjs'
          ? 'assets/pdf.worker-[hash].js'
          : 'assets/[name]-[hash][extname]'
      }
    }
  },
  server: {
    host: 'localhost',
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://localhost:8123',
        changeOrigin: true
      }
    }
  }
})
