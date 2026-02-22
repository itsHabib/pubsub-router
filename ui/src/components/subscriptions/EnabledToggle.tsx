import { useMutation } from '@tanstack/react-query'
import { Button } from '../ui/Button'
import { updateSubscription } from '../../api/subscriptions'

interface EnabledToggleProps {
  subscriptionId: string
  enabled: boolean
  onToggled: () => void
}

export function EnabledToggle({
  subscriptionId,
  enabled,
  onToggled,
}: EnabledToggleProps): JSX.Element {
  const mutation = useMutation({
    mutationFn: () => updateSubscription(subscriptionId, { enabled: !enabled }),
    onSuccess: () => {
      onToggled()
    },
  })

  return (
    <Button
      type="button"
      variant={enabled ? 'secondary' : 'primary'}
      size="sm"
      loading={mutation.isPending}
      onClick={() => mutation.mutate()}
      aria-label={enabled ? 'Disable subscription' : 'Enable subscription'}
    >
      {enabled ? 'Disable' : 'Enable'}
    </Button>
  )
}
