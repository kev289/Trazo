import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  server: {
    // En desarrollo el front (localhost:5173) le pide todo a /api y Vite lo
    // reenvía a la API de Go (localhost:8080) quitándole el /api.
    //   /api/productos  ->  http://localhost:8080/productos
    // Así el navegador cree que front y API son el mismo sitio, y la cookie
    // de sesión (HttpOnly, SameSite=Lax) viaja sola sin configurar CORS.
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        rewrite: (ruta) => ruta.replace(/^\/api/, ''),
      },
    },
  },
})
