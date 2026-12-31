import { useEffect, useRef, type ReactNode } from 'react'
import { Link, NavLink } from 'react-router'
import { Logo } from './Logo'
import { IconoAjustes, IconoAlertas, IconoEscanear, IconoInicio, IconoMovimientos, IconoProductos } from './Iconos'

// Dock de navegación, como el Dock de macOS pero arriba y flotando.
//
// El efecto de crecer: cuando el mouse se mueve sobre el dock, cada ícono mide
// qué tan lejos está del mouse y crece de 42 a 68 px según una curva coseno
// (más cerca = más grande). Como cambia su ancho de verdad, los vecinos se
// apartan solos. Solo pasa con mouse; en pantallas táctiles no hay efecto.

const BASE = 42
const MAXIMO = 68
const RADIO = 120 // a esta distancia (px) del mouse el ícono ya no crece

type Item = { ruta: string; nombre: string; icono: ReactNode }

const PRINCIPALES: Item[] = [
  { ruta: '/inicio', nombre: 'Inicio', icono: <IconoInicio /> },
  { ruta: '/productos', nombre: 'Productos', icono: <IconoProductos /> },
  { ruta: '/movimientos', nombre: 'Movimientos', icono: <IconoMovimientos /> },
  { ruta: '/escanear', nombre: 'Escanear', icono: <IconoEscanear /> },
  { ruta: '/alertas', nombre: 'Alertas', icono: <IconoAlertas /> },
]
const AJUSTES: Item = { ruta: '/ajustes', nombre: 'Ajustes', icono: <IconoAjustes /> }

// tamanoSegun da el tamaño de un ícono según su distancia al mouse.
//   distancia 0      -> 68 px
//   distancia 120+   -> 42 px
//   en medio         -> curva coseno, que arranca y termina suave
function tamanoSegun(distancia: number) {
  if (distancia >= RADIO) return BASE
  const factor = (1 + Math.cos((Math.PI * distancia) / RADIO)) / 2
  return BASE + (MAXIMO - BASE) * factor
}

export function Dock() {
  const dock = useRef<HTMLElement>(null)
  const cuadro = useRef(0)

  useEffect(() => {
    const el = dock.current
    if (!el) return
    // Solo con un mouse de verdad (no en celular ni tablet táctil).
    const conMouse = window.matchMedia('(hover: hover) and (pointer: fine)')
    const reducir = window.matchMedia('(prefers-reduced-motion: reduce)')

    function actualizar(x: number | null) {
      // Cambiamos el tamaño directo en el DOM (variable CSS --tam) en vez de
      // guardar estado de React: así no se vuelve a pintar el componente en
      // cada movimiento del mouse.
      for (const item of el!.querySelectorAll<HTMLElement>('[data-crece]')) {
        if (x === null) {
          item.style.removeProperty('--tam')
          continue
        }
        const caja = item.getBoundingClientRect()
        const centro = caja.left + caja.width / 2
        item.style.setProperty('--tam', `${tamanoSegun(Math.abs(x - centro))}px`)
      }
    }

    function alMover(e: MouseEvent) {
      if (!conMouse.matches || reducir.matches) return
      cancelAnimationFrame(cuadro.current)
      // requestAnimationFrame: como mucho un cálculo por cuadro de pantalla.
      cuadro.current = requestAnimationFrame(() => actualizar(e.clientX))
    }
    function alSalir() {
      cancelAnimationFrame(cuadro.current)
      actualizar(null)
    }

    el.addEventListener('mousemove', alMover)
    el.addEventListener('mouseleave', alSalir)
    return () => {
      el.removeEventListener('mousemove', alMover)
      el.removeEventListener('mouseleave', alSalir)
      cancelAnimationFrame(cuadro.current)
    }
  }, [])

  return (
    <nav ref={dock} className="dock" aria-label="Principal">
      {/* El logo no crece: es la marca, no un botón más. */}
      <Link to="/inicio" className="dock__logo" aria-label="Trazo, ir a inicio">
        <Logo variante="icono" />
      </Link>
      <span className="dock__separador dock__separador--logo" aria-hidden="true" />
      {PRINCIPALES.map((item) => (
        <ItemDock key={item.ruta} item={item} />
      ))}
      <span className="dock__separador" aria-hidden="true" />
      <ItemDock item={AJUSTES} />
    </nav>
  )
}

function ItemDock({ item }: { item: Item }) {
  return (
    // NavLink pone la clase "active" en la sección actual (punto turquesa).
    <NavLink to={item.ruta} className="dock__item" data-crece aria-label={item.nombre}>
      <span className="dock__icono">{item.icono}</span>
      <span className="dock__nombre" aria-hidden="true">
        {item.nombre}
      </span>
    </NavLink>
  )
}
