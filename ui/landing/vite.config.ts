import { cpSync, readFileSync } from 'node:fs'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vite'
import { resolve } from 'node:path'

const feeFile = resolve(__dirname, 'src/lib/fee.mjs')

function feeModule() {
  const send = (req: { url?: string }, res: { setHeader: (name: string, value: string) => void; end: (body: string) => void }, next: () => void) => {
    const path = req.url?.split('?')[0] ?? ''
    if (path !== '/landing-v9/fee.mjs' && path !== '/landing-assets/fee.mjs' && path !== '/fee.mjs') {
      next()
      return
    }
    res.setHeader('content-type', 'text/javascript; charset=utf-8')
    res.end(readFileSync(feeFile, 'utf8'))
  }
  return {
    name: 'offer-rails-fee-module',
    configureServer(server: { middlewares: { use: (fn: typeof send) => void } }) {
      server.middlewares.use(send)
    },
    writeBundle() {
      cpSync(feeFile, resolve(__dirname, 'dist/fee.mjs'))
    },
  }
}

function marketplaceOfferPages() {
  const send = (req: { url?: string }, _res: unknown, next: () => void) => {
    const raw = req.url ?? ''
    const path = raw.split('?')[0]
    if (/^\/landing-v9\/marketplace\/[^/]+\/?$/.test(path)) {
      const q = raw.includes('?') ? raw.slice(raw.indexOf('?')) : ''
      req.url = '/landing-v9/marketplace/index.html' + q
    }
    next()
  }
  return {
    name: 'marketplace-offer-pages',
    configureServer(server: { middlewares: { use: (fn: typeof send) => void } }) {
      server.middlewares.use(send)
    },
  }
}

function developmentAssetAlias() {
  return {
    name: 'development-asset-alias',
    configureServer(server: { middlewares: { use: (fn: (req: { url?: string }, res: unknown, next: () => void) => void) => void } }) {
      server.middlewares.use((req, _res, next) => {
        if (req.url?.startsWith('/landing-assets/')) req.url = req.url.replace('/landing-assets/', '/landing-v9/')
        next()
      })
    },
  }
}

export default defineConfig(({ command, isPreview }) => ({
  base: command === 'build' || isPreview ? '/landing-assets/' : '/landing-v9/',
  plugins: [react(), tailwindcss(), feeModule(), developmentAssetAlias(), marketplaceOfferPages()],
  resolve: { alias: { '@': resolve(__dirname, 'src') } },
  build: {
    target: 'es2022',
    outDir: 'dist',
    emptyOutDir: true,
    rollupOptions: {
      input: { index: resolve(__dirname, 'index.html'), makers: resolve(__dirname, 'makers/index.html'), publishers: resolve(__dirname, 'publishers/index.html'), publishersSetup: resolve(__dirname, 'publishers/setup/index.html'), useCases: resolve(__dirname, 'use-cases/index.html'), reference: resolve(__dirname, 'reference/index.html'), protocol: resolve(__dirname, 'protocol/index.html'), you: resolve(__dirname, 'you/index.html'), privacy: resolve(__dirname, 'privacy/index.html'), terms: resolve(__dirname, 'terms/index.html'), agents: resolve(__dirname, 'agents/index.html'), marketplace: resolve(__dirname, 'marketplace/index.html'), notFound: resolve(__dirname, 'not-found/index.html'), profile: resolve(__dirname, 'profile/index.html'), try: resolve(__dirname, 'try/index.html') },
    },
  },
}))
