// Product attributes against the category's template, with no React: plain
// functions that the product form and the tests use.
//
// Inputs always hold text, so the form keeps the attributes as strings
// ("6", "hex") and turns them into the types the template asks for (6, "hex")
// only when it saves.
import type { TemplateField } from '@/features/categories/api'
import i18n from '@/i18n'

export type AttributeValues = Record<string, string>

// valuesFromAttributes fills the inputs from a saved product.
export function valuesFromAttributes(schema: TemplateField[], attributes: Record<string, unknown>): AttributeValues {
  const values: AttributeValues = {}
  for (const field of schema) {
    const value = attributes[field.key]
    values[field.key] = value === undefined || value === null ? '' : String(value)
  }
  return values
}

// attributesFromValues builds what the API stores and checks what the screen
// can check on its own (the API checks it all again). An empty input is left
// out: it is an optional value that was not given.
export function attributesFromValues(
  schema: TemplateField[],
  values: AttributeValues,
): { attributes: Record<string, unknown>; errors: Record<string, string> } {
  const attributes: Record<string, unknown> = {}
  const errors: Record<string, string> = {}

  for (const field of schema) {
    const text = (values[field.key] ?? '').trim()
    if (text === '') {
      if (field.required) errors[field.key] = i18n.t('fieldErrors.required')
      continue
    }
    switch (field.type) {
      case 'number': {
        // Accepts a decimal comma too ("2,5"), common in Spanish.
        const n = Number(text.replace(',', '.'))
        if (Number.isNaN(n)) errors[field.key] = i18n.t('fieldErrors.must_be_number')
        else attributes[field.key] = n
        break
      }
      case 'option':
        if (!(field.options ?? []).includes(text)) errors[field.key] = i18n.t('fieldErrors.invalid_option')
        else attributes[field.key] = text
        break
      default:
        attributes[field.key] = text
    }
  }
  return { attributes, errors }
}

// formatAttribute shows a saved value with its unit: "6 mm".
export function formatAttribute(field: TemplateField | undefined, value: unknown): string {
  const text = String(value)
  return field?.type === 'number' && field.unit ? `${text} ${field.unit}` : text
}
