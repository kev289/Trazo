// Todo lo que el front sabe de la API de auth: tipos y hooks de TanStack Query.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, esError } from '../../lib/api'

// Perfil es lo que devuelven GET /me, el login y el registro.
export type Perfil = {
  usuario: {
    id: string
    nombre: string
    correo: string | null
    rol: string // "admin" u "operario"
    sede_id: string | null
  }
  organizacion: { id: string; nombre: string }
  sede: { id: string; nombre: string } | null // null = admin de todas las sedes
}

export type DatosLogin = { correo: string; contrasena: string }

export type DatosRegistro = {
  empresa: string
  sede: string // opcional: si va vacío, la API usa "Sede principal"
  nombre: string
  correo: string
  contrasena: string
}

// La sesión vive en la caché de TanStack Query bajo esta clave.
//   - undefined: todavía no sabemos (cargando)
//   - null: no hay sesión
//   - Perfil: hay sesión
export const claveSesion = ['sesion'] as const

// useSesion pregunta a GET /me quién está conectado. Un 401 no es un error
// para esta consulta: solo significa "no hay sesión", así que devuelve null.
export function useSesion() {
  return useQuery({
    queryKey: claveSesion,
    queryFn: async () => {
      try {
        return await api<Perfil>('/me')
      } catch (error) {
        if (esError(error, 401)) return null
        throw error
      }
    },
    staleTime: 5 * 60 * 1000, // durante 5 minutos no vuelve a preguntar
  })
}

// useLogin manda correo y contraseña. Si sale bien, la API pone la cookie y
// nosotros guardamos el perfil en la caché: así no hace falta pedir /me otra vez.
export function useLogin() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (datos: DatosLogin) => api<Perfil>('/auth/login', { method: 'POST', body: datos }),
    onSuccess: (perfil) => queryClient.setQueryData(claveSesion, perfil),
  })
}

export function useRegistro() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (datos: DatosRegistro) => api<Perfil>('/auth/registro', { method: 'POST', body: datos }),
    onSuccess: (perfil) => queryClient.setQueryData(claveSesion, perfil),
  })
}

// useLogout cierra la sesión y borra toda la caché, para que si otra persona
// entra en el mismo equipo no vea por un instante los datos de la anterior.
export function useLogout() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () => api('/auth/logout', { method: 'POST' }),
    // onSettled corre salga bien o mal: aunque la API falle, en este
    // navegador la sesión se da por cerrada.
    onSettled: () => {
      queryClient.clear()
      queryClient.setQueryData(claveSesion, null)
    },
  })
}
