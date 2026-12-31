import { useEffect, useId, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { CheckIcon, ChevronIcon } from './Icons'
import { useSelect, type SelectOption } from '@/hooks/useSelect'

// Select is the app's own <select>: the same look as the other fields, with a
// list drawn with the design tokens. Label it with <label htmlFor={id}>.
// The keyboard and the open state live in hooks/useSelect.ts.
type Props = {
  id: string
  value: string
  options: SelectOption[]
  onChange: (value: string) => void
  disabled?: boolean
  'aria-invalid'?: boolean
  'aria-describedby'?: string
}

export function Select({ id, value, options, onChange, disabled, ...aria }: Props) {
  const { t } = useTranslation()
  const select = useSelect(options, value, onChange)
  const listId = useId()
  const optionId = (index: number) => `${listId}-${index}`
  const list = useRef<HTMLUListElement>(null)

  // Keeps the highlighted option in sight in a long list.
  useEffect(() => {
    if (!select.open) return
    const option = list.current?.children[select.highlighted]
    option?.scrollIntoView?.({ block: 'nearest' })
  }, [select.open, select.highlighted])

  return (
    <div className="relative w-full" ref={select.root}>
      <button
        ref={select.trigger}
        id={id}
        type="button"
        role="combobox"
        aria-haspopup="listbox"
        aria-expanded={select.open}
        aria-controls={select.open ? listId : undefined}
        aria-activedescendant={select.open ? optionId(select.highlighted) : undefined}
        className="flex min-h-input w-full items-center justify-between gap-3 rounded-md border border-line-strong bg-surface px-3.5 py-2 text-left text-fg hover:bg-hover disabled:cursor-not-allowed disabled:opacity-45 aria-invalid:border-danger [&_svg]:size-5 [&_svg]:shrink-0"
        disabled={disabled}
        onClick={select.onClick}
        onKeyDown={select.onKeyDown}
        onBlur={select.onBlur}
        {...aria}
      >
        <span className="truncate">{/* A value that is not (yet) in the list must not pass for another one. */}
          {options[select.selected]?.label ?? t('common.none')}</span>
        <ChevronIcon />
      </button>
      {select.open && (
        <ul
          ref={list}
          id={listId}
          role="listbox"
          aria-labelledby={id}
          className="absolute left-0 top-[calc(100%+8px)] z-30 m-0 max-h-72 w-full min-w-[220px] animate-fade-in list-none overflow-y-auto overscroll-contain rounded-lg border border-line bg-surface p-1.5 shadow-float"
          // Pressing inside the list (or on its scroll bar) keeps the focus on
          // the button, so the list does not close before the click.
          onMouseDown={(e) => e.preventDefault()}
        >
          {options.map((option, index) => (
            <li
              key={option.value}
              id={optionId(index)}
              role="option"
              aria-selected={index === select.selected}
              data-active={index === select.highlighted || undefined}
              className="flex min-h-control cursor-pointer items-center justify-between gap-3 rounded-md px-3 py-2 break-words data-active:bg-hover data-active:shadow-[inset_0_0_0_2px_var(--accent)] aria-selected:font-semibold [&_svg]:size-[18px] [&_svg]:shrink-0"
              onMouseMove={() => select.setActive(index)}
              onClick={() => select.choose(index)}
            >
              <span className="min-w-0">{option.label}</span>
              {index === select.selected && <CheckIcon />}
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
