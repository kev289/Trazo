// Todo lo que el front sabe de la API de productos: tipos, claves de caché y
// hooks de TanStack Query.
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../../lib/api'

export type Producto = {
  id: string
  categoria_id: string | null
  sku: string
  nombre: string
  unidad: string
  atributos: Record<string, unknown>
  stock_minimo: number
  proveedor: string | null
  codigo_barras: string | null
  creado_en: string
}

export type Existencia = {
  sede_id: string
  sede_nombre: string
  cantidad: number
  ubicacion: string | null
  actualizado_en: string
}

// GET /productos/{id} devuelve el producto con sus existencias por sede.
export type DetalleProducto = Producto & { existencias: Existencia[] }

// Lo que se manda al crear o editar (POST y PUT reciben lo mismo).
export type DatosProducto = {
  categoria_id: string | null
  sku: string
  nombre: string
  unidad: string
  atributos: Record<string, unknown>
  stock_minimo: number
  proveedor: string | null
  codigo_barras: string | null
}

type ListaProductos = { productos: Producto[]; pagina: number; limite: number }

export const LIMITE_POR_PAGINA = 25

// Claves de caché. Todas empiezan por "productos", así que invalidar
// ['productos'] refresca listas y detalles de una vez.
export const productosKeys = {
  todos: ['productos'] as const,
  lista: (q: string, pagina: number) => ['productos', 'lista', { q, pagina }] as const,
  detalle: (id: string) => ['productos', 'detalle', id] as const,
}

// useProductos trae una página de la lista. Con q usa la búsqueda tolerante
// de la API (pg_trgm: "tornilo" encuentra "Tornillo").
export function useProductos(q: string, pagina: number) {
  return useQuery({
    queryKey: productosKeys.lista(q, pagina),
    queryFn: () => {
      // URLSearchParams arma "?q=...&pagina=..." y escapa los caracteres raros.
      const params = new URLSearchParams({ pagina: String(pagina), limite: String(LIMITE_POR_PAGINA) })
      if (q) params.set('q', q)
      return api<ListaProductos>(`/productos?${params}`)
    },
    // Mientras llega la página nueva, deja ver la anterior en vez de un
    // "Cargando…" que hace saltar la tabla.
    placeholderData: keepPreviousData,
  })
}

export function useProducto(id: string) {
  return useQuery({
    queryKey: productosKeys.detalle(id),
    queryFn: () => api<DetalleProducto>(`/productos/${id}`),
  })
}

// buscarPorCodigo pide el producto con ese SKU o código de barras exacto.
// No es un hook porque se usa una sola vez, al presionar Enter en el buscador.
export function buscarPorCodigo(codigo: string) {
  return api<Producto>(`/productos/codigo/${encodeURIComponent(codigo)}`)
}

export function useCrearProducto() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (datos: DatosProducto) => api<Producto>('/productos', { method: 'POST', body: datos }),
    // Hay un producto nuevo: las listas en caché quedaron viejas.
    onSuccess: () => queryClient.invalidateQueries({ queryKey: productosKeys.todos }),
  })
}

export function useActualizarProducto(id: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (datos: DatosProducto) => api<Producto>(`/productos/${id}`, { method: 'PUT', body: datos }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: productosKeys.todos }),
  })
}

// estadoStock dice cómo está una existencia frente al stock mínimo.
export type EstadoStock = 'agotado' | 'bajo' | 'ok'

export function estadoStock(cantidad: number, minimo: number): EstadoStock {
  if (cantidad <= 0) return 'agotado'
  if (cantidad < minimo) return 'bajo'
  return 'ok'
}

// formatoNumero muestra 1500.5 como "1.500,5" (formato de Colombia).
export function formatoNumero(n: number) {
  return n.toLocaleString('es-CO', { maximumFractionDigits: 3 })
}
