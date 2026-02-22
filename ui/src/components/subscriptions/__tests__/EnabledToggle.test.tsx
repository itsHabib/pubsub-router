import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { EnabledToggle } from '../EnabledToggle'

vi.mock('../../../api/subscriptions', () => ({
  updateSubscription: vi.fn().mockResolvedValue({
    id: 'sub-1',
    name: 'test-sub',
    topic_id: 'topic-1',
    filter: {},
    target_endpoint: 'grpc://localhost:9090',
    target_method: 'svc/Method',
    retry_max_attempts: 3,
    retry_initial_backoff_ms: 500,
    retry_max_backoff_ms: 5000,
    retry_backoff_multiplier: 2.0,
    dlq_enabled: false,
    enabled: true,
    created_at: '2024-01-01T00:00:00Z',
    updated_at: '2024-01-01T00:00:00Z',
  }),
}))

import { updateSubscription } from '../../../api/subscriptions'

function renderWithClient(ui: React.ReactElement) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={queryClient}>
      {ui}
    </QueryClientProvider>
  )
}

describe('EnabledToggle', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('renders "Enable" when enabled=false', () => {
    renderWithClient(
      <EnabledToggle subscriptionId="sub-1" enabled={false} onToggled={() => undefined} />
    )
    expect(screen.getByRole('button', { name: /enable subscription/i })).toBeInTheDocument()
    expect(screen.getByRole('button').textContent).toContain('Enable')
  })

  it('renders "Disable" when enabled=true', () => {
    renderWithClient(
      <EnabledToggle subscriptionId="sub-1" enabled={true} onToggled={() => undefined} />
    )
    expect(screen.getByRole('button', { name: /disable subscription/i })).toBeInTheDocument()
    expect(screen.getByRole('button').textContent).toContain('Disable')
  })

  it('clicking calls updateSubscription with toggled enabled value', async () => {
    const onToggled = vi.fn()
    renderWithClient(
      <EnabledToggle subscriptionId="sub-1" enabled={true} onToggled={onToggled} />
    )

    fireEvent.click(screen.getByRole('button'))

    await vi.waitFor(() => {
      expect(updateSubscription).toHaveBeenCalledWith('sub-1', { enabled: false })
    })
  })
})
