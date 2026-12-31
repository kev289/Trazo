import { Outlet } from 'react-router'
import { LiveStatus } from '../features/live/LiveStatus'
import { useLiveUpdates } from '../features/live/useLiveUpdates'
import { Dock } from './Dock'

// Layout is the frame of the signed-in app: the floating dock on top (at the
// bottom on phones) and each screen's content below (<Outlet />).
export function Layout() {
  // One live connection for the whole signed-in app; it closes on logout,
  // when the Layout is no longer drawn.
  const live = useLiveUpdates()
  return (
    <div className="app">
      <Dock />
      <LiveStatus status={live} />
      <main className="content">
        <Outlet />
      </main>
    </div>
  )
}
