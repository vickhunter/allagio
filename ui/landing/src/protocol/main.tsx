import { routeFor } from '@/protocol/route.mjs'

if (routeFor(location.pathname).name === 'overview') import('./protocol-about')
else import('./protocol-docs')
