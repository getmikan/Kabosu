import { defineConfig } from 'vitest/config'
import react from '@vitejs/plugin-react'
import svgr from 'vite-plugin-svgr'

import { thirdPartyNotices } from './third-party-notices'

const notices = thirdPartyNotices()

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [react(), svgr(), notices.plugin],
  worker: { plugins: () => [notices.worker()] },
  server: {
    fs: {
      // Allow importing title-bar logo from ../build/appicon.png during `vite dev`
      allow: ['..'],
    },
  },
  test: {
    // Layout tests read stylesheets with ?raw; Vitest turns every CSS import
    // it does not process into "", which left them nothing to check.
    css: { include: [/\.css\?raw$/] },
  },
})
