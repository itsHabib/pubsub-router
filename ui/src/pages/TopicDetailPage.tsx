import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { PageHeader } from '../components/ui/PageHeader'
import { Button } from '../components/ui/Button'
import { SkeletonTable } from '../components/ui/SkeletonRow'
import { ErrorBanner } from '../components/ui/ErrorBanner'
import { NotFoundState } from '../components/ui/NotFoundState'
import { InlineAlert } from '../components/ui/InlineAlert'
import { ConfirmDialog } from '../components/ui/ConfirmDialog'
import { getTopic, deleteTopic } from '../api/topics'
import { ApiError } from '../api/client'
import { useToast } from '../context/ToastContext'
import { useMutation } from '@tanstack/react-query'

export default function TopicDetailPage(): JSX.Element {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { showToast } = useToast()
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [conflict, setConflict] = useState(false)

  const { data: topic, isLoading, isError, error, refetch } = useQuery({
    queryKey: ['topics', id],
    queryFn: () => getTopic(id ?? ''),
    staleTime: 60_000,
    enabled: id !== undefined,
  })

  const deleteMutation = useMutation({
    mutationFn: () => deleteTopic(id ?? ''),
    onSuccess: () => {
      setDeleteOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['topics'] })
      showToast(`Topic "${topic?.name ?? id}" deleted successfully.`, 'success')
      void navigate('/topics')
    },
    onError: (err: unknown) => {
      setDeleteOpen(false)
      if (err instanceof ApiError && err.status === 409) {
        setConflict(true)
      }
    },
  })

  const is404 =
    isError && error instanceof ApiError && error.status === 404

  const errorMessage =
    error instanceof Error ? error.message : 'Failed to load topic.'

  return (
    <div>
      <PageHeader
        title="Topic Detail"
        action={
          <Link to="/topics">
            <Button variant="secondary" size="md">
              Back to Topics
            </Button>
          </Link>
        }
      />

      {isLoading && (
        <div className="overflow-hidden rounded-lg border border-gray-200 bg-white">
          <table className="min-w-full">
            <tbody>
              <SkeletonTable rows={5} cols={2} />
            </tbody>
          </table>
        </div>
      )}

      {is404 && (
        <NotFoundState
          message="Topic not found"
          backLabel="Back to Topics"
          backHref="#/topics"
        />
      )}

      {isError && !is404 && (
        <ErrorBanner message={errorMessage} onRetry={() => void refetch()} />
      )}

      {conflict && (
        <div className="mb-4">
          <InlineAlert
            type="warning"
            message="Cannot delete this topic — it has active subscriptions. Go to Subscriptions and delete them first."
            action={{
              label: 'View Subscriptions',
              href: `#/subscriptions?topic_id=${id ?? ''}`,
            }}
          />
        </div>
      )}

      {!isLoading && !isError && topic !== undefined && (
        <>
          <div className="overflow-hidden rounded-lg border border-gray-200 bg-white">
            <dl className="divide-y divide-gray-100">
              <div className="grid grid-cols-3 gap-4 px-6 py-4">
                <dt className="text-sm font-medium text-gray-500">ID</dt>
                <dd className="col-span-2 text-sm text-gray-900 font-mono break-all">
                  {topic.id}
                </dd>
              </div>
              <div className="grid grid-cols-3 gap-4 px-6 py-4">
                <dt className="text-sm font-medium text-gray-500">Name</dt>
                <dd className="col-span-2 text-sm text-gray-900">{topic.name}</dd>
              </div>
              <div className="grid grid-cols-3 gap-4 px-6 py-4">
                <dt className="text-sm font-medium text-gray-500">Partitions</dt>
                <dd className="col-span-2 text-sm text-gray-900">{topic.partitions}</dd>
              </div>
              <div className="grid grid-cols-3 gap-4 px-6 py-4">
                <dt className="text-sm font-medium text-gray-500">Retention (hours)</dt>
                <dd className="col-span-2 text-sm text-gray-900">{topic.retention_hours}</dd>
              </div>
              <div className="grid grid-cols-3 gap-4 px-6 py-4">
                <dt className="text-sm font-medium text-gray-500">Created At</dt>
                <dd className="col-span-2 text-sm text-gray-900">
                  {new Date(topic.created_at).toLocaleString()}
                </dd>
              </div>
            </dl>
          </div>

          <div className="mt-6 flex items-center gap-3">
            <Link to={`/subscriptions?topic_id=${topic.id}`}>
              <Button variant="secondary" size="md">
                View Subscriptions
              </Button>
            </Link>
            <Button
              variant="danger"
              size="md"
              onClick={() => {
                setConflict(false)
                setDeleteOpen(true)
              }}
            >
              Delete Topic
            </Button>
          </div>
        </>
      )}

      <ConfirmDialog
        open={deleteOpen}
        title="Delete Topic"
        message={`Are you sure you want to delete the topic "${topic?.name ?? ''}"? This action cannot be undone.`}
        confirmLabel="Delete"
        cancelLabel="Cancel"
        loading={deleteMutation.isPending}
        onConfirm={() => deleteMutation.mutate()}
        onCancel={() => setDeleteOpen(false)}
      />
    </div>
  )
}
