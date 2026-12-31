import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { Select } from '@/components/ui/Select'
import { findTyped } from '@/hooks/useSelect'

const options = [
  { value: '', label: 'Todas' },
  { value: 'a', label: 'Álamo' },
  { value: 'b', label: 'Bodega' },
  { value: 'c', label: 'Bodega sur' },
]

function Example({ onChange = (_: string) => {}, disabled = false }) {
  const [value, setValue] = useState('')
  return (
    <form onSubmit={(e) => e.preventDefault()}>
      <label htmlFor="example">Sede</label>
      <Select
        id="example"
        value={value}
        options={options}
        disabled={disabled}
        onChange={(v) => {
          setValue(v)
          onChange(v)
        }}
      />
      <button type="button">siguiente</button>
    </form>
  )
}

const combobox = () => screen.getByRole('combobox', { name: 'Sede' })
const active = () => document.getElementById(combobox().getAttribute('aria-activedescendant')!)

describe('Select', () => {
  it('opens with the keyboard, moves with the arrows and chooses with Enter', async () => {
    const onChange = vi.fn()
    render(<Example onChange={onChange} />)
    await userEvent.tab()
    expect(combobox()).toHaveFocus()

    await userEvent.keyboard('{ArrowDown}')
    expect(active()).toHaveTextContent('Todas')
    await userEvent.keyboard('{ArrowDown}{ArrowDown}{ArrowUp}')
    expect(active()).toHaveTextContent('Álamo')
    await userEvent.keyboard('{End}')
    expect(active()).toHaveTextContent('Bodega sur')
    await userEvent.keyboard('{Home}{ArrowDown}{Enter}')

    expect(onChange).toHaveBeenCalledExactlyOnceWith('a')
    expect(combobox()).toHaveTextContent('Álamo')
    expect(combobox()).toHaveFocus()
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument()
  })

  it('opens and chooses with Space, and marks the chosen option', async () => {
    const onChange = vi.fn()
    render(<Example onChange={onChange} />)
    await userEvent.tab()
    await userEvent.keyboard(' {ArrowDown}{ArrowDown} ')
    expect(onChange).toHaveBeenCalledExactlyOnceWith('b')

    await userEvent.keyboard(' ')
    expect(screen.getByRole('option', { name: 'Bodega' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('option', { name: 'Todas' })).toHaveAttribute('aria-selected', 'false')
  })

  it('closes with Escape without choosing', async () => {
    const onChange = vi.fn()
    render(<Example onChange={onChange} />)
    await userEvent.click(combobox())
    await userEvent.keyboard('{ArrowDown}{Escape}')

    expect(screen.queryByRole('listbox')).not.toBeInTheDocument()
    expect(onChange).not.toHaveBeenCalled()
  })

  it('chooses the highlighted option with Tab and moves on', async () => {
    const onChange = vi.fn()
    render(<Example onChange={onChange} />)
    await userEvent.tab()
    await userEvent.keyboard('{ArrowDown}{ArrowDown}')
    await userEvent.tab()

    expect(onChange).toHaveBeenCalledExactlyOnceWith('a')
    expect(screen.getByRole('button', { name: 'siguiente' })).toHaveFocus()
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument()
  })

  it('jumps to the option that starts with what is typed, ignoring accents', async () => {
    render(<Example />)
    await userEvent.tab()
    await userEvent.keyboard('a')
    expect(active()).toHaveTextContent('Álamo')
  })

  it('works with the mouse and closes on a click outside', async () => {
    const onChange = vi.fn()
    render(<Example onChange={onChange} />)
    await userEvent.click(combobox())
    await userEvent.click(screen.getByRole('option', { name: 'Bodega sur' }))
    expect(onChange).toHaveBeenCalledExactlyOnceWith('c')

    await userEvent.click(combobox())
    await userEvent.click(document.body)
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument()
  })

  it('does not open when it is disabled', async () => {
    render(<Example disabled />)
    await userEvent.click(combobox())
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument()
  })

  it('does not show another option for a value that is not in the list', () => {
    render(<Select id="stale" value="gone" options={options} onChange={() => {}} />)
    expect(screen.getByRole('combobox')).toHaveTextContent('—')
  })

  it('walks through the options of a repeated letter', () => {
    expect(findTyped(options, 'b', 0)).toBe(2)
    expect(findTyped(options, 'bb', 2)).toBe(3)
    expect(findTyped(options, 'bodega s', 2)).toBe(3)
    expect(findTyped(options, 'z', 0)).toBe(-1)
  })
})
