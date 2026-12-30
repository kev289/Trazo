import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from '@tanstack/react-query'
import App from './App'
import { ApiError } from './lib/api'
import { claveSesion } from './features/auth/api'
import './styles.css'

// Si cualquier petición responde "sin_sesion" (la cookie venció o se cerró la
// sesión en otro lado), marcamos la sesión como cerrada. RutaProtegida lo ve
// y manda al login. Así no hay que revisar el 401 en cada pantalla.
function alFallar(error: Error) {
  if (error instanceof ApiError && error.codigo === 'sin_sesion') {
    queryClient.setQueryData(claveSesion, null)
  }
}

const queryClient = new QueryClient({
  queryCache: new QueryCache({ onError: alFallar }),
  mutationCache: new MutationCache({ onError: alFallar }),
  defaultOptions: {
    queries: {
      // Un error 4xx (no existe, sin permiso...) no se arregla reintentando.
      // Los demás (servidor caído, sin red) se reintentan hasta 2 veces.
      retry: (intentos, error) => {
        if (error instanceof ApiError && error.status >= 400 && error.status < 500) return false
        return intentos < 2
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
