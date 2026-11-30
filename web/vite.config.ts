import react from '@vitejs/plugin-react'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vitest/config'

const page = (path: string) => fileURLToPath(new URL(path, import.meta.url))

export default defineConfig({
  plugins: [react()],
  build: {
    outDir: '../internal/webui/dist',
    emptyOutDir: true,
    rolldownOptions: {
      // Two apps that share their code and files below /assets/: the area for mailbox users at "/" and the
      // administration at /admin/ (internal/webui serves each one's index.html for its own addresses).
      input: { mailbox: page('./index.html'), admin: page('./admin/index.html') },
      output: {
        // Libraries change less often than OwnMail's own code; separate
        // files let the browser keep them cached across updates. Pages are
        // split off by the dynamic imports in each module's `page`.
        codeSplitting: {
          groups: [
            { name: 'react', test: /node_modules[\\/](react|react-dom|scheduler)[\\/]/, priority: 2 },
            { name: 'query', test: /node_modules[\\/]@tanstack[\\/]/, priority: 2 },
            // Only the parts needed for the first screen; the rest travels with the pages.
            { name: 'ui-sdk', test: /node_modules[\\/]@ui-sdk[\\/]/, tags: ['$initial'], priority: 1 },
          ],
        },
      },
    },
  },
  server: {
    proxy: {
      // Keep the browser's Host header: OwnMail refuses changes whose
      // Origin names another host, and the string shorthand would rewrite
      // Host to 127.0.0.1:8080.
      '/api': { target: 'http://127.0.0.1:8080', changeOrigin: false },
      '/account/api': { target: 'http://127.0.0.1:8080', changeOrigin: false },
    },
  },
  test: {
    environment: 'node',
  },
})
