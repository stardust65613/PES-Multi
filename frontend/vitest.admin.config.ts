import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

const isCI = process.env.CI === 'true'

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./admin/src', import.meta.url)),
      '@shared': fileURLToPath(new URL('./shared', import.meta.url)),
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./test/setup.ts'],
    include: ['admin/src/**/*.spec.ts'],
    restoreMocks: true,
    clearMocks: true,
    reporters: isCI ? ['default', 'json', 'junit'] : ['default'],
    outputFile: isCI
      ? {
          json: 'test-results/admin-results.json',
          junit: 'test-results/admin-junit.xml',
        }
      : undefined,
  },
})
