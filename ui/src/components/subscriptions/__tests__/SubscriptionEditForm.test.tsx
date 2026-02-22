import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Routes, Route } from 'react-router-dom'
import { ToastProvider } from '../../../context/ToastContext'
import SubscriptionDetailPage from '../../../pages/SubscriptionDetailPage'

// vi.mock is hoisted — do NOT reference module-level variables inside factory
vi.mock('../../../api/subscriptions', () => ({
  getSubscription: vi.fn().mockResolvedValue({
    id: 'sub-1',
    name: 'my-subscription',
    topic_id: 'topic-abc',
    filter: { env: 'prod' },
    target_endpoint: 'grpc://localhost:9090',
    target_method: 'my.Service/Method',
    retry_max_attempts: 3,
    retry_initial_backoff_ms: 500,
    retry_max_backoff_ms: 5000,
    retry_backoff_multiplier: 2.0,
    dlq_enabled: false,
    enabled: true,
    created_at: '2024-01-01T00:00:00Z',
    updated_at: '2024-01-01T00:00:00Z',
  }),
  updateSubscription: vi.fn().mockResolvedValue({
    id: 'sub-1',
    name: 'my-subscription',
    topic_id: 'topic-abc',
    filter: { env: 'prod' },
    target_endpoint: 'grpc://localhost:9090',
    target_method: 'my.Service/Method',
    retry_max_attempts: 3,
    retry_initial_backoff_ms: 500,
    retry_max_backoff_ms: 5000,
    retry_backoff_multiplier: 2.0,
    dlq_enabled: false,
    enabled: false,
    created_at: '2024-01-01T00:00:00Z',
    updated_at: '2024-01-01T00:00:00Z',
  }),
  deleteSubscription: vi.fn().mockResolvedValue(undefined),
}))

vi.mock('../../../api/topics', () => ({
  listTopics: vi.fn().mockResolvedValue([
    {
      id: 'topic-abc',
      name: 'my-topic',
      partitions: 1,
      retention_hours: 24,
      created_at: '2024-01-01T00:00:00Z',
    },
  ]),
}))

// Import mocked functions AFTER vi.mock declarations (hoisting means order matters in source)
import { updateSubscription, getSubscription } from '../../../api/subscriptions'

function renderWithProviders(ui: React.ReactElement) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={queryClient}>
      <ToastProvider>
        <MemoryRouter initialEntries={['/subscriptions/sub-1']}>
          <Routes>
            <Route path="/subscriptions/:id" element={ui} />
          </Routes>
        </MemoryRouter>
      </ToastProvider>
    </QueryClientProvider>
  )
}

describe('SubscriptionDetailPage (edit form)', () => {
  beforeEach(() => {
    // Only clear call records, not implementations
    vi.clearAllMocks()
  })

  it('renders with subscription data pre-filled', async () => {
    // Re-apply implementation after clearAllMocks clears it
    vi.mocked(getSubscription).mockResolvedValue({
      id: 'sub-1',
      name: 'my-subscription',
      topic_id: 'topic-abc',
      filter: { env: 'prod' },
      target_endpoint: 'grpc://localhost:9090',
      target_method: 'my.Service/Method',
      retry_max_attempts: 3,
      retry_initial_backoff_ms: 500,
      retry_max_backoff_ms: 5000,
      retry_backoff_multiplier: 2.0,
      dlq_enabled: false,
      enabled: true,
      created_at: '2024-01-01T00:00:00Z',
      updated_at: '2024-01-01T00:00:00Z',
    })

    renderWithProviders(<SubscriptionDetailPage />)

    // Wait for the form to be rendered with data from the mocked API
    await waitFor(() => {
      expect(screen.getByDisplayValue('grpc://localhost:9090')).toBeInTheDocument()
    })

    expect(screen.getByDisplayValue('my.Service/Method')).toBeInTheDocument()
    expect(screen.getByDisplayValue('3')).toBeInTheDocument()
    expect(screen.getByDisplayValue('500')).toBeInTheDocument()
  })

  it('changing the enabled checkbox updates the form state', async () => {
    vi.mocked(getSubscription).mockResolvedValue({
      id: 'sub-1',
      name: 'my-subscription',
      topic_id: 'topic-abc',
      filter: { env: 'prod' },
      target_endpoint: 'grpc://localhost:9090',
      target_method: 'my.Service/Method',
      retry_max_attempts: 3,
      retry_initial_backoff_ms: 500,
      retry_max_backoff_ms: 5000,
      retry_backoff_multiplier: 2.0,
      dlq_enabled: false,
      enabled: true,
      created_at: '2024-01-01T00:00:00Z',
      updated_at: '2024-01-01T00:00:00Z',
    })

    renderWithProviders(<SubscriptionDetailPage />)

    // Wait for the form to load with subscription data
    await waitFor(() => {
      expect(screen.getByLabelText('Enabled')).toBeInTheDocument()
    })

    const enabledCheckbox = screen.getByLabelText('Enabled') as HTMLInputElement
    // Initially enabled=true per mock data
    expect(enabledCheckbox.checked).toBe(true)

    // Toggle to false
    fireEvent.click(enabledCheckbox)
    expect(enabledCheckbox.checked).toBe(false)
  })

  it('clicking "Save Changes" calls updateSubscription with only the changed fields', async () => {
    vi.mocked(getSubscription).mockResolvedValue({
      id: 'sub-1',
      name: 'my-subscription',
      topic_id: 'topic-abc',
      filter: { env: 'prod' },
      target_endpoint: 'grpc://localhost:9090',
      target_method: 'my.Service/Method',
      retry_max_attempts: 3,
      retry_initial_backoff_ms: 500,
      retry_max_backoff_ms: 5000,
      retry_backoff_multiplier: 2.0,
      dlq_enabled: false,
      enabled: true,
      created_at: '2024-01-01T00:00:00Z',
      updated_at: '2024-01-01T00:00:00Z',
    })
    vi.mocked(updateSubscription).mockResolvedValue({
      id: 'sub-1',
      name: 'my-subscription',
      topic_id: 'topic-abc',
      filter: { env: 'prod' },
      target_endpoint: 'grpc://localhost:9090',
      target_method: 'my.Service/Method',
      retry_max_attempts: 3,
      retry_initial_backoff_ms: 500,
      retry_max_backoff_ms: 5000,
      retry_backoff_multiplier: 2.0,
      dlq_enabled: false,
      enabled: false,
      created_at: '2024-01-01T00:00:00Z',
      updated_at: '2024-01-01T00:00:00Z',
    })

    renderWithProviders(<SubscriptionDetailPage />)

    // Wait for the form to load
    await waitFor(() => {
      expect(screen.getByLabelText('Enabled')).toBeInTheDocument()
    })

    // Change only the enabled checkbox
    fireEvent.click(screen.getByLabelText('Enabled'))

    // Submit the form
    fireEvent.click(screen.getByRole('button', { name: /save changes/i }))

    await waitFor(() => {
      expect(updateSubscription).toHaveBeenCalledWith('sub-1', { enabled: false })
    })
  })
})
