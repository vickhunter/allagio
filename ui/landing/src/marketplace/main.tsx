import { boot } from '@/components/boot'
import { setCatalogSource } from '@/marketplace/catalog.mjs'
import { App } from './App'

if (import.meta.env.DEV) {
  const { catalogFixtureRows } = await import('@/marketplace/fixtures.mjs')
  setCatalogSource(catalogFixtureRows)
}

boot('marketplace', <App />)
