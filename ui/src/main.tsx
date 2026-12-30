import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import '@fontsource-variable/inter'
import '@fontsource-variable/jetbrains-mono'
import './theme.css'
import './base.css'
import './components/ui/kit.css'
import App from './App'
import { takeSetupCode } from './k8s/account'
import { applyPrefs, readPrefs } from './lib/prefs'

// First of all, so that nothing else sees it: the setup code of the installer's link (#934).
takeSetupCode()
// The same link opened in a tab that is on the page already loads nothing: the page reads its address again.
window.addEventListener('hashchange', () => {
  if (takeSetupCode()) window.dispatchEvent(new PopStateEvent('popstate'))
})

// index.html did this before the first paint; again here, in case it could not.
applyPrefs(readPrefs())

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
