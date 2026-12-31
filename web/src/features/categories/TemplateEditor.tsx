import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import type { FieldType } from './api'
import type { RowChange, TemplateRow } from './template'
import { fieldErrorMessage } from '../../lib/errors'
import { ui } from '../../lib/ui'

type RowErrors = Partial<Record<'key' | 'label' | 'type' | 'unit' | 'options', string>>

type Props = {
  rows: TemplateRow[]
  errors: Record<string, RowErrors> // row id -> part -> problem code
  onAdd: () => void
  onRemove: (id: string) => void
  onMove: (id: string, by: -1 | 1) => void
  onChange: (id: string, change: RowChange) => void
}

// TemplateEditor draws the template's rows. It keeps no state of its own: the
// rows and the functions that change them come from useTemplateEditor
// (template.ts), so the logic can be tested without a screen.
export function TemplateEditor({ rows, errors, onAdd, onRemove, onMove, onChange }: Props) {
  const { t } = useTranslation()
  return (
    <section className="mb-4 mt-6">
      <h2>{t('categories.template.title')}</h2>
      <p className="text-muted">{t('categories.template.intro')}</p>

      {rows.length === 0 && <p className={ui.state}>{t('categories.template.empty')}</p>}

      {rows.map((row, i) => (
        <TemplateRowFields
          key={row.id}
          row={row}
          index={i}
          isLast={i === rows.length - 1}
          errors={errors[row.id] ?? {}}
          onRemove={() => onRemove(row.id)}
          onMove={(by) => onMove(row.id, by)}
          onChange={(change) => onChange(row.id, change)}
        />
      ))}

      <button type="button" className={ui.button()} onClick={onAdd}>
        {t('categories.template.add')}
      </button>
    </section>
  )
}

function TemplateRowFields({
  row,
  index,
  isLast,
  errors,
  onRemove,
  onMove,
  onChange,
}: {
  row: TemplateRow
  index: number
  isLast: boolean
  errors: RowErrors
  onRemove: () => void
  onMove: (by: -1 | 1) => void
  onChange: (change: RowChange) => void
}) {
  const { t } = useTranslation()
  const id = useId()
  const error = (part: keyof RowErrors) => (errors[part] ? fieldErrorMessage(errors[part]) : undefined)

  return (
    <fieldset className="grid gap-2">
      <legend>{t('categories.template.fieldN', { n: index + 1 })}</legend>

      <div className={ui.formRow}>
        <Input
          id={`${id}-label`}
          label={t('categories.template.label')}
          hint={t('categories.template.labelHint')}
          value={row.label}
          onChange={(label) => onChange({ label })}
          error={error('label')}
        />
        <Input
          id={`${id}-key`}
          label={t('categories.template.key')}
          hint={row.isNew ? t('categories.template.keyHint') : t('categories.template.keyLocked')}
          value={row.key}
          onChange={(key) => onChange({ key })}
          error={error('key')}
          readOnly={!row.isNew}
          mono
        />
      </div>

      <div className={ui.formRow}>
        <div className={ui.field}>
          <label htmlFor={`${id}-type`}>{t('categories.template.type')}</label>
          <select
            id={`${id}-type`}
            value={row.type}
            onChange={(e) => onChange({ type: e.target.value as FieldType })}
            aria-invalid={errors.type ? true : undefined}
          >
            <option value="number">{t('categories.template.types.number')}</option>
            <option value="text">{t('categories.template.types.text')}</option>
            <option value="option">{t('categories.template.types.option')}</option>
          </select>
          {errors.type && <p className={ui.fieldError}>{fieldErrorMessage(errors.type)}</p>}
        </div>

        {row.type === 'number' && (
          <Input
            id={`${id}-unit`}
            label={t('categories.template.unit')}
            hint={t('categories.template.unitHint')}
            value={row.unit}
            onChange={(unit) => onChange({ unit })}
            error={error('unit')}
          />
        )}
      </div>

      {row.type === 'option' && (
        <div className={ui.field}>
          <label htmlFor={`${id}-options`}>{t('categories.template.options')}</label>
          <textarea
            id={`${id}-options`}
            rows={4}
            value={row.options}
            onChange={(e) => onChange({ options: e.target.value })}
            aria-invalid={errors.options ? true : undefined}
            aria-describedby={`${id}-options-message`}
          />
          <p id={`${id}-options-message`} className={errors.options ? ui.fieldError : ui.fieldHint}>
            {errors.options ? fieldErrorMessage(errors.options) : t('categories.template.optionsHint')}
          </p>
        </div>
      )}

      <div className="flex flex-wrap items-center justify-between gap-2">
        <label className="flex min-h-control items-center gap-2 text-sm font-semibold">
          <input type="checkbox" checked={row.required} onChange={(e) => onChange({ required: e.target.checked })} />
          {t('categories.template.required')}
        </label>
        <div className="flex gap-2">
          <button type="button" className={ui.button('default', 'small')} onClick={() => onMove(-1)} disabled={index === 0}>
            {t('categories.template.moveUp')}
          </button>
          <button type="button" className={ui.button('default', 'small')} onClick={() => onMove(1)} disabled={isLast}>
            {t('categories.template.moveDown')}
          </button>
          <button type="button" className={ui.button('default', 'small')} onClick={onRemove}>
            {t('categories.template.remove')}
          </button>
        </div>
      </div>
    </fieldset>
  )
}

// A small input that takes its id from the row, so two rows never share one.
function Input({
  id,
  label,
  hint,
  value,
  onChange,
  error,
  readOnly,
  mono,
}: {
  id: string
  label: string
  hint?: string
  value: string
  onChange: (value: string) => void
  error?: string
  readOnly?: boolean
  mono?: boolean
}) {
  return (
    <div className={ui.field}>
      <label htmlFor={id}>{label}</label>
      <input
        id={id}
        className={mono ? 'font-mono' : undefined}
        value={value}
        readOnly={readOnly}
        onChange={(e) => onChange(e.target.value)}
        aria-invalid={error ? true : undefined}
        aria-describedby={`${id}-message`}
      />
      <p id={`${id}-message`} className={error ? ui.fieldError : ui.fieldHint}>
        {error ?? hint}
      </p>
    </div>
  )
}
