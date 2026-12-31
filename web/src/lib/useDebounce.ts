import { useEffect, useState } from 'react'

// useDebounce devuelve el valor, pero solo después de que deja de cambiar
// por `ms` milisegundos. Mientras la persona escribe "tornillo", no se hace
// una búsqueda por cada letra: se hace una sola cuando hace una pausa.
export function useDebounce<T>(valor: T, ms = 300): T {
  const [retrasado, setRetrasado] = useState(valor)

  useEffect(() => {
    const id = setTimeout(() => setRetrasado(valor), ms)
    // Si el valor cambia antes de tiempo, React corre esta limpieza y el
    // temporizador anterior se cancela.
    return () => clearTimeout(id)
  }, [valor, ms])

  return retrasado
}
