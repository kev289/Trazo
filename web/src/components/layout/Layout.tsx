import { Outlet } from 'react-router'
import { LiveStatus } from '@/features/live/components/LiveStatus'
import { useLiveUpdates } from '@/features/live/hooks/useLiveUpdates'
import { Dock } from './Dock'
import { TopBar } from './TopBar'

// Layout is the frame of the signed-in app: the floating dock on top (at the
// bottom on phones), the top bar (site, language, theme and user), the live
// sign in the bottom right corner and each screen's content (<Outlet />).
export function Layout() {
  // One live connection for the whole signed-in app; it closes on logout,
  // when the Layout is no longer drawn.
  const live = useLiveUpdates()
  return (
    <div className="min-h-screen">
      <Dock />
      <TopBar />
      <main className="mx-auto max-w-[1200px] px-8 pb-20 pt-4 xl:pt-[120px] max-md:px-4 max-md:pb-[128px] max-md:pt-4">
        <Outlet />
      </main>
      <LiveStatus status={live} aboveDock />
    </div>
  )
}
