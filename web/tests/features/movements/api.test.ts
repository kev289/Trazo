import { describe, expect, it } from 'vitest'
import { dayRange } from '@/features/movements/api'

describe('dayRange', () => {
  it('goes from the start of the first day to the start of the day after the last one', () => {
    expect(dayRange('2026-12-30', '2026-12-31')).toEqual({
      from: new Date(2026, 11, 30).toISOString(),
      to: new Date(2027, 0, 1).toISOString(),
    })
  })

  it('leaves out what is empty', () => {
    expect(dayRange('', '')).toEqual({})
    expect(dayRange('2026-12-30', '')).toEqual({ from: new Date(2026, 11, 30).toISOString() })
  })
})
