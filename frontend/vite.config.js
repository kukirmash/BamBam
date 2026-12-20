import { defineConfig } from 'vite'
const proxy = { '/api': process.env.API_TARGET || 'http://127.0.0.1:8080' }
export default defineConfig({
  server: { proxy },
  preview: { proxy },
  build: {
    rolldownOptions: {
      onwarn(warning, warn) {
        // React Query marks its client modules for RSC. This app is entirely client-rendered.
        if (
          warning.code === 'MODULE_LEVEL_DIRECTIVE' &&
          warning.message.includes('use client') &&
          warning.message.includes('@tanstack/react-query')
        )
          return
        warn(warning)
      },
    },
  },
})
