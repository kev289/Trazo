import { Outlet } from 'react-router'
import { Dock } from './Dock'

// Layout is the frame of the signed-in app: the floating dock on top (at the
// bottom on phones) and each screen's content below (<Outlet />).
export function Layout() {
  return (
    <div className="app">
      <Dock />
      <main className="content">
        <Outlet />
      </main>
    </div>
  )
}
