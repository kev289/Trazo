// Turns API errors into messages in the user's language.
//
// The API answers with fixed codes ("duplicate_sku", and "required" for a
// field) and this file looks up their text in the active language. A code the
// frontend does not know yet falls back to a generic message.
import i18n from '../i18n'
import { es } from '../i18n/locales/es'
import { ApiError } from './api'

type ErrorCode = keyof typeof es.errors
type FieldErrorCode = keyof typeof es.fieldErrors

function isErrorCode(code: string): code is ErrorCode {
  return code in es.errors
}

function isFieldErrorCode(code: string): code is FieldErrorCode {
  return code in es.fieldErrors
}

// errorMessage gets a readable text from any error.
export function errorMessage(error: unknown): string {
  if (error instanceof ApiError && isErrorCode(error.code)) {
    return i18n.t(`errors.${error.code}`)
  }
  return i18n.t('errors.unknown')
}

// fieldErrorMessage translates the problem code of one field ("required").
export function fieldErrorMessage(code: string): string {
  return isFieldErrorCode(code) ? i18n.t(`fieldErrors.${code}`) : i18n.t('fieldErrors.unknown')
}
