import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  server: {
    // Redirige /api al backend de Go en desarrollo.
    proxy: { '/api': 'http://localhost:8080' },
  },
})
