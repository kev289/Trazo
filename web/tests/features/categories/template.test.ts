import { describe, expect, it } from 'vitest'
import { emptyRow, keyFromLabel, rowsFromSchema, schemaFromRows, templateErrors, templateReducer } from '@/features/categories/template'

describe('keyFromLabel', () => {
  it.each([
    ['Diámetro', 'diametro'],
    ['Diámetro de rosca (mm)', 'diametro_de_rosca_mm'],
    ['  Largo  ', 'largo'],
    ['6 caras', 'caras'],
    ['Tipo de cabeza / Head', 'tipo_de_cabeza_head'],
    ['ñandú', 'nandu'],
    ['', ''],
  ])('%s → %s', (label, key) => {
    expect(keyFromLabel(label)).toBe(key)
  })

  it('keeps the key within the API limit of 40 characters', () => {
    const key = keyFromLabel('una etiqueta muy larga que no cabe en cuarenta caracteres')
    expect(key.length).toBeLessThanOrEqual(40)
    expect(key).toMatch(/^[a-z][a-z0-9_]*[a-z0-9]$/)
  })
})

describe('templateReducer', () => {
  it('derives the key of a new field from its label until the key is edited', () => {
    let rows = templateReducer([], { type: 'add' })
    const id = rows[0].id
    rows = templateReducer(rows, { type: 'change', id, change: { label: 'Largo total' } })
    expect(rows[0].key).toBe('largo_total')

    rows = templateReducer(rows, { type: 'change', id, change: { key: 'length_mm' } })
    rows = templateReducer(rows, { type: 'change', id, change: { label: 'Largo' } })
    expect(rows[0].key).toBe('length_mm')
  })

  it('never changes the key of a saved field', () => {
    let rows = rowsFromSchema([{ key: 'diameter_mm', label: 'Diámetro', type: 'number', required: true }])
    const id = rows[0].id
    rows = templateReducer(rows, { type: 'change', id, change: { key: 'other', label: 'Diámetro nominal' } })
    expect(rows[0].key).toBe('diameter_mm')
    expect(rows[0].label).toBe('Diámetro nominal')
  })

  it('moves and removes rows', () => {
    let rows = [emptyRow(), emptyRow(), emptyRow()]
    const [a, b, c] = rows.map((r) => r.id)
    rows = templateReducer(rows, { type: 'move', id: c, by: -1 })
    expect(rows.map((r) => r.id)).toEqual([a, c, b])
    rows = templateReducer(rows, { type: 'move', id: a, by: -1 }) // already first
    expect(rows.map((r) => r.id)).toEqual([a, c, b])
    rows = templateReducer(rows, { type: 'remove', id: c })
    expect(rows.map((r) => r.id)).toEqual([a, b])
  })
})

describe('schemaFromRows', () => {
  it('sends a unit only with numbers and options only with "option"', () => {
    const rows = [
      { ...emptyRow(), key: 'length', label: 'Largo', type: 'number' as const, unit: ' mm ', options: 'x' },
      { ...emptyRow(), key: 'head', label: 'Cabeza', type: 'option' as const, unit: 'mm', options: 'hex\n\n allen \n' },
      { ...emptyRow(), key: 'notes', label: 'Notas', type: 'text' as const, unit: 'mm', required: true },
    ]
    expect(schemaFromRows(rows)).toEqual([
      { key: 'length', label: 'Largo', type: 'number', required: false, unit: 'mm' },
      { key: 'head', label: 'Cabeza', type: 'option', required: false, options: ['hex', 'allen'] },
      { key: 'notes', label: 'Notas', type: 'text', required: true },
    ])
  })

  it('round-trips a saved template', () => {
    const schema = [
      { key: 'diameter_mm', label: 'Diámetro', type: 'number' as const, unit: 'mm', required: true },
      { key: 'head', label: 'Cabeza', type: 'option' as const, required: false, options: ['hex', 'allen'] },
    ]
    expect(schemaFromRows(rowsFromSchema(schema))).toEqual(schema)
  })
})

describe('templateErrors', () => {
  it('puts each API problem on its row and part', () => {
    const rows = [emptyRow(), emptyRow()]
    const errors = templateErrors(
      { 'attribute_schema.1.key': 'duplicate_attribute_key', 'attribute_schema.0.options': 'options_required', name: 'required' },
      rows,
    )
    expect(errors).toEqual({
      [rows[1].id]: { key: 'duplicate_attribute_key' },
      [rows[0].id]: { options: 'options_required' },
    })
  })
})
