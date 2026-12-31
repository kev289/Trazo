import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from '@tanstack/react-query'
import App from './App'
import { ApiError } from './lib/api'
import { sessionKey } from './features/auth/api'
// Importing i18n starts it before the first render, with the saved language.
import './i18n'
import './styles.css'

// If any request answers "no_session" (the cookie expired or the session was
// ended somewhere else), we mark the session as ended. ProtectedRoute sees it
// and sends the person to the login. That way no screen has to check the 401.
function onError(error: Error) {
  if (error instanceof ApiError && error.code === 'no_session') {
    queryClient.setQueryData(sessionKey, null)
  }
}

const queryClient = new QueryClient({
  queryCache: new QueryCache({ onError }),
  mutationCache: new MutationCache({ onError }),
  defaultOptions: {
    queries: {
      // A 4xx error (not found, forbidden...) is not fixed by retrying.
      // The rest (server down, no network) are retried up to 2 times.
      retry: (attempts, error) => {
        if (error instanceof ApiError && error.status >= 400 && error.status < 500) return false
        return attempts < 2
      },
    },
  },
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
)
