import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Button } from '../ui/Button'
import { ConfirmDialog } from '../ui/ConfirmDialog'
import { deleteTopic } from '../../api/topics'
import { ApiError } from '../../api/client'

interface DeleteTopicButtonProps {
  topicId: string
  topicName: string
  onSuccess: () => void
  onConflict: () => void
}

export function DeleteTopicButton({
  topicId,
  topicName,
  onSuccess,
  onConflict,
}: DeleteTopicButtonProps): JSX.Element {
  const [open, setOpen] = useState(false)

  const mutation = useMutation({
    mutationFn: () => deleteTopic(topicId),
    onSuccess: () => {
      setOpen(false)
      onSuccess()
    },
    onError: (err: unknown) => {
      setOpen(false)
      if (err instanceof ApiError && err.status === 409) {
        onConflict()
      }
    },
  })

  return (
    <>
      <Button
        variant="danger"
        size="sm"
        onClick={() => setOpen(true)}
      >
        Delete
      </Button>
      <ConfirmDialog
        open={open}
        title="Delete Topic"
        message={`Are you sure you want to delete the topic "${topicName}"? This action cannot be undone.`}
        confirmLabel="Delete"
        cancelLabel="Cancel"
        loading={mutation.isPending}
        onConfirm={() => mutation.mutate()}
        onCancel={() => setOpen(false)}
      />
    </>
  )
}
