import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import type { FieldType } from './api'
import type { RowChange, TemplateRow } from './template'
import { fieldErrorMessage } from '../../lib/errors'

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
    <section className="template">
      <h2>{t('categories.template.title')}</h2>
      <p className="text-muted">{t('categories.template.intro')}</p>

      {rows.length === 0 && <p className="state">{t('categories.template.empty')}</p>}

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

      <button type="button" className="btn" onClick={onAdd}>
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
    <fieldset className="template__row">
      <legend>{t('categories.template.fieldN', { n: index + 1 })}</legend>

      <div className="form__row">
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

      <div className="form__row">
        <div className="field">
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
          {errors.type && <p className="field__error">{fieldErrorMessage(errors.type)}</p>}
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
        <div className="field">
          <label htmlFor={`${id}-options`}>{t('categories.template.options')}</label>
          <textarea
            id={`${id}-options`}
            rows={4}
            value={row.options}
            onChange={(e) => onChange({ options: e.target.value })}
            aria-invalid={errors.options ? true : undefined}
            aria-describedby={`${id}-options-message`}
          />
          <p id={`${id}-options-message`} className={errors.options ? 'field__error' : 'field__hint'}>
            {errors.options ? fieldErrorMessage(errors.options) : t('categories.template.optionsHint')}
          </p>
        </div>
      )}

      <div className="template__actions">
        <label className="checkbox">
          <input type="checkbox" checked={row.required} onChange={(e) => onChange({ required: e.target.checked })} />
          {t('categories.template.required')}
        </label>
        <div className="template__buttons">
          <button type="button" className="btn btn--small" onClick={() => onMove(-1)} disabled={index === 0}>
            {t('categories.template.moveUp')}
          </button>
          <button type="button" className="btn btn--small" onClick={() => onMove(1)} disabled={isLast}>
            {t('categories.template.moveDown')}
          </button>
          <button type="button" className="btn btn--small" onClick={onRemove}>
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
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <input
        id={id}
        className={mono ? 'mono' : undefined}
        value={value}
        readOnly={readOnly}
        onChange={(e) => onChange(e.target.value)}
        aria-invalid={error ? true : undefined}
        aria-describedby={`${id}-message`}
      />
      <p id={`${id}-message`} className={error ? 'field__error' : 'field__hint'}>
        {error ?? hint}
      </p>
    </div>
  )
}
