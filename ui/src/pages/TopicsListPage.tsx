import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { PageHeader } from '../components/ui/PageHeader'
import { Button } from '../components/ui/Button'
import { SkeletonTable } from '../components/ui/SkeletonRow'
import { ErrorBanner } from '../components/ui/ErrorBanner'
import { EmptyState } from '../components/ui/EmptyState'
import { InlineAlert } from '../components/ui/InlineAlert'
import { DeleteTopicButton } from '../components/topics/DeleteTopicButton'
import { listTopics } from '../api/topics'
import { useToast } from '../context/ToastContext'

export default function TopicsListPage(): JSX.Element {
  const queryClient = useQueryClient()
  const { showToast } = useToast()
  const [conflictTopicId, setConflictTopicId] = useState<string | null>(null)

  const { data: topics, isLoading, isError, error, refetch } = useQuery({
    queryKey: ['topics'],
    queryFn: listTopics,
    staleTime: 30_000,
  })

  const errorMessage =
    error instanceof Error ? error.message : 'Failed to load topics.'

  function handleDeleteSuccess(topicName: string): void {
    void queryClient.invalidateQueries({ queryKey: ['topics'] })
    showToast(`Topic "${topicName}" deleted successfully.`, 'success')
    setConflictTopicId(null)
  }

  function handleDeleteConflict(topicId: string): void {
    setConflictTopicId(topicId)
  }

  return (
    <div>
      <PageHeader
        title="Topics"
        action={
          <Link to="/topics/new">
            <Button variant="primary" size="md">
              New Topic
            </Button>
          </Link>
        }
      />

      {conflictTopicId !== null && (
        <div className="mb-4">
          <InlineAlert
            type="warning"
            message="This topic has active subscriptions. Delete subscriptions first."
            action={{
              label: 'View Subscriptions',
              href: `#/subscriptions?topic_id=${conflictTopicId}`,
            }}
          />
        </div>
      )}

      {isLoading && (
        <div className="overflow-hidden rounded-lg border border-gray-200 bg-white">
          <table className="min-w-full divide-y divide-gray-200">
            <thead className="bg-gray-50">
              <tr>
                {['Name', 'Partitions', 'Retention (hours)', 'Created At', 'Actions'].map(
                  (col) => (
                    <th
                      key={col}
                      className="px-4 py-3 text-left text-xs font-medium uppercase tracking-wide text-gray-500"
                    >
                      {col}
                    </th>
                  )
                )}
              </tr>
            </thead>
            <tbody className="divide-y divide-gray-100 bg-white">
              <SkeletonTable rows={4} cols={5} />
            </tbody>
          </table>
        </div>
      )}

      {isError && (
        <ErrorBanner message={errorMessage} onRetry={() => void refetch()} />
      )}

      {!isLoading && !isError && topics !== undefined && topics.length === 0 && (
        <EmptyState
          message="No topics yet. Create your first topic."
          action={{ label: 'Create Topic', href: '#/topics/new' }}
        />
      )}

      {!isLoading && !isError && topics !== undefined && topics.length > 0 && (
        <div className="overflow-hidden rounded-lg border border-gray-200 bg-white">
          <table className="min-w-full divide-y divide-gray-200">
            <thead className="bg-gray-50">
              <tr>
                {['Name', 'Partitions', 'Retention (hours)', 'Created At', 'Actions'].map(
                  (col) => (
                    <th
                      key={col}
                      className="px-4 py-3 text-left text-xs font-medium uppercase tracking-wide text-gray-500"
                    >
                      {col}
                    </th>
                  )
                )}
              </tr>
            </thead>
            <tbody className="divide-y divide-gray-100 bg-white">
              {topics.map((t) => (
                <tr key={t.id} className="hover:bg-gray-50">
                  <td className="px-4 py-3 text-sm font-medium text-gray-900">
                    {t.name}
                  </td>
                  <td className="px-4 py-3 text-sm text-gray-600">
                    {t.partitions}
                  </td>
                  <td className="px-4 py-3 text-sm text-gray-600">
                    {t.retention_hours}
                  </td>
                  <td className="px-4 py-3 text-sm text-gray-600">
                    {new Date(t.created_at).toLocaleString()}
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex items-center gap-2">
                      <Link
                        to={`/topics/${t.id}`}
                        className="text-sm font-medium text-blue-600 hover:text-blue-800 hover:underline"
                      >
                        View
                      </Link>
                      <DeleteTopicButton
                        topicId={t.id}
                        topicName={t.name}
                        onSuccess={() => handleDeleteSuccess(t.name)}
                        onConflict={() => handleDeleteConflict(t.id)}
                      />
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
