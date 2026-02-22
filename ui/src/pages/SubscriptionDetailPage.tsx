import { useState, useEffect } from 'react'
import { useParams, useNavigate } from 'react-router-dom'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useForm, Controller } from 'react-hook-form'
import { getSubscription, updateSubscription, deleteSubscription } from '../api/subscriptions'
import { listTopics } from '../api/topics'
import { ApiError } from '../api/client'
import type { Subscription, UpdateSubscriptionRequest } from '../api/subscriptions'
import { PageHeader } from '../components/ui/PageHeader'
import { Button } from '../components/ui/Button'
import { ErrorBanner } from '../components/ui/ErrorBanner'
import { NotFoundState } from '../components/ui/NotFoundState'
import { ConfirmDialog } from '../components/ui/ConfirmDialog'
import { FilterEditor } from '../components/subscriptions/FilterEditor'
import { useToast } from '../context/ToastContext'

interface EditFormValues {
  filter: Record<string, string>
  target_endpoint: string
  target_method: string
  retry_max_attempts: number
  retry_initial_backoff_ms: number
  retry_max_backoff_ms: number
  retry_backoff_multiplier: number
  dlq_enabled: boolean
  enabled: boolean
}

function toFormValues(sub: Subscription): EditFormValues {
  return {
    filter: sub.filter,
    target_endpoint: sub.target_endpoint,
    target_method: sub.target_method,
    retry_max_attempts: sub.retry_max_attempts,
    retry_initial_backoff_ms: sub.retry_initial_backoff_ms,
    retry_max_backoff_ms: sub.retry_max_backoff_ms,
    retry_backoff_multiplier: sub.retry_backoff_multiplier,
    dlq_enabled: sub.dlq_enabled,
    enabled: sub.enabled,
  }
}

function buildPatch(
  original: Subscription,
  current: EditFormValues
): UpdateSubscriptionRequest {
  const patch: UpdateSubscriptionRequest = {}
  if (JSON.stringify(current.filter) !== JSON.stringify(original.filter)) {
    patch.filter = current.filter
  }
  if (current.target_endpoint !== original.target_endpoint) {
    patch.target_endpoint = current.target_endpoint
  }
  if (current.target_method !== original.target_method) {
    patch.target_method = current.target_method
  }
  if (current.retry_max_attempts !== original.retry_max_attempts) {
    patch.retry_max_attempts = current.retry_max_attempts
  }
  if (current.retry_initial_backoff_ms !== original.retry_initial_backoff_ms) {
    patch.retry_initial_backoff_ms = current.retry_initial_backoff_ms
  }
  if (current.retry_max_backoff_ms !== original.retry_max_backoff_ms) {
    patch.retry_max_backoff_ms = current.retry_max_backoff_ms
  }
  if (current.retry_backoff_multiplier !== original.retry_backoff_multiplier) {
    patch.retry_backoff_multiplier = current.retry_backoff_multiplier
  }
  if (current.dlq_enabled !== original.dlq_enabled) {
    patch.dlq_enabled = current.dlq_enabled
  }
  if (current.enabled !== original.enabled) {
    patch.enabled = current.enabled
  }
  return patch
}

export default function SubscriptionDetailPage(): JSX.Element {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { showToast } = useToast()
  const [deleteOpen, setDeleteOpen] = useState(false)

  const subQuery = useQuery({
    queryKey: ['subscriptions', id],
    queryFn: () => getSubscription(id!),
    retry: (count, err) => {
      if (err instanceof ApiError && err.status === 404) return false
      return count < 1
    },
  })

  const topicsQuery = useQuery({
    queryKey: ['topics'],
    queryFn: listTopics,
  })

  const {
    register,
    handleSubmit,
    reset,
    control,
    formState: { errors },
  } = useForm<EditFormValues>()

  useEffect(() => {
    if (subQuery.data) {
      reset(toFormValues(subQuery.data))
    }
  }, [subQuery.data, reset])

  const updateMutation = useMutation({
    mutationFn: (patch: UpdateSubscriptionRequest) => updateSubscription(id!, patch),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['subscriptions', id] })
      void queryClient.invalidateQueries({ queryKey: ['subscriptions'] })
      showToast('Subscription updated.', 'success')
    },
    onError: () => {
      showToast('Failed to update subscription.', 'error')
    },
  })

  const deleteMutation = useMutation({
    mutationFn: () => deleteSubscription(id!),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['subscriptions'] })
      showToast('Subscription deleted.', 'success')
      navigate('/subscriptions')
    },
    onError: () => {
      setDeleteOpen(false)
      showToast('Failed to delete subscription.', 'error')
    },
  })

  // 404 handling
  if (
    subQuery.isError &&
    subQuery.error instanceof ApiError &&
    subQuery.error.status === 404
  ) {
    return (
      <NotFoundState
        message="Subscription not found."
        backLabel="Back to Subscriptions"
        backHref="#/subscriptions"
      />
    )
  }

  if (subQuery.isError) {
    return (
      <ErrorBanner
        message="Failed to load subscription."
        onRetry={() => void subQuery.refetch()}
      />
    )
  }

  const sub = subQuery.data
  const topics = topicsQuery.data ?? []

  function getTopicName(tid: string): string {
    const topic = topics.find((t) => t.id === tid)
    return topic?.name ?? tid
  }

  function onSubmit(values: EditFormValues) {
    if (!sub) return
    const patch = buildPatch(sub, values)
    if (Object.keys(patch).length === 0) {
      showToast('No changes to save.', 'info')
      return
    }
    updateMutation.mutate(patch)
  }

  return (
    <div className="max-w-3xl">
      <PageHeader
        title={sub ? sub.name : 'Subscription Detail'}
        action={
          <Button
            variant="danger"
            size="md"
            onClick={() => setDeleteOpen(true)}
          >
            Delete
          </Button>
        }
      />

      {/* Read-only metadata */}
      {sub && (
        <div className="mb-8 rounded-lg border border-gray-200 bg-gray-50 p-4">
          <dl className="grid grid-cols-2 gap-x-6 gap-y-3 text-sm">
            <div>
              <dt className="font-medium text-gray-500">ID</dt>
              <dd className="mt-0.5 font-mono text-gray-900">{sub.id}</dd>
            </div>
            <div>
              <dt className="font-medium text-gray-500">Name</dt>
              <dd className="mt-0.5 text-gray-900">{sub.name}</dd>
            </div>
            <div>
              <dt className="font-medium text-gray-500">Topic</dt>
              <dd className="mt-0.5 text-gray-900">{getTopicName(sub.topic_id)}</dd>
            </div>
            <div>
              <dt className="font-medium text-gray-500">Topic ID</dt>
              <dd className="mt-0.5 font-mono text-gray-900">{sub.topic_id}</dd>
            </div>
            <div>
              <dt className="font-medium text-gray-500">Created At</dt>
              <dd className="mt-0.5 text-gray-900">{new Date(sub.created_at).toLocaleString()}</dd>
            </div>
            <div>
              <dt className="font-medium text-gray-500">Updated At</dt>
              <dd className="mt-0.5 text-gray-900">{new Date(sub.updated_at).toLocaleString()}</dd>
            </div>
          </dl>
        </div>
      )}

      {/* Edit form */}
      {sub && (
        <form
          key={sub.id}
          onSubmit={(e) => { void handleSubmit(onSubmit)(e) }}
          className="space-y-6"
          noValidate
        >
          <h2 className="text-lg font-semibold text-gray-900">Edit Subscription</h2>

          {/* Filter */}
          <div>
            <label className="block text-sm font-medium text-gray-700 mb-1">
              Filter
            </label>
            <Controller
              name="filter"
              control={control}
              render={({ field }) => (
                <FilterEditor value={field.value ?? {}} onChange={field.onChange} />
              )}
            />
          </div>

          {/* Target Endpoint */}
          <div>
            <label htmlFor="target_endpoint" className="block text-sm font-medium text-gray-700 mb-1">
              Target Endpoint
            </label>
            <input
              id="target_endpoint"
              type="text"
              {...register('target_endpoint', {
                required: 'Target endpoint is required',
                pattern: {
                  value: /^grpcs?:\/\//,
                  message: 'Target endpoint must start with grpc:// or grpcs://',
                },
              })}
              className={`w-full rounded-md border px-3 py-2 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-500 ${
                errors.target_endpoint ? 'border-red-400' : 'border-gray-300'
              }`}
            />
            {errors.target_endpoint && (
              <p className="mt-1 text-xs text-red-600">{errors.target_endpoint.message}</p>
            )}
          </div>

          {/* Target Method */}
          <div>
            <label htmlFor="target_method" className="block text-sm font-medium text-gray-700 mb-1">
              Target Method
            </label>
            <input
              id="target_method"
              type="text"
              {...register('target_method', {
                required: 'Target method is required',
              })}
              className={`w-full rounded-md border px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500 ${
                errors.target_method ? 'border-red-400' : 'border-gray-300'
              }`}
            />
            {errors.target_method && (
              <p className="mt-1 text-xs text-red-600">{errors.target_method.message}</p>
            )}
          </div>

          {/* Retry fields */}
          <div className="grid grid-cols-2 gap-4">
            <div>
              <label htmlFor="retry_max_attempts" className="block text-sm font-medium text-gray-700 mb-1">
                Retry Max Attempts
              </label>
              <input
                id="retry_max_attempts"
                type="number"
                {...register('retry_max_attempts', {
                  valueAsNumber: true,
                  required: 'Required',
                  min: { value: 1, message: 'Must be at least 1' },
                  max: { value: 20, message: 'Must be at most 20' },
                })}
                className={`w-full rounded-md border px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500 ${
                  errors.retry_max_attempts ? 'border-red-400' : 'border-gray-300'
                }`}
              />
              {errors.retry_max_attempts && (
                <p className="mt-1 text-xs text-red-600">{errors.retry_max_attempts.message}</p>
              )}
            </div>

            <div>
              <label htmlFor="retry_initial_backoff_ms" className="block text-sm font-medium text-gray-700 mb-1">
                Initial Backoff (ms)
              </label>
              <input
                id="retry_initial_backoff_ms"
                type="number"
                {...register('retry_initial_backoff_ms', {
                  valueAsNumber: true,
                  required: 'Required',
                  min: { value: 100, message: 'Must be at least 100' },
                  max: { value: 60000, message: 'Must be at most 60000' },
                })}
                className={`w-full rounded-md border px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500 ${
                  errors.retry_initial_backoff_ms ? 'border-red-400' : 'border-gray-300'
                }`}
              />
              {errors.retry_initial_backoff_ms && (
                <p className="mt-1 text-xs text-red-600">{errors.retry_initial_backoff_ms.message}</p>
              )}
            </div>

            <div>
              <label htmlFor="retry_max_backoff_ms" className="block text-sm font-medium text-gray-700 mb-1">
                Max Backoff (ms)
              </label>
              <input
                id="retry_max_backoff_ms"
                type="number"
                {...register('retry_max_backoff_ms', {
                  valueAsNumber: true,
                  required: 'Required',
                  min: { value: 100, message: 'Must be at least 100' },
                  max: { value: 300000, message: 'Must be at most 300000' },
                })}
                className={`w-full rounded-md border px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500 ${
                  errors.retry_max_backoff_ms ? 'border-red-400' : 'border-gray-300'
                }`}
              />
              {errors.retry_max_backoff_ms && (
                <p className="mt-1 text-xs text-red-600">{errors.retry_max_backoff_ms.message}</p>
              )}
            </div>

            <div>
              <label htmlFor="retry_backoff_multiplier" className="block text-sm font-medium text-gray-700 mb-1">
                Backoff Multiplier
              </label>
              <input
                id="retry_backoff_multiplier"
                type="number"
                step="0.1"
                {...register('retry_backoff_multiplier', {
                  valueAsNumber: true,
                  required: 'Required',
                  min: { value: 1.0, message: 'Must be at least 1.0' },
                  max: { value: 10.0, message: 'Must be at most 10.0' },
                })}
                className={`w-full rounded-md border px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500 ${
                  errors.retry_backoff_multiplier ? 'border-red-400' : 'border-gray-300'
                }`}
              />
              {errors.retry_backoff_multiplier && (
                <p className="mt-1 text-xs text-red-600">{errors.retry_backoff_multiplier.message}</p>
              )}
            </div>
          </div>

          {/* Checkboxes */}
          <div className="flex items-center gap-6">
            <label className="flex items-center gap-2 text-sm text-gray-700 cursor-pointer">
              <input
                type="checkbox"
                {...register('dlq_enabled')}
                className="h-4 w-4 rounded border-gray-300 text-blue-600 focus:ring-blue-500"
              />
              DLQ Enabled
            </label>
            <label className="flex items-center gap-2 text-sm text-gray-700 cursor-pointer">
              <input
                type="checkbox"
                {...register('enabled')}
                className="h-4 w-4 rounded border-gray-300 text-blue-600 focus:ring-blue-500"
              />
              Enabled
            </label>
          </div>

          <div className="flex justify-end">
            <Button
              type="submit"
              variant="primary"
              size="md"
              loading={updateMutation.isPending}
            >
              Save Changes
            </Button>
          </div>
        </form>
      )}

      <ConfirmDialog
        open={deleteOpen}
        title="Delete Subscription"
        message={
          sub
            ? `Are you sure you want to delete "${sub.name}"? This action cannot be undone.`
            : ''
        }
        confirmLabel="Delete"
        cancelLabel="Cancel"
        loading={deleteMutation.isPending}
        onConfirm={() => deleteMutation.mutate()}
        onCancel={() => setDeleteOpen(false)}
      />
    </div>
  )
}
