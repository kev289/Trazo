import { Outlet } from 'react-router'
import { Dock } from './Dock'

// Layout es el marco de la app con sesión: el dock flotante arriba (abajo en
// celular) y el contenido de cada pantalla debajo (<Outlet />).
export function Layout() {
  return (
    <div className="app">
      <Dock />
      <main className="contenido">
        <Outlet />
      </main>
    </div>
  )
}
