import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import React from 'react'
import { DeleteTopicButton } from '../DeleteTopicButton'

// Mock the topics API module
vi.mock('../../../api/topics', () => ({
  deleteTopic: vi.fn(),
}))

function renderWithProviders(ui: React.ReactElement) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        {ui}
      </MemoryRouter>
    </QueryClientProvider>
  )
}

describe('DeleteTopicButton', () => {
  const onSuccess = vi.fn()
  const onConflict = vi.fn()

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('renders a Delete button', () => {
    renderWithProviders(
      <DeleteTopicButton
        topicId="topic-abc"
        topicName="my-topic"
        onSuccess={onSuccess}
        onConflict={onConflict}
      />
    )
    expect(screen.getByRole('button', { name: /delete/i })).toBeInTheDocument()
  })

  it('clicking the button opens a confirmation dialog', async () => {
    const user = userEvent.setup()
    renderWithProviders(
      <DeleteTopicButton
        topicId="topic-abc"
        topicName="my-topic"
        onSuccess={onSuccess}
        onConflict={onConflict}
      />
    )

    await user.click(screen.getByRole('button', { name: /delete/i }))

    expect(screen.getByRole('dialog')).toBeInTheDocument()
    expect(screen.getByText(/are you sure/i)).toBeInTheDocument()
    expect(screen.getByText(/my-topic/i)).toBeInTheDocument()
  })

  it('clicking Cancel closes the dialog without calling deleteTopic', async () => {
    const { deleteTopic } = await import('../../../api/topics')
    const mockDeleteTopic = vi.mocked(deleteTopic)

    const user = userEvent.setup()
    renderWithProviders(
      <DeleteTopicButton
        topicId="topic-abc"
        topicName="my-topic"
        onSuccess={onSuccess}
        onConflict={onConflict}
      />
    )

    await user.click(screen.getByRole('button', { name: /delete/i }))
    expect(screen.getByRole('dialog')).toBeInTheDocument()

    // Click the Cancel button inside the dialog
    const cancelButton = screen.getByRole('button', { name: /cancel/i })
    await user.click(cancelButton)

    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    })

    expect(mockDeleteTopic).not.toHaveBeenCalled()
    expect(onSuccess).not.toHaveBeenCalled()
    expect(onConflict).not.toHaveBeenCalled()
  })

  it('clicking Confirm calls deleteTopic with the topic id', async () => {
    const { deleteTopic } = await import('../../../api/topics')
    const mockDeleteTopic = vi.mocked(deleteTopic)
    mockDeleteTopic.mockResolvedValueOnce(undefined)

    const user = userEvent.setup()
    renderWithProviders(
      <DeleteTopicButton
        topicId="topic-abc"
        topicName="my-topic"
        onSuccess={onSuccess}
        onConflict={onConflict}
      />
    )

    await user.click(screen.getByRole('button', { name: /delete/i }))
    expect(screen.getByRole('dialog')).toBeInTheDocument()

    // The dialog has a danger "Delete" confirm button — find it within the dialog
    const confirmButton = screen.getAllByRole('button', { name: /delete/i })[1]
    await user.click(confirmButton)

    await waitFor(() => {
      expect(mockDeleteTopic).toHaveBeenCalledTimes(1)
    })

    expect(mockDeleteTopic).toHaveBeenCalledWith('topic-abc')
    expect(onSuccess).toHaveBeenCalledTimes(1)
    expect(onConflict).not.toHaveBeenCalled()
  })

  it('calls onConflict when deleteTopic returns a 409 error', async () => {
    const { deleteTopic } = await import('../../../api/topics')
    const { ApiError } = await import('../../../api/client')
    const mockDeleteTopic = vi.mocked(deleteTopic)
    mockDeleteTopic.mockRejectedValueOnce(
      new ApiError(409, 'CONFLICT', 'Topic has active subscriptions', {})
    )

    const user = userEvent.setup()
    renderWithProviders(
      <DeleteTopicButton
        topicId="topic-abc"
        topicName="my-topic"
        onSuccess={onSuccess}
        onConflict={onConflict}
      />
    )

    await user.click(screen.getByRole('button', { name: /delete/i }))
    const confirmButton = screen.getAllByRole('button', { name: /delete/i })[1]
    await user.click(confirmButton)

    await waitFor(() => {
      expect(mockDeleteTopic).toHaveBeenCalledTimes(1)
    })

    expect(onConflict).toHaveBeenCalledTimes(1)
    expect(onSuccess).not.toHaveBeenCalled()
  })
})
