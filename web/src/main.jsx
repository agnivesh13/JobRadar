import { StrictMode, lazy, Suspense } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'

// One build serves both sites; the server says which one this is. The admin
// screens are never loaded on the public site (and its server has no admin
// endpoints anyway).
const App = lazy(() => import('./App.jsx'))
const PublicApp = lazy(() => import('./Public.jsx'))

const root = createRoot(document.getElementById('root'))
fetch('/api/config')
  .then((r) => (r.ok ? r.json() : { public: true }))
  .catch(() => ({ public: true }))
  .then((cfg) => {
    const Screen = cfg.public ? PublicApp : App
    root.render(
      <StrictMode>
        <Suspense fallback={null}><Screen /></Suspense>
      </StrictMode>,
    )
  })
