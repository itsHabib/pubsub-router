interface InlineAlertProps {
  type: 'error' | 'warning' | 'info'
  message: string
  action?: { label: string; href: string }
}

const TYPE_STYLES: Record<InlineAlertProps['type'], string> = {
  error: 'bg-red-50 border-red-200 text-red-800',
  warning: 'bg-yellow-50 border-yellow-200 text-yellow-800',
  info: 'bg-blue-50 border-blue-200 text-blue-800',
}

const ACTION_STYLES: Record<InlineAlertProps['type'], string> = {
  error: 'text-red-700 hover:text-red-900',
  warning: 'text-yellow-700 hover:text-yellow-900',
  info: 'text-blue-700 hover:text-blue-900',
}

export function InlineAlert({ type, message, action }: InlineAlertProps): JSX.Element {
  return (
    <div
      className={`flex items-center gap-3 rounded-md border px-4 py-3 text-sm ${TYPE_STYLES[type]}`}
      role={type === 'error' ? 'alert' : 'status'}
    >
      <span className="flex-1">{message}</span>
      {action !== undefined && (
        <a
          href={action.href}
          className={`shrink-0 font-medium underline hover:no-underline ${ACTION_STYLES[type]}`}
        >
          {action.label}
        </a>
      )}
    </div>
  )
}
