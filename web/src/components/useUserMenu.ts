import { useSession } from '../features/auth/api'
import { useSignOut } from '../features/auth/useSignOut'
import { usePopover } from '../lib/usePopover'

// useUserMenu holds the logic of the user menu: who is signed in, whether the
// menu is open and how to sign out.
export function useUserMenu() {
  const { data: profile } = useSession()
  const popover = usePopover<HTMLDivElement>()
  const { signOut, pending } = useSignOut()

  return { user: profile?.user, popover, signOut, pending }
}
