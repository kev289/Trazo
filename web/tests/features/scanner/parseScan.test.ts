import { describe, expect, it } from 'vitest'
import { parseScan } from '@/features/scanner/parseScan'

const ID = '33333333-3333-4333-8333-333333333333'

describe('parseScan', () => {
  it('reads the QR of a Trazo label', () => {
    expect(parseScan(`https://app.trazo.test/q/${ID}`)).toEqual({ kind: 'product', id: ID })
  })

  it('reads the link of a product page, with or without a trailing slash', () => {
    expect(parseScan(`http://localhost:5173/products/${ID}/`)).toEqual({ kind: 'product', id: ID })
  })

  it('takes the id in lower case', () => {
    expect(parseScan(`https://app.trazo.test/q/${ID.toUpperCase()}`)).toEqual({ kind: 'product', id: ID })
  })

  it('survives a scanner typing with another keyboard layout', () => {
    // US scanner on a Spanish keyboard: ":" -> "Ñ", "/" -> "-", "-" -> "'".
    const mangled = `httpsÑ--app.trazo.test-q-${ID.replaceAll('-', "'")}`
    expect(parseScan(mangled)).toEqual({ kind: 'product', id: ID })
  })

  it('treats a SKU or an EAN as a code, trimmed', () => {
    expect(parseScan('  TOR-M6-20 ')).toEqual({ kind: 'code', code: 'TOR-M6-20' })
    expect(parseScan('7701234567890')).toEqual({ kind: 'code', code: '7701234567890' })
  })

  it('does not take a bare id as a link', () => {
    expect(parseScan(ID)).toEqual({ kind: 'code', code: ID })
  })

  it('marks the QR of something else as foreign', () => {
    expect(parseScan('https://example.com/menu')).toEqual({ kind: 'foreign', text: 'https://example.com/menu' })
  })

  it('ignores an empty scan', () => {
    expect(parseScan('   ')).toBeNull()
  })
})
