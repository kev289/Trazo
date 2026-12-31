import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Dock } from '@/components/layout/Dock'
import { mockApi, renderWithProviders } from '@tests/utils'

describe('Dock', () => {
  it('shows how many alerts nobody has seen', async () => {
    mockApi({ 'GET /alerts': () => ({ body: { alerts: [], active: 4, unacknowledged: 3 } }) })
    renderWithProviders(<Dock />)

    const link = await screen.findByRole('link', { name: 'Alertas, 3 sin revisar' })
    expect(link).toHaveTextContent('3')
  })

  it('shows no count when every alert was seen', async () => {
    const { calls } = mockApi({ 'GET /alerts': () => ({ body: { alerts: [], active: 2, unacknowledged: 0 } }) })
    renderWithProviders(<Dock />)

    await screen.findByRole('link', { name: 'Alertas' })
    expect(calls.some((c) => c.path === '/alerts')).toBe(true)
    expect(screen.queryByRole('link', { name: /sin revisar/ })).not.toBeInTheDocument()
  })
})
