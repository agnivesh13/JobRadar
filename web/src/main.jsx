import { StrictMode, lazy, Suspense } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'

// One build serves both sites; the server says which one this is. The admin
// screens are never loaded on the public site (and its server has no admin
// endpoints anyway).
// The static build leaves the admin screens out of the bundle entirely.
const App = import.meta.env.VITE_STATIC === '1' ? null : lazy(() => import('./App.jsx'))
const PublicApp = lazy(() => import('./Public.jsx'))

const root = createRoot(document.getElementById('root'))
// The static build (Cloudflare Pages) is only ever the public site.
const config = import.meta.env.VITE_STATIC === '1' ? Promise.resolve({ public: true }) : fetch('/api/config')
config
  .then((r) => (r.json ? (r.ok ? r.json() : { public: true }) : r))
  .catch(() => ({ public: true }))
  .then((cfg) => {
    const Screen = cfg.public ? PublicApp : App
    root.render(
      <StrictMode>
        <Suspense fallback={null}><Screen /></Suspense>
      </StrictMode>,
    )
  })
