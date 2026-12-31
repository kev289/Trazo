import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Logo } from '@/components/ui/Logo'

// jsdom does not apply Tailwind, so the test checks that the colors come from
// the theme's tokens: those are what change with data-theme.
describe('Logo', () => {
  it('draws the icon with theme colors, not fixed ones', () => {
    render(<Logo variant="icon" />)
    const logo = screen.getByRole('img', { name: 'Trazo' })
    const square = logo.querySelector('rect')!
    const letter = square.nextElementSibling!
    const shelf = letter.nextElementSibling!

    expect(square).toHaveClass('fill-fg')
    expect(letter).toHaveClass('fill-bg')
    expect(shelf).toHaveClass('stroke-accent')
    expect(logo.outerHTML).not.toMatch(/#[0-9a-f]{6}/i)
  })

  it('draws the full logo in the color of the text around it', () => {
    render(<Logo variant="full" />)
    const logo = screen.getByRole('img', { name: 'Trazo' })

    expect(logo.querySelector('rect')).not.toBeInTheDocument()
    expect(logo.querySelector('g')).toHaveClass('fill-current')
  })
})
