interface ErrorBannerProps {
  message: string
  onRetry?: () => void
}

export function ErrorBanner({ message, onRetry }: ErrorBannerProps): JSX.Element {
  return (
    <div className="flex items-center gap-4 rounded-md bg-red-50 border border-red-200 px-4 py-3 text-sm text-red-800">
      <span className="flex-1">{message}</span>
      {onRetry !== undefined && (
        <button
          onClick={onRetry}
          className="shrink-0 font-medium underline hover:no-underline focus:outline-none"
        >
          Reload
        </button>
      )}
    </div>
  )
}
