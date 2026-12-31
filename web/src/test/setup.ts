// Runs before every test file (see "setupFiles" in vite.config.ts).
import '@testing-library/jest-dom/vitest' // adds expect(...).toBeInTheDocument(), toHaveValue()...
import { cleanup } from '@testing-library/react'
import { afterEach, vi } from 'vitest'
import i18n from '../i18n'

// The tests read the Spanish texts, the app's default language.
void i18n.changeLanguage('es')

afterEach(() => {
  cleanup() // unmounts what the test rendered
  vi.unstubAllGlobals() // puts back the real fetch
  vi.restoreAllMocks()
  localStorage.removeItem('trazo.site') // the site chosen in the site selector
})
