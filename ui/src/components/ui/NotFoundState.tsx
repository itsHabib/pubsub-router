interface NotFoundStateProps {
  message: string
  backLabel: string
  backHref: string
}

export function NotFoundState({ message, backLabel, backHref }: NotFoundStateProps): JSX.Element {
  return (
    <div className="flex flex-col items-center justify-center py-20 text-center">
      <p className="text-4xl font-bold text-gray-300">404</p>
      <p className="mt-3 text-lg text-gray-600">{message}</p>
      <a
        href={backHref}
        className="mt-6 inline-flex items-center text-sm font-medium text-blue-600 hover:text-blue-800 hover:underline"
      >
        &larr; {backLabel}
      </a>
    </div>
  )
}
