import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { FilterEditor } from '../FilterEditor'

describe('FilterEditor', () => {
  it('renders existing entries from value prop', () => {
    const value = { foo: 'bar', baz: 'qux' }
    render(<FilterEditor value={value} onChange={() => undefined} />)

    const keyInputs = screen.getAllByRole('textbox')
    const keys = keyInputs.map((el) => (el as HTMLInputElement).value)
    expect(keys).toContain('foo')
    expect(keys).toContain('baz')
    expect(keys).toContain('bar')
    expect(keys).toContain('qux')
  })

  it('clicking "Add filter entry" adds a new row', () => {
    render(<FilterEditor value={{}} onChange={() => undefined} />)

    // Initially no rows
    expect(screen.queryAllByRole('textbox')).toHaveLength(0)

    fireEvent.click(screen.getByRole('button', { name: /add filter entry/i }))

    // Now there should be 2 inputs (key + value)
    expect(screen.queryAllByRole('textbox')).toHaveLength(2)
  })

  it('removing an entry calls onChange with the entry removed', () => {
    const onChange = vi.fn()
    const value = { keep: 'me', remove: 'this' }
    render(<FilterEditor value={value} onChange={onChange} />)

    // Click the remove button for the second entry (remove: this)
    const removeButtons = screen.getAllByRole('button', { name: /remove filter entry/i })
    fireEvent.click(removeButtons[1])

    expect(onChange).toHaveBeenCalledWith({ keep: 'me' })
  })

  it('disables the add button when at 10 entries', () => {
    const tenEntries: Record<string, string> = {}
    for (let i = 0; i < 10; i++) {
      tenEntries[`key${i}`] = `val${i}`
    }
    render(<FilterEditor value={tenEntries} onChange={() => undefined} />)

    const addButton = screen.getByRole('button', { name: /add filter entry/i })
    expect(addButton).toBeDisabled()
  })
})
