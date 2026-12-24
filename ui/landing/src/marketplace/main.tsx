import { mount } from '@/overnight/mount'
import { setCatalogSource } from '@/marketplace/catalog.mjs'
import { App } from './App'

if (import.meta.env.DEV) {
  const { catalogFixtureRows } = await import('@/marketplace/fixtures.mjs')
  setCatalogSource(catalogFixtureRows)
}

mount('marketplace', <App />)
