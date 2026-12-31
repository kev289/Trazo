// useSelect holds the logic of the app's own select (components/ui/Select.tsx),
// following the "select-only combobox" pattern of the WAI-ARIA guide. The focus
// stays on the button the whole time; `active` is the highlighted option.
//
//   Closed: Enter, Space, the arrows, Home and End open the list.
//   Open:   the arrows, Home and End move; Enter, Space and Tab choose;
//           Escape closes without choosing.
//   Typing letters jumps to the option that starts with them.
import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { usePopover } from './usePopover'

export type SelectOption = { value: string; label: string }

const TYPING_PAUSE = 600 // ms without typing before a new search starts

// plain lowers the case and drops the accents, so "a" finds "Álvaro".
const plain = (text: string) => text.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase()

// findTyped returns the index of the next option that starts with what was
// typed, or -1. The same letter again and again walks through its options.
export function findTyped(options: SelectOption[], typed: string, from: number) {
  const repeated = [...typed].every((c) => c === typed[0])
  const query = plain(repeated ? typed[0] : typed)
  const start = repeated ? from + 1 : from
  for (let i = 0; i < options.length; i++) {
    const index = (start + i + options.length) % options.length
    if (plain(options[index].label).startsWith(query)) return index
  }
  return -1
}

export function useSelect(options: SelectOption[], value: string, onChange: (value: string) => void) {
  const popover = usePopover<HTMLDivElement>()
  const { open, close } = popover
  const [active, setActive] = useState(0)
  const typed = useRef('')
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)

  const selected = options.findIndex((o) => o.value === value)
  // The options can change while the list is open (they are still loading).
  const highlighted = Math.min(Math.max(active, 0), options.length - 1)

  useEffect(() => () => clearTimeout(timer.current), [])

  function show(index = Math.max(selected, 0)) {
    setActive(index)
    if (!open) popover.toggle()
  }

  function choose(index: number) {
    const option = options[index]
    close()
    if (option && option.value !== value) onChange(option.value)
  }

  function type(char: string) {
    clearTimeout(timer.current)
    timer.current = setTimeout(() => (typed.current = ''), TYPING_PAUSE)
    typed.current += char
    const found = findTyped(options, typed.current, open ? highlighted : selected)
    if (found >= 0) show(found)
  }

  function onKeyDown(e: KeyboardEvent<HTMLButtonElement>) {
    if (e.ctrlKey || e.metaKey) return
    const { key } = e
    // A space in the middle of a search is one more letter, not a choice.
    if (key.length === 1 && !e.altKey && (key !== ' ' || typed.current)) {
      e.preventDefault()
      type(key)
      return
    }

    if (!open) {
      if (!['Enter', ' ', 'ArrowDown', 'ArrowUp', 'Home', 'End'].includes(key)) return
      e.preventDefault()
      if (key === 'Home') show(0)
      else if (key === 'End') show(options.length - 1)
      else show()
      return
    }

    switch (key) {
      case 'ArrowDown':
        setActive(Math.min(highlighted + 1, options.length - 1))
        break
      case 'ArrowUp':
        if (e.altKey) choose(highlighted)
        else setActive(Math.max(highlighted - 1, 0))
        break
      case 'Home':
        setActive(0)
        break
      case 'End':
        setActive(options.length - 1)
        break
      case 'Enter':
      case ' ':
        choose(highlighted)
        break
      case 'Tab':
        choose(highlighted)
        return // the focus moves on as usual
      case 'Escape':
        // Only the list closes, not the side panel behind it.
        e.stopPropagation()
        close()
        break
      default:
        return
    }
    e.preventDefault()
  }

  return {
    open,
    root: popover.root,
    trigger: popover.trigger,
    selected,
    highlighted,
    setActive,
    choose,
    onKeyDown,
    onClick: () => {
      // Safari does not focus a button on click, and the keys need it.
      popover.trigger.current?.focus()
      if (open) close()
      else show()
    },
    onBlur: () => close(),
  }
}
