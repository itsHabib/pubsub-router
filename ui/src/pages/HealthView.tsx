import { useQuery } from '@tanstack/react-query'
import { getHealth, getConfigVersion } from '../api/health'
import { Badge } from '../components/ui/Badge'
import { PageHeader } from '../components/ui/PageHeader'
import { Spinner } from '../components/ui/Spinner'

const grafanaUrl = import.meta.env.VITE_GRAFANA_URL ?? 'http://localhost:3000'
const prometheusUrl = import.meta.env.VITE_PROMETHEUS_URL ?? 'http://localhost:9090'

export default function HealthView(): JSX.Element {
  const healthQuery = useQuery({
    queryKey: ['healthz'],
    queryFn: getHealth,
    refetchInterval: 10_000,
    refetchIntervalInBackground: false,
    retry: false,
    staleTime: 0,
  })

  const configQuery = useQuery({
    queryKey: ['config-version'],
    queryFn: getConfigVersion,
    refetchInterval: 10_000,
    refetchIntervalInBackground: false,
    staleTime: 0,
  })

  const lastChecked = new Date().toLocaleTimeString()

  function renderHealthStatus(): JSX.Element {
    if (healthQuery.isLoading) {
      return (
        <div className="flex items-center gap-3">
          <Spinner size="sm" />
          <span className="text-sm text-gray-500">Checking...</span>
        </div>
      )
    }

    if (healthQuery.isError) {
      return (
        <div className="flex flex-col gap-2">
          <div>
            <Badge variant="red">Service Degraded</Badge>
          </div>
          <p className="text-xs text-gray-400">Last checked: {lastChecked}</p>
        </div>
      )
    }

    if (healthQuery.data?.status === 'ok') {
      return (
        <div className="flex flex-col gap-2">
          <div>
            <Badge variant="green">OK</Badge>
          </div>
          <p className="text-xs text-gray-400">Last checked: {lastChecked}</p>
        </div>
      )
    }

    return (
      <div className="flex flex-col gap-2">
        <div>
          <Badge variant="red">Degraded</Badge>
        </div>
        <p className="text-xs text-gray-400">Last checked: {lastChecked}</p>
      </div>
    )
  }

  function renderConfigVersion(): JSX.Element {
    if (configQuery.isLoading) {
      return (
        <div className="flex items-center gap-3">
          <Spinner size="sm" />
          <span className="text-sm text-gray-500">Loading...</span>
        </div>
      )
    }

    if (configQuery.data === undefined) {
      return <p className="text-sm text-gray-400">Unavailable</p>
    }

    return (
      <div className="flex flex-col gap-1">
        <p className="text-3xl font-bold text-gray-900">{configQuery.data.config_version}</p>
        <p className="text-xs text-gray-400">
          Updated: {new Date(configQuery.data.updated_at).toLocaleString()}
        </p>
      </div>
    )
  }

  return (
    <div>
      <PageHeader title="System Health" />

      <div className="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3">
        {/* Health Status Card */}
        <div className="rounded-lg border border-gray-200 bg-white p-6 shadow-sm">
          <h2 className="mb-4 text-sm font-medium uppercase tracking-wide text-gray-500">
            Health Status
          </h2>
          {renderHealthStatus()}
        </div>

        {/* Config Version Card */}
        <div className="rounded-lg border border-gray-200 bg-white p-6 shadow-sm">
          <h2 className="mb-4 text-sm font-medium uppercase tracking-wide text-gray-500">
            Config Version
          </h2>
          {renderConfigVersion()}
        </div>

        {/* External Links Card */}
        <div className="rounded-lg border border-gray-200 bg-white p-6 shadow-sm">
          <h2 className="mb-4 text-sm font-medium uppercase tracking-wide text-gray-500">
            External Links
          </h2>
          <div className="flex flex-col gap-3">
            <a
              href={grafanaUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-2 text-sm font-medium text-blue-600 hover:text-blue-800 hover:underline"
            >
              Grafana Dashboard
            </a>
            <a
              href={prometheusUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-2 text-sm font-medium text-blue-600 hover:text-blue-800 hover:underline"
            >
              Prometheus Metrics
            </a>
          </div>
        </div>
      </div>
    </div>
  )
}
