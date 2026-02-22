import { useQuery } from '@tanstack/react-query'
import { getHealth } from '../api/health'
import { ApiError } from '../api/client'

type DotColor = 'green' | 'red' | 'yellow'

function StatusDot({ color }: { color: DotColor }): JSX.Element {
  const COLOR_STYLES: Record<DotColor, string> = {
    green: 'bg-green-500',
    red: 'bg-red-500',
    yellow: 'bg-yellow-400',
  }

  const LABEL: Record<DotColor, string> = {
    green: 'Healthy',
    red: 'Unhealthy',
    yellow: 'Unknown',
  }

  return (
    <span className="flex items-center gap-1.5 text-sm text-gray-300">
      <span
        className={`inline-block h-2.5 w-2.5 rounded-full ${COLOR_STYLES[color]}`}
        aria-label={`Health status: ${LABEL[color]}`}
      />
      <span className="hidden sm:inline">{LABEL[color]}</span>
    </span>
  )
}

export function GlobalHealthBadge(): JSX.Element {
  const { data, error, isError } = useQuery({
    queryKey: ['health'],
    queryFn: getHealth,
    refetchInterval: 10_000,
    retry: false,
  })

  if (isError) {
    const isNetworkError =
      error instanceof ApiError && error.status === 0
    return <StatusDot color={isNetworkError ? 'yellow' : 'red'} />
  }

  if (data === undefined) {
    return <StatusDot color="yellow" />
  }

  return <StatusDot color={data.status === 'ok' ? 'green' : 'red'} />
}
