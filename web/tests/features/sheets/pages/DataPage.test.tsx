import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { DataPage } from '@/features/sheets/pages/DataPage'
import type { ImportResult, Preview } from '@/features/sheets/api'
import { chooseOption, mockApi, profile, renderWithProviders, sites, SITE_A } from '@tests/utils'

const preview: Preview = {
  headers: ['Código', 'Descripción', 'Existencia', 'Notas'],
  sample: [['TOR-1', 'Tornillo M6', '12', '']],
  row_count: 3,
  mapping: { sku: 0, name: 1, quantity: 2 },
}

const checked: ImportResult = {
  applied: false,
  rows: 3,
  products: 2,
  entries: 2,
  categories_created: [],
  problem_count: 1,
  problems: [{ line: 4, sku: 'OLD-1', name: 'Viejo', problems: { sku: 'sku_exists' } }],
}

function render(extra: Parameters<typeof mockApi>[0] = {}) {
  const api = mockApi({
    'GET /me': () => ({ body: profile('admin') }),
    'GET /sites': () => ({ body: { sites } }),
    'POST /imports/products/preview': () => ({ body: preview }),
    ...extra,
  })
  renderWithProviders(<DataPage />)
  return api
}

const file = () => new File(['x'], 'inventario.xlsx', { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' })

describe('DataPage import wizard', () => {
  it('suggests the columns, checks the file and imports the rows that pass', async () => {
    const { calls } = render({
      'POST /imports/products': ({ body }) => {
        const form = body as FormData
        if (form.get('dry_run') === 'true') return { body: checked }
        return { status: 201, body: { ...checked, applied: true } }
      },
    })

    await userEvent.upload(screen.getByLabelText('Archivo de Excel o CSV'), file())
    expect(await screen.findByText(/inventario.xlsx tiene 3 filas/)).toBeInTheDocument()
    expect(screen.getByLabelText('Código (SKU)')).toHaveTextContent('Código')
    expect(screen.getByLabelText('Unidad (opcional)')).toHaveTextContent('No está en el archivo')

    await chooseOption(screen.getByLabelText('Sede si la fila no trae una'), 'Bodega central')
    await userEvent.type(screen.getByLabelText('Unidad si la fila no trae una'), 'und')
    await userEvent.click(screen.getByRole('button', { name: 'Revisar el archivo' }))

    expect(await screen.findByText(/Se pueden crear 2 productos/)).toBeInTheDocument()
    expect(screen.getByText(/Código \(SKU\): Ya hay un producto con ese código/)).toBeInTheDocument()

    const check = calls.find((c) => c.path === '/imports/products')!.body as FormData
    expect(JSON.parse(String(check.get('options')))).toEqual({
      mapping: { sku: 0, name: 1, quantity: 2 },
      default_site_id: SITE_A,
      default_unit: 'und',
    })

    await userEvent.click(screen.getByRole('button', { name: 'Importar 2 productos' }))
    expect(await screen.findByText(/Listo: se crearon 2 productos/)).toBeInTheDocument()
    const run = calls.filter((c) => c.path === '/imports/products')[1].body as FormData
    expect(run.get('dry_run')).toBeNull()
    expect(run.get('skip_invalid')).toBe('true')
  })

  it('will not check until the code and the name have a column', async () => {
    render({ 'POST /imports/products/preview': () => ({ body: { ...preview, mapping: { quantity: 2 } } }) })
    await userEvent.upload(screen.getByLabelText('Archivo de Excel o CSV'), file())
    expect(await screen.findByText('Falta decir qué columna es: Código (SKU), Nombre.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Revisar el archivo' })).toBeDisabled()

    // A column goes to one field only: giving "Existencia" to the code takes
    // it away from the quantity.
    await chooseOption(screen.getByLabelText('Código (SKU)'), 'Existencia')
    expect(screen.getByLabelText('Cantidad inicial (opcional)')).toHaveTextContent('No está en el archivo')
  })

  it('says why a file cannot be read', async () => {
    render({ 'POST /imports/products/preview': () => ({ status: 400, body: { code: 'unsupported_file' } }) })
    await userEvent.upload(screen.getByLabelText('Archivo de Excel o CSV'), file())
    expect(await screen.findByText('El archivo tiene que ser .xlsx o .csv')).toBeInTheDocument()
  })

  it('links the exports with the language', async () => {
    render()
    const excel = await screen.findByRole('link', { name: 'Productos y stock: Excel' })
    expect(excel.getAttribute('href')).toContain('/api/exports/products?format=xlsx&lang=es')
    expect(screen.getByRole('link', { name: 'Historial de movimientos: CSV' }).getAttribute('href')).toContain('format=csv')
  })
})
