// Cliente HTTP de Trazo: un envoltorio pequeño sobre fetch.
//
// Todas las llamadas a la API pasan por aquí, así que en un solo lugar se
// decide la URL base, que se mande la cookie, cómo se lee el JSON y cómo se
// convierte un error del backend en un error de JavaScript.

// En desarrollo Vite reenvía /api a la API de Go (ver vite.config.ts).
const BASE = '/api'

// Forma de los errores del backend: {"codigo": "...", "mensaje": "...", "detalles": {...}}
type CuerpoError = {
  codigo?: string
  mensaje?: string
  detalles?: Record<string, string>
}

// ApiError guarda todo lo que el backend dijo, para que cada pantalla decida
// qué mostrar: el status (401, 409...), el código fijo y los campos inválidos.
export class ApiError extends Error {
  status: number
  codigo: string
  detalles: Record<string, string>

  constructor(status: number, cuerpo: CuerpoError) {
    super(cuerpo.mensaje ?? 'Algo salió mal, intenta de nuevo')
    this.name = 'ApiError'
    this.status = status
    this.codigo = cuerpo.codigo ?? 'desconocido'
    this.detalles = cuerpo.detalles ?? {}
  }
}

// api hace la petición y devuelve el JSON ya tipado (T).
//
//   const me = await api<Perfil>('/me')
//   await api('/auth/login', { method: 'POST', body: { correo, contrasena } })
export async function api<T = void>(
  ruta: string,
  opciones: { method?: string; body?: unknown } = {},
): Promise<T> {
  let respuesta: Response
  try {
    respuesta = await fetch(BASE + ruta, {
      method: opciones.method ?? 'GET',
      // "same-origin": manda la cookie de sesión. Como el front y la API
      // están en el mismo origen (gracias al proxy), no hace falta más.
      credentials: 'same-origin',
      headers: opciones.body !== undefined ? { 'Content-Type': 'application/json' } : undefined,
      body: opciones.body !== undefined ? JSON.stringify(opciones.body) : undefined,
    })
  } catch {
    // fetch solo falla así cuando no hubo respuesta (API apagada, sin red).
    throw new ApiError(0, { codigo: 'sin_conexion', mensaje: 'No hay conexión con el servidor' })
  }

  // 204 No Content (por ejemplo el logout): no hay cuerpo que leer.
  if (respuesta.status === 204) {
    return undefined as T
  }

  // Si el cuerpo no es JSON (un 502 del proxy, por ejemplo), seguimos con {}.
  const cuerpo = await respuesta.json().catch(() => ({}))

  if (!respuesta.ok) {
    throw new ApiError(respuesta.status, cuerpo)
  }
  return cuerpo as T
}

// esError dice si un error es de la API con cierto status. Sirve en los
// componentes: if (esError(error, 404)) ...
export function esError(error: unknown, status: number): error is ApiError {
  return error instanceof ApiError && error.status === status
}
