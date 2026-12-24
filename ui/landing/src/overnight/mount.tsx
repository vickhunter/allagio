import './tokens.css'
import './base.css'
import { StrictMode, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { installTracking } from '@/lib/track'

export function mount(page: string, node: ReactNode) {
  document.body.dataset.version = page
  document.getElementById('static-landing')?.remove()
  installTracking()
  render(node)
}

export function render(node: ReactNode) {
  createRoot(document.getElementById('root')!).render(<StrictMode>{node}</StrictMode>)
}
