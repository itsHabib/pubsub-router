import { useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { listSubscriptions, deleteSubscription } from '../api/subscriptions'
import { listTopics } from '../api/topics'
import { PageHeader } from '../components/ui/PageHeader'
import { Button } from '../components/ui/Button'
import { Badge } from '../components/ui/Badge'
import { ErrorBanner } from '../components/ui/ErrorBanner'
import { EmptyState } from '../components/ui/EmptyState'
import { SkeletonTable } from '../components/ui/SkeletonRow'
import { ConfirmDialog } from '../components/ui/ConfirmDialog'
import { EnabledToggle } from '../components/subscriptions/EnabledToggle'
import { useToast } from '../context/ToastContext'
import type { Subscription } from '../api/subscriptions'

export default function SubscriptionsListPage(): JSX.Element {
  const [searchParams, setSearchParams] = useSearchParams()
  const topicId = searchParams.get('topic_id') ?? undefined
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { showToast } = useToast()

  const [deleteTarget, setDeleteTarget] = useState<Subscription | null>(null)

  const subscriptionsQuery = useQuery({
    queryKey: ['subscriptions', { topicId }],
    queryFn: () => listSubscriptions(topicId),
  })

  const topicsQuery = useQuery({
    queryKey: ['topics'],
    queryFn: listTopics,
  })

  const deleteMutation = useMutation({
    mutationFn: (id: string) => deleteSubscription(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['subscriptions'] })
      setDeleteTarget(null)
      showToast('Subscription deleted.', 'success')
    },
    onError: () => {
      setDeleteTarget(null)
      showToast('Failed to delete subscription.', 'error')
    },
  })

  const topics = topicsQuery.data ?? []
  const subscriptions = subscriptionsQuery.data ?? []

  function getTopicName(tid: string): string {
    const topic = topics.find((t) => t.id === tid)
    return topic?.name ?? tid
  }

  function handleTopicFilterChange(e: React.ChangeEvent<HTMLSelectElement>) {
    const val = e.target.value
    if (val === '') {
      setSearchParams({})
    } else {
      setSearchParams({ topic_id: val })
    }
  }

  function handleToggled(sub: Subscription) {
    void queryClient.invalidateQueries({ queryKey: ['subscriptions'] })
    showToast(
      sub.enabled ? 'Subscription disabled.' : 'Subscription enabled.',
      'success'
    )
  }

  return (
    <div>
      <PageHeader
        title="Subscriptions"
        action={
          <Button variant="primary" size="md" onClick={() => navigate('/subscriptions/new')}>
            New Subscription
          </Button>
        }
      />

      {/* Topic filter dropdown */}
      <div className="mb-4 flex items-center gap-3">
        <label htmlFor="topic-filter" className="text-sm font-medium text-gray-700">
          Filter by topic:
        </label>
        <select
          id="topic-filter"
          value={topicId ?? ''}
          onChange={handleTopicFilterChange}
          className="rounded-md border border-gray-300 px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
        >
          <option value="">All topics</option>
          {topics.map((t) => (
            <option key={t.id} value={t.id}>
              {t.name}
            </option>
          ))}
        </select>
      </div>

      {subscriptionsQuery.isError && (
        <ErrorBanner
          message="Failed to load subscriptions."
          onRetry={() => void subscriptionsQuery.refetch()}
        />
      )}

      <div className="overflow-hidden rounded-lg border border-gray-200 bg-white shadow-sm">
        <table className="min-w-full divide-y divide-gray-200">
          <thead className="bg-gray-50">
            <tr>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase tracking-wide text-gray-500">
                Name
              </th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase tracking-wide text-gray-500">
                Topic
              </th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase tracking-wide text-gray-500">
                Enabled
              </th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase tracking-wide text-gray-500">
                Target Endpoint
              </th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase tracking-wide text-gray-500">
                Created At
              </th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase tracking-wide text-gray-500">
                Actions
              </th>
            </tr>
          </thead>
          <tbody className="divide-y divide-gray-100">
            {subscriptionsQuery.isLoading && (
              <SkeletonTable rows={4} cols={6} />
            )}
            {!subscriptionsQuery.isLoading && subscriptions.length === 0 && !subscriptionsQuery.isError && (
              <tr>
                <td colSpan={6}>
                  <EmptyState
                    message={
                      topicId !== undefined
                        ? 'No subscriptions for this topic.'
                        : 'No subscriptions yet. Create your first subscription.'
                    }
                    action={
                      topicId === undefined
                        ? { label: 'New Subscription', href: '#/subscriptions/new' }
                        : undefined
                    }
                  />
                </td>
              </tr>
            )}
            {subscriptions.map((sub) => (
              <tr key={sub.id} className="hover:bg-gray-50">
                <td className="px-4 py-3 text-sm font-medium text-gray-900">
                  {sub.name}
                </td>
                <td className="px-4 py-3 text-sm text-gray-600">
                  {getTopicName(sub.topic_id)}
                </td>
                <td className="px-4 py-3">
                  <Badge variant={sub.enabled ? 'green' : 'gray'}>
                    {sub.enabled ? 'Enabled' : 'Disabled'}
                  </Badge>
                </td>
                <td className="px-4 py-3 text-sm text-gray-600 font-mono">
                  {sub.target_endpoint}
                </td>
                <td className="px-4 py-3 text-sm text-gray-500">
                  {new Date(sub.created_at).toLocaleString()}
                </td>
                <td className="px-4 py-3">
                  <div className="flex items-center gap-2">
                    <Link
                      to={`/subscriptions/${sub.id}`}
                      className="text-sm font-medium text-blue-600 hover:text-blue-800 hover:underline"
                    >
                      View/Edit
                    </Link>
                    <EnabledToggle
                      subscriptionId={sub.id}
                      enabled={sub.enabled}
                      onToggled={() => handleToggled(sub)}
                    />
                    <Button
                      variant="danger"
                      size="sm"
                      onClick={() => setDeleteTarget(sub)}
                    >
                      Delete
                    </Button>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <ConfirmDialog
        open={deleteTarget !== null}
        title="Delete Subscription"
        message={
          deleteTarget !== null
            ? `Are you sure you want to delete "${deleteTarget.name}"? This action cannot be undone.`
            : ''
        }
        confirmLabel="Delete"
        cancelLabel="Cancel"
        loading={deleteMutation.isPending}
        onConfirm={() => {
          if (deleteTarget !== null) {
            deleteMutation.mutate(deleteTarget.id)
          }
        }}
        onCancel={() => setDeleteTarget(null)}
      />
    </div>
  )
}
