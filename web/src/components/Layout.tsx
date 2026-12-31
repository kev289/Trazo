import { Outlet } from 'react-router'
import { useLiveUpdates } from '../features/live/useLiveUpdates'
import { Dock } from './Dock'
import { TopBar } from './TopBar'

// Layout is the frame of the signed-in app: the floating dock on top (at the
// bottom on phones), the live sign, language and theme at the top right, and
// each screen's content below (<Outlet />).
export function Layout() {
  // One live connection for the whole signed-in app; it closes on logout,
  // when the Layout is no longer drawn.
  const live = useLiveUpdates()
  return (
    <div className="min-h-screen">
      <Dock />
      <TopBar live={live} />
      <main className="mx-auto max-w-[1200px] px-8 pb-12 pt-[120px] max-xl:pt-[72px] max-md:px-4 max-md:pb-[104px] max-md:pt-4">
        <Outlet />
      </main>
    </div>
  )
}
