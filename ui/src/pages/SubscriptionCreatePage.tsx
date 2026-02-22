import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useQuery, useMutation } from '@tanstack/react-query'
import { useForm, Controller } from 'react-hook-form'
import { createSubscription } from '../api/subscriptions'
import { listTopics } from '../api/topics'
import { ApiError } from '../api/client'
import type { CreateSubscriptionRequest } from '../api/subscriptions'
import { PageHeader } from '../components/ui/PageHeader'
import { Button } from '../components/ui/Button'
import { InlineAlert } from '../components/ui/InlineAlert'
import { FilterEditor } from '../components/subscriptions/FilterEditor'
import { useToast } from '../context/ToastContext'

interface CreateFormValues {
  name: string
  topic_id: string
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

type FormLevelError = 'conflict' | 'topic_not_found' | null

export default function SubscriptionCreatePage(): JSX.Element {
  const navigate = useNavigate()
  const { showToast } = useToast()
  const [formError, setFormError] = useState<FormLevelError>(null)

  const topicsQuery = useQuery({
    queryKey: ['topics'],
    queryFn: listTopics,
  })

  const {
    register,
    handleSubmit,
    control,
    setError,
    formState: { errors },
  } = useForm<CreateFormValues>({
    defaultValues: {
      name: '',
      topic_id: '',
      filter: {},
      target_endpoint: '',
      target_method: '',
      retry_max_attempts: 3,
      retry_initial_backoff_ms: 500,
      retry_max_backoff_ms: 5000,
      retry_backoff_multiplier: 2.0,
      dlq_enabled: false,
      enabled: true,
    },
  })

  const createMutation = useMutation({
    mutationFn: (req: CreateSubscriptionRequest) => createSubscription(req),
    onSuccess: (newSub) => {
      showToast('Subscription created.', 'success')
      navigate(`/subscriptions/${newSub.id}`)
    },
    onError: (err: unknown) => {
      if (err instanceof ApiError) {
        if (err.status === 409) {
          setFormError('conflict')
          return
        }
        if (err.status === 404) {
          setFormError('topic_not_found')
          return
        }
        if (err.status === 400) {
          setFormError(null)
          // Set field-level errors from err.details
          const details = err.details
          for (const [field, msg] of Object.entries(details)) {
            setError(field as keyof CreateFormValues, { message: msg })
          }
          return
        }
      }
      showToast('Failed to create subscription.', 'error')
    },
  })

  const topics = topicsQuery.data ?? []

  function onSubmit(values: CreateFormValues) {
    setFormError(null)
    const req: CreateSubscriptionRequest = {
      name: values.name,
      topic_id: values.topic_id,
      target_endpoint: values.target_endpoint,
      target_method: values.target_method,
      retry_max_attempts: values.retry_max_attempts,
      retry_initial_backoff_ms: values.retry_initial_backoff_ms,
      retry_max_backoff_ms: values.retry_max_backoff_ms,
      retry_backoff_multiplier: values.retry_backoff_multiplier,
      dlq_enabled: values.dlq_enabled,
      enabled: values.enabled,
    }
    if (Object.keys(values.filter).length > 0) {
      req.filter = values.filter
    }
    createMutation.mutate(req)
  }

  return (
    <div className="max-w-2xl">
      <PageHeader title="New Subscription" />

      <form
        onSubmit={(e) => { void handleSubmit(onSubmit)(e) }}
        className="space-y-6"
        noValidate
      >
        {formError === 'conflict' && (
          <InlineAlert
            type="error"
            message="A subscription with this name already exists."
          />
        )}
        {formError === 'topic_not_found' && (
          <InlineAlert
            type="error"
            message="Selected topic does not exist."
          />
        )}

        {/* Name */}
        <div>
          <label htmlFor="name" className="block text-sm font-medium text-gray-700 mb-1">
            Name <span className="text-red-500">*</span>
          </label>
          <input
            id="name"
            type="text"
            {...register('name', {
              required: 'Name is required',
              pattern: {
                value: /^[a-z][a-z0-9-]{2,127}$/,
                message:
                  'Name must start with a lowercase letter, be 3–128 characters, and contain only lowercase letters, digits, and hyphens',
              },
            })}
            className={`w-full rounded-md border px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500 ${
              errors.name ? 'border-red-400' : 'border-gray-300'
            }`}
            placeholder="my-subscription"
          />
          {errors.name && (
            <p className="mt-1 text-xs text-red-600">{errors.name.message}</p>
          )}
        </div>

        {/* Topic */}
        <div>
          <label htmlFor="topic_id" className="block text-sm font-medium text-gray-700 mb-1">
            Topic <span className="text-red-500">*</span>
          </label>
          <select
            id="topic_id"
            {...register('topic_id', { required: 'Topic is required' })}
            className={`w-full rounded-md border px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500 ${
              errors.topic_id ? 'border-red-400' : 'border-gray-300'
            }`}
          >
            <option value="">Select a topic...</option>
            {topics.map((t) => (
              <option key={t.id} value={t.id}>
                {t.name}
              </option>
            ))}
          </select>
          {errors.topic_id && (
            <p className="mt-1 text-xs text-red-600">{errors.topic_id.message}</p>
          )}
        </div>

        {/* Filter */}
        <div>
          <label className="block text-sm font-medium text-gray-700 mb-1">
            Filter
          </label>
          <Controller
            name="filter"
            control={control}
            render={({ field }) => (
              <FilterEditor value={field.value} onChange={field.onChange} />
            )}
          />
        </div>

        {/* Target Endpoint */}
        <div>
          <label htmlFor="target_endpoint" className="block text-sm font-medium text-gray-700 mb-1">
            Target Endpoint <span className="text-red-500">*</span>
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
            placeholder="grpc://host:port"
          />
          {errors.target_endpoint && (
            <p className="mt-1 text-xs text-red-600">{errors.target_endpoint.message}</p>
          )}
        </div>

        {/* Target Method */}
        <div>
          <label htmlFor="target_method" className="block text-sm font-medium text-gray-700 mb-1">
            Target Method <span className="text-red-500">*</span>
          </label>
          <input
            id="target_method"
            type="text"
            {...register('target_method', { required: 'Target method is required' })}
            className={`w-full rounded-md border px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500 ${
              errors.target_method ? 'border-red-400' : 'border-gray-300'
            }`}
            placeholder="pkg.Service/Method"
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

        {/* Form actions */}
        <div className="flex items-center justify-between pt-2">
          <Link
            to="/subscriptions"
            className="text-sm font-medium text-gray-600 hover:text-gray-900 hover:underline"
          >
            Cancel
          </Link>
          <Button
            type="submit"
            variant="primary"
            size="md"
            loading={createMutation.isPending}
          >
            Create Subscription
          </Button>
        </div>
      </form>
    </div>
  )
}
