import { useState, useEffect } from 'react'
import { Button } from '../ui/Button'

interface FilterEditorProps {
  value: Record<string, string>
  onChange: (value: Record<string, string>) => void
}

interface FilterRow {
  key: string
  val: string
  keyError: string
  valError: string
}

function validateEntry(s: string, label: string): string {
  if (s.trim() === '') return `${label} must not be empty`
  if (s.length > 64) return `${label} must not exceed 64 characters`
  return ''
}

function recordToRows(record: Record<string, string>): FilterRow[] {
  return Object.entries(record).map(([k, v]) => ({
    key: k,
    val: v,
    keyError: '',
    valError: '',
  }))
}

function rowsToRecord(rows: FilterRow[]): Record<string, string> {
  const result: Record<string, string> = {}
  for (const row of rows) {
    if (row.key !== '') {
      result[row.key] = row.val
    }
  }
  return result
}

export function FilterEditor({ value, onChange }: FilterEditorProps): JSX.Element {
  const [rows, setRows] = useState<FilterRow[]>(() => recordToRows(value))

  // Sync external value changes when value reference changes (e.g. form reset)
  useEffect(() => {
    setRows(recordToRows(value))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [JSON.stringify(value)])

  function updateRow(index: number, field: 'key' | 'val', newValue: string) {
    const next = rows.map((row, i) => {
      if (i !== index) return row
      const updated = { ...row, [field]: newValue }
      if (field === 'key') {
        updated.keyError = validateEntry(newValue, 'Key')
      } else {
        updated.valError = validateEntry(newValue, 'Value')
      }
      return updated
    })
    setRows(next)
    onChange(rowsToRecord(next))
  }

  function removeRow(index: number) {
    const next = rows.filter((_, i) => i !== index)
    setRows(next)
    onChange(rowsToRecord(next))
  }

  function addRow() {
    if (rows.length >= 10) return
    const next = [...rows, { key: '', val: '', keyError: '', valError: '' }]
    setRows(next)
  }

  const atLimit = rows.length >= 10

  return (
    <div className="space-y-2">
      {rows.length === 0 && (
        <p className="text-sm text-gray-500 italic">No filter entries. Add one below.</p>
      )}
      {rows.map((row, index) => (
        <div key={index} className="flex flex-col gap-1">
          <div className="flex items-center gap-2">
            <div className="flex-1">
              <input
                type="text"
                aria-label={`Filter key ${index + 1}`}
                placeholder="key"
                value={row.key}
                onChange={(e) => updateRow(index, 'key', e.target.value)}
                className={`w-full rounded-md border px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500 ${
                  row.keyError ? 'border-red-400' : 'border-gray-300'
                }`}
              />
              {row.keyError && (
                <p className="mt-0.5 text-xs text-red-600">{row.keyError}</p>
              )}
            </div>
            <div className="flex-1">
              <input
                type="text"
                aria-label={`Filter value ${index + 1}`}
                placeholder="value"
                value={row.val}
                onChange={(e) => updateRow(index, 'val', e.target.value)}
                className={`w-full rounded-md border px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500 ${
                  row.valError ? 'border-red-400' : 'border-gray-300'
                }`}
              />
              {row.valError && (
                <p className="mt-0.5 text-xs text-red-600">{row.valError}</p>
              )}
            </div>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => removeRow(index)}
              aria-label={`Remove filter entry ${index + 1}`}
            >
              Remove
            </Button>
          </div>
        </div>
      ))}
      <Button
        type="button"
        variant="secondary"
        size="sm"
        onClick={addRow}
        disabled={atLimit}
        aria-label="Add filter entry"
      >
        Add filter entry
      </Button>
      {atLimit && (
        <p className="text-xs text-gray-500">Maximum of 10 filter entries reached.</p>
      )}
    </div>
  )
}
