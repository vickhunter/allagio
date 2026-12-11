import { createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { SocialExample } from '@/components/platform-frames'

const surfaces = ['instagram', 'facebook', 'pinterest', 'tiktok'] as const
const root = document.getElementById('root')
if (root) {
  createRoot(root).render(createElement('div', null, surfaces.map((surface) => createElement(SocialExample, { key: surface, surface }))))
}
