import { describe, expect, it } from 'vitest'
import { ui } from '@/lib/ui'

// Layout cannot be measured in jsdom, so these tests guard the classes that
// caused the gaps in the movement panel.
describe('ui.field and ui.formRow', () => {
  it('a field does not grow on its own, so a column of fields has no gaps', () => {
    expect(ui.field.split(' ')).not.toContain('flex-1')
  })

  it('the fields of a form row share the width on wide screens only', () => {
    const classes = ui.formRow.split(' ')
    expect(classes).toContain('[&>*]:flex-1')
    expect(classes).toContain('[&>*]:min-w-0')
    expect(classes).toContain('max-md:[&>*]:flex-none')
  })
})
