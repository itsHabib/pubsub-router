interface EmptyStateProps {
  message: string
  action?: { label: string; onClick?: () => void; href?: string }
}

export function EmptyState({ message, action }: EmptyStateProps): JSX.Element {
  return (
    <div className="flex flex-col items-center justify-center py-16 text-center">
      <p className="text-gray-500">{message}</p>
      {action !== undefined && (
        <div className="mt-4">
          {action.href !== undefined ? (
            <a
              href={action.href}
              className="inline-flex items-center rounded-md bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
            >
              {action.label}
            </a>
          ) : (
            <button
              onClick={action.onClick}
              className="inline-flex items-center rounded-md bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
            >
              {action.label}
            </button>
          )}
        </div>
      )}
    </div>
  )
}
