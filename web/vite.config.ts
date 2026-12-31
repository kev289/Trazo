import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  server: {
    // In development the frontend (localhost:5173) asks /api for everything and
    // Vite forwards it to the Go API (localhost:8080) without the /api.
    //   /api/products  ->  http://localhost:8080/products
    // That way the browser thinks frontend and API are the same site, and the
    // session cookie (HttpOnly, SameSite=Lax) travels by itself without setting up CORS.
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        rewrite: (path) => path.replace(/^\/api/, ''),
      },
    },
  },
})
