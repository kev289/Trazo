import { renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { describe, expect, it } from 'vitest'
import { saveSite, useCurrentSite } from '@/features/sites/currentSite'
import { mockApi, profile, SITE_A, SITE_B, sites } from '@tests/utils'

function wrapper({ children }: { children: ReactNode }) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>
}

function apiFor(role: 'admin' | 'operator') {
  mockApi({
    'GET /me': () => ({ body: profile(role) }),
    'GET /sites': () => ({ body: { sites } }),
  })
}

describe('useCurrentSite', () => {
  it('is "all sites" for an admin who never picked one', async () => {
    apiFor('admin')
    const { result } = renderHook(() => useCurrentSite(), { wrapper })
    await waitFor(() => expect(result.current.ready).toBe(true))
    expect(result.current.siteId).toBeNull()
    expect(result.current.canChange).toBe(true)
    expect(result.current.sites).toHaveLength(2)
  })

  it('follows a change made anywhere in the app', async () => {
    apiFor('admin')
    const { result } = renderHook(() => useCurrentSite(), { wrapper })
    await waitFor(() => expect(result.current.ready).toBe(true))
    saveSite(SITE_B)
    await waitFor(() => expect(result.current.site?.name).toBe('Planta norte'))
    saveSite(null)
    await waitFor(() => expect(result.current.siteId).toBeNull())
  })

  it('falls back to all sites when the saved one no longer exists', async () => {
    localStorage.setItem('trazo.site', '99999999-9999-4999-8999-999999999999')
    apiFor('admin')
    const { result } = renderHook(() => useCurrentSite(), { wrapper })
    await waitFor(() => expect(result.current.ready).toBe(true))
    expect(result.current.siteId).toBeNull()
  })

  it("keeps an operator on their own site, whatever was saved", async () => {
    localStorage.setItem('trazo.site', SITE_B)
    apiFor('operator')
    const { result } = renderHook(() => useCurrentSite(), { wrapper })
    await waitFor(() => expect(result.current.ready).toBe(true))
    expect(result.current.siteId).toBe(SITE_A)
    expect(result.current.site?.name).toBe('Bodega central')
    expect(result.current.canChange).toBe(false)
  })
})
