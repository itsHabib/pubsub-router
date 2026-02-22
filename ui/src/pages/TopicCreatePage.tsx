import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useForm } from 'react-hook-form'
import { PageHeader } from '../components/ui/PageHeader'
import { Button } from '../components/ui/Button'
import { InlineAlert } from '../components/ui/InlineAlert'
import { createTopic } from '../api/topics'
import { ApiError } from '../api/client'
import { useToast } from '../context/ToastContext'

interface TopicCreateFormValues {
  name: string
  partitions: string
  retention_hours: string
}

export default function TopicCreatePage(): JSX.Element {
  const navigate = useNavigate()
  const { showToast } = useToast()
  const [conflictError, setConflictError] = useState(false)

  const {
    register,
    handleSubmit,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<TopicCreateFormValues>()

  async function onSubmit(data: TopicCreateFormValues): Promise<void> {
    setConflictError(false)

    const partitions =
      data.partitions.trim() !== '' ? parseInt(data.partitions, 10) : undefined
    const retention_hours =
      data.retention_hours.trim() !== ''
        ? parseInt(data.retention_hours, 10)
        : undefined

    try {
      const newTopic = await createTopic({
        name: data.name.trim(),
        partitions,
        retention_hours,
      })
      showToast(`Topic "${newTopic.name}" created successfully.`, 'success')
      void navigate(`/topics/${newTopic.id}`)
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 409) {
          setConflictError(true)
          return
        }
        if (err.status === 400) {
          const details = err.details
          const fieldNames: Array<keyof TopicCreateFormValues> = [
            'name',
            'partitions',
            'retention_hours',
          ]
          for (const field of fieldNames) {
            if (details[field] !== undefined) {
              setError(field, { message: details[field] })
            }
          }
          return
        }
      }
      const message =
        err instanceof Error ? err.message : 'An unexpected error occurred.'
      setError('name', { message })
    }
  }

  return (
    <div>
      <PageHeader title="Create Topic" />

      <div className="mx-auto max-w-lg">
        {conflictError && (
          <div className="mb-6">
            <InlineAlert
              type="error"
              message="A topic with this name already exists."
            />
          </div>
        )}

        <form
          onSubmit={(e) => void handleSubmit(onSubmit)(e)}
          noValidate
          className="space-y-6 rounded-lg border border-gray-200 bg-white p-6"
        >
          {/* Name */}
          <div>
            <label
              htmlFor="name"
              className="block text-sm font-medium text-gray-700"
            >
              Name <span className="text-red-500">*</span>
            </label>
            <input
              id="name"
              type="text"
              autoComplete="off"
              placeholder="e.g. my-topic-name"
              className={[
                'mt-1 block w-full rounded-md border px-3 py-2 text-sm shadow-sm',
                'focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-blue-500',
                errors.name !== undefined
                  ? 'border-red-400 bg-red-50'
                  : 'border-gray-300 bg-white',
              ].join(' ')}
              {...register('name', {
                required: 'Name is required.',
                pattern: {
                  value: /^[a-z][a-z0-9-]{2,127}$/,
                  message:
                    'Topic name must start with a lowercase letter, be 3–128 characters long, and contain only lowercase letters, digits, and hyphens.',
                },
              })}
            />
            {errors.name !== undefined && (
              <p className="mt-1 text-xs text-red-600" role="alert">
                {errors.name.message}
              </p>
            )}
            <p className="mt-1 text-xs text-gray-500">
              3–128 characters. Lowercase letters, digits, and hyphens only.
              Must start with a letter.
            </p>
          </div>

          {/* Partitions */}
          <div>
            <label
              htmlFor="partitions"
              className="block text-sm font-medium text-gray-700"
            >
              Partitions{' '}
              <span className="text-gray-400 font-normal">(optional)</span>
            </label>
            <input
              id="partitions"
              type="number"
              min={1}
              step={1}
              placeholder="e.g. 4"
              className={[
                'mt-1 block w-full rounded-md border px-3 py-2 text-sm shadow-sm',
                'focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-blue-500',
                errors.partitions !== undefined
                  ? 'border-red-400 bg-red-50'
                  : 'border-gray-300 bg-white',
              ].join(' ')}
              {...register('partitions', {
                validate: (value) => {
                  if (value.trim() === '') return true
                  const n = parseInt(value, 10)
                  if (isNaN(n)) return 'Partitions must be a number.'
                  if (!Number.isInteger(n)) return 'Partitions must be an integer.'
                  if (n < 1) return 'Partitions must be at least 1.'
                  return true
                },
              })}
            />
            {errors.partitions !== undefined && (
              <p className="mt-1 text-xs text-red-600" role="alert">
                {errors.partitions.message}
              </p>
            )}
          </div>

          {/* Retention Hours */}
          <div>
            <label
              htmlFor="retention_hours"
              className="block text-sm font-medium text-gray-700"
            >
              Retention Hours{' '}
              <span className="text-gray-400 font-normal">(optional)</span>
            </label>
            <input
              id="retention_hours"
              type="number"
              min={1}
              step={1}
              placeholder="e.g. 24"
              className={[
                'mt-1 block w-full rounded-md border px-3 py-2 text-sm shadow-sm',
                'focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-blue-500',
                errors.retention_hours !== undefined
                  ? 'border-red-400 bg-red-50'
                  : 'border-gray-300 bg-white',
              ].join(' ')}
              {...register('retention_hours', {
                validate: (value) => {
                  if (value.trim() === '') return true
                  const n = parseInt(value, 10)
                  if (isNaN(n)) return 'Retention hours must be a number.'
                  if (!Number.isInteger(n)) return 'Retention hours must be an integer.'
                  if (n < 1) return 'Retention hours must be at least 1.'
                  return true
                },
              })}
            />
            {errors.retention_hours !== undefined && (
              <p className="mt-1 text-xs text-red-600" role="alert">
                {errors.retention_hours.message}
              </p>
            )}
          </div>

          {/* Actions */}
          <div className="flex items-center justify-end gap-3 pt-2">
            <Link to="/topics">
              <Button variant="secondary" size="md" type="button">
                Cancel
              </Button>
            </Link>
            <Button
              variant="primary"
              size="md"
              type="submit"
              loading={isSubmitting}
              disabled={isSubmitting}
            >
              Create Topic
            </Button>
          </div>
        </form>
      </div>
    </div>
  )
}
