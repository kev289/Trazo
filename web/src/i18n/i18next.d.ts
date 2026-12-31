// Tells TypeScript which keys exist, so t('products.titel') (a typo) fails the
// build instead of showing the raw key on screen.
import 'i18next'
import type { es } from '@/i18n/locales/es'

declare module 'i18next' {
  interface CustomTypeOptions {
    defaultNS: 'translation'
    resources: { translation: typeof es }
  }
}
