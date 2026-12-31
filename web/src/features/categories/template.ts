// The logic of the template editor, with no React and no screen: plain
// functions that the hook useTemplateEditor (below) and the tests use.
//
// The screen edits "rows" and not TemplateField directly, because a row needs
// things the API does not: a stable id for React's key, whether the field is
// new (only new fields can change their key) and the options as the text the
// person types (one per line).
import { useReducer } from 'react'
import type { FieldType, TemplateField } from './api'

export type TemplateRow = {
  id: string
  isNew: boolean
  keyTouched: boolean // the person edited the key: stop deriving it from the label
  key: string
  label: string
  type: FieldType
  unit: string
  required: boolean
  options: string // one option per line
}

let nextId = 0
function newId() {
  nextId += 1
  return `row-${nextId}`
}

// keyFromLabel turns "Diámetro de rosca (mm)" into "diametro_de_rosca_mm":
// no accents, lowercase, "_" between words, starting with a letter. It is the
// same rule the API checks (^[a-z][a-z0-9_]{0,39}$).
export function keyFromLabel(label: string): string {
  const key = label
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '') // drops the accents that NFD split off
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '_')
    .replace(/^[^a-z]+/, '') // must start with a letter
    .replace(/_+$/, '')
  return key.slice(0, 40).replace(/_+$/, '')
}

export function emptyRow(): TemplateRow {
  return {
    id: newId(),
    isNew: true,
    keyTouched: false,
    key: '',
    label: '',
    type: 'number',
    unit: '',
    required: false,
    options: '',
  }
}

export function rowsFromSchema(schema: TemplateField[]): TemplateRow[] {
  return schema.map((f) => ({
    id: newId(),
    isNew: false,
    keyTouched: true,
    key: f.key,
    label: f.label,
    type: f.type,
    unit: f.unit ?? '',
    required: f.required,
    options: (f.options ?? []).join('\n'),
  }))
}

// schemaFromRows builds what the API expects. A unit only goes with numbers
// and options only with "option", so switching a row's type never sends
// leftovers that the API would reject.
export function schemaFromRows(rows: TemplateRow[]): TemplateField[] {
  return rows.map((r) => {
    const field: TemplateField = {
      key: r.key.trim(),
      label: r.label.trim(),
      type: r.type,
      required: r.required,
    }
    if (r.type === 'number' && r.unit.trim()) field.unit = r.unit.trim()
    if (r.type === 'option') {
      field.options = r.options
        .split('\n')
        .map((o) => o.trim())
        .filter((o) => o !== '')
    }
    return field
  })
}

export type RowChange = Partial<Pick<TemplateRow, 'key' | 'label' | 'type' | 'unit' | 'required' | 'options'>>

export type TemplateAction =
  | { type: 'add' }
  | { type: 'remove'; id: string }
  | { type: 'move'; id: string; by: -1 | 1 }
  | { type: 'change'; id: string; change: RowChange }

export function templateReducer(rows: TemplateRow[], action: TemplateAction): TemplateRow[] {
  switch (action.type) {
    case 'add':
      return [...rows, emptyRow()]
    case 'remove':
      return rows.filter((r) => r.id !== action.id)
    case 'move': {
      const from = rows.findIndex((r) => r.id === action.id)
      const to = from + action.by
      if (from < 0 || to < 0 || to >= rows.length) return rows
      const next = [...rows]
      ;[next[from], next[to]] = [next[to], next[from]]
      return next
    }
    case 'change':
      return rows.map((r) => {
        if (r.id !== action.id) return r
        const next = { ...r, ...action.change }
        // A saved field keeps its key: products already store values under it.
        if (!r.isNew) next.key = r.key
        if (action.change.key !== undefined && r.isNew) next.keyTouched = true
        // While the person has not touched the key, it follows the label.
        if (action.change.label !== undefined && r.isNew && !next.keyTouched) {
          next.key = keyFromLabel(action.change.label)
        }
        return next
      })
  }
}

// useTemplateEditor keeps the rows in a reducer and gives the screen small
// functions to change them. The screen only draws; the rules live above.
export function useTemplateEditor(initial: TemplateField[]) {
  const [rows, dispatch] = useReducer(templateReducer, initial, rowsFromSchema)
  return {
    rows,
    add: () => dispatch({ type: 'add' }),
    remove: (id: string) => dispatch({ type: 'remove', id }),
    move: (id: string, by: -1 | 1) => dispatch({ type: 'move', id, by }),
    change: (id: string, change: RowChange) => dispatch({ type: 'change', id, change }),
    toSchema: () => schemaFromRows(rows),
  }
}

// templateErrors turns the API's details ({"attribute_schema.2.key":
// "duplicate_attribute_key"}) into errors per row id and part, so each input
// shows its own message.
export function templateErrors(
  details: Record<string, string>,
  rows: TemplateRow[],
): Record<string, Partial<Record<'key' | 'label' | 'type' | 'unit' | 'options', string>>> {
  const byRow: Record<string, Partial<Record<'key' | 'label' | 'type' | 'unit' | 'options', string>>> = {}
  for (const [path, code] of Object.entries(details)) {
    const match = /^attribute_schema\.(\d+)\.(key|label|type|unit|options)$/.exec(path)
    if (!match) continue
    const row = rows[Number(match[1])]
    if (!row) continue
    const part = match[2] as 'key' | 'label' | 'type' | 'unit' | 'options'
    byRow[row.id] = { ...byRow[row.id], [part]: code }
  }
  return byRow
}
