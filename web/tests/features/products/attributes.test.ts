import { describe, expect, it } from 'vitest'
import { attributesFromValues, formatAttribute, valuesFromAttributes } from '@/features/products/attributes'
import type { TemplateField } from '@/features/categories/api'

const schema: TemplateField[] = [
  { key: 'diameter_mm', label: 'Diámetro', type: 'number', unit: 'mm', required: true },
  { key: 'length_mm', label: 'Largo', type: 'number', unit: 'mm', required: false },
  { key: 'head', label: 'Cabeza', type: 'option', options: ['hex', 'allen'], required: false },
  { key: 'standard', label: 'Norma', type: 'text', required: false },
]

describe('attributesFromValues', () => {
  it('turns the inputs into the types of the template', () => {
    const { attributes, errors } = attributesFromValues(schema, {
      diameter_mm: '6',
      length_mm: '2,5',
      head: 'hex',
      standard: ' DIN 933 ',
    })
    expect(errors).toEqual({})
    expect(attributes).toEqual({ diameter_mm: 6, length_mm: 2.5, head: 'hex', standard: 'DIN 933' })
  })

  it('leaves out empty optional values and flags missing required ones', () => {
    const { attributes, errors } = attributesFromValues(schema, { diameter_mm: '', head: '' })
    expect(attributes).toEqual({})
    expect(Object.keys(errors)).toEqual(['diameter_mm'])
  })

  it('rejects a number that is not one and an option that does not exist', () => {
    const { errors } = attributesFromValues(schema, { diameter_mm: 'seis', head: 'phillips' })
    expect(Object.keys(errors).sort()).toEqual(['diameter_mm', 'head'])
  })
})

describe('valuesFromAttributes', () => {
  it('fills every field of the template, empty when the product has no value', () => {
    expect(valuesFromAttributes(schema, { diameter_mm: 6, head: 'allen' })).toEqual({
      diameter_mm: '6',
      length_mm: '',
      head: 'allen',
      standard: '',
    })
  })
})

describe('formatAttribute', () => {
  it('adds the unit to numbers', () => {
    expect(formatAttribute(schema[0], 6)).toBe('6 mm')
    expect(formatAttribute(schema[2], 'hex')).toBe('hex')
    expect(formatAttribute(undefined, 'loose')).toBe('loose')
  })
})
