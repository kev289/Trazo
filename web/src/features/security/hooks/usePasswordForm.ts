import { useState, type FormEvent } from 'react'
import { useChangePassword } from '@/features/security/api'

// usePasswordForm holds the change-password form: the three fields, a check
// that the new password was typed the same twice, and the API's answer.
export function usePasswordForm() {
  const change = useChangePassword()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [repeat, setRepeat] = useState('')
  const mismatch = repeat !== '' && next !== repeat
  const ready = current !== '' && next !== '' && next === repeat

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!ready) return
    change.mutate(
      { current_password: current, new_password: next },
      {
        onSuccess: () => {
          setCurrent('')
          setNext('')
          setRepeat('')
        },
      },
    )
  }

  return { current, setCurrent, next, setNext, repeat, setRepeat, mismatch, ready, submit, change }
}
