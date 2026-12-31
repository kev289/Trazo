// defineConfig comes from vitest/config (and not from vite) so the same file
// can also hold the "test" section: Vitest reuses Vite's plugins and settings.
import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  // tailwindcss() reads the classes used in src/ and writes only that CSS.
  plugins: [react(), tailwindcss()],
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
        // Also forwards WebSockets: /api/ws -> ws://localhost:8080/ws (live stock).
        ws: true,
      },
    },
  },
  test: {
    // jsdom: a browser simulated in Node (document, window, localStorage...),
    // so components can be rendered without opening Chrome.
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    // Tests live next to the code they test: Thing.test.tsx beside Thing.tsx.
    include: ['src/**/*.test.{ts,tsx}'],
  },
})
