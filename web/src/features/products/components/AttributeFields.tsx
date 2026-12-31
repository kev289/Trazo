import { useId } from 'react'
import { Select } from '@/components/ui/Select'
import { useTranslation } from 'react-i18next'
import type { TemplateField } from '@/features/categories/api'
import type { AttributeValues } from '@/features/products/attributes'
import { ui } from '@/lib/ui'

// AttributeFields draws one input per field of the category's template: a
// number, a text or a list of options. Labels, units and options are the
// organization's own data, so they are shown as they are (not translated).
export function AttributeFields({
  schema,
  values,
  errors,
  onChange,
}: {
  schema: TemplateField[]
  values: AttributeValues
  errors: Record<string, string>
  onChange: (key: string, value: string) => void
}) {
  const { t } = useTranslation()
  const id = useId()
  if (schema.length === 0) return <p className="text-muted">{t('products.form.noAttributes')}</p>

  return (
    <div>
      {schema.map((field) => {
        const inputId = `${id}-${field.key}`
        const messageId = `${inputId}-message`
        const error = errors[field.key]
        const label = field.type === 'number' && field.unit ? `${field.label} (${field.unit})` : field.label
        const common = {
          id: inputId,
          value: values[field.key] ?? '',
          'aria-invalid': error ? true : undefined,
          'aria-describedby': error || !field.required ? messageId : undefined,
        }
        return (
          <div className={ui.field} key={field.key}>
            <label htmlFor={inputId}>{label}</label>
            {field.type === 'option' ? (
              <Select
                {...common}
                onChange={(value) => onChange(field.key, value)}
                options={[
                  { value: '', label: t('products.form.pickOption') },
                  ...(field.options ?? []).map((o) => ({ value: o, label: o })),
                ]}
              />
            ) : (
              <input
                {...common}
                inputMode={field.type === 'number' ? 'decimal' : undefined}
                onChange={(e) => onChange(field.key, e.target.value)}
              />
            )}
            {error ? (
              <p id={messageId} className={ui.fieldError}>
                {error}
              </p>
            ) : (
              !field.required && (
                <p id={messageId} className={ui.fieldHint}>
                  {t('products.form.optional')}
                </p>
              )
            )}
          </div>
        )
      })}
    </div>
  )
}
