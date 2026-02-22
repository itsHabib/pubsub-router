import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import React from 'react'
import TopicCreatePage from '../../../pages/TopicCreatePage'
import { ToastContext } from '../../../context/ToastContext'

// Mock the topics API module
vi.mock('../../../api/topics', () => ({
  createTopic: vi.fn(),
}))

// Mock react-router-dom's useNavigate
const mockNavigate = vi.fn()
vi.mock('react-router-dom', async (importOriginal) => {
  const actual = await importOriginal<typeof import('react-router-dom')>()
  return {
    ...actual,
    useNavigate: () => mockNavigate,
  }
})

function renderWithProviders(ui: React.ReactElement) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const showToast = vi.fn()
  return {
    showToast,
    ...render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter>
          <ToastContext.Provider value={{ showToast }}>
            {ui}
          </ToastContext.Provider>
        </MemoryRouter>
      </QueryClientProvider>
    ),
  }
}

describe('TopicCreatePage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('renders the form with name, partitions, and retention_hours fields', () => {
    renderWithProviders(<TopicCreatePage />)

    expect(screen.getByLabelText(/name/i)).toBeInTheDocument()
    expect(screen.getByLabelText(/partitions/i)).toBeInTheDocument()
    expect(screen.getByLabelText(/retention hours/i)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /create topic/i })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /cancel/i })).toBeInTheDocument()
  })

  it('shows a validation error when name is empty and form is submitted', async () => {
    const user = userEvent.setup()
    renderWithProviders(<TopicCreatePage />)

    const submitButton = screen.getByRole('button', { name: /create topic/i })
    await user.click(submitButton)

    await waitFor(() => {
      expect(screen.getByRole('alert')).toBeInTheDocument()
    })

    expect(screen.getByRole('alert')).toHaveTextContent(/name is required/i)
  })

  it('calls createTopic with valid data on submit', async () => {
    const { createTopic } = await import('../../../api/topics')
    const mockCreateTopic = vi.mocked(createTopic)
    mockCreateTopic.mockResolvedValueOnce({
      id: 'topic-123',
      name: 'my-new-topic',
      partitions: 4,
      retention_hours: 24,
      created_at: new Date().toISOString(),
    })

    const user = userEvent.setup()
    renderWithProviders(<TopicCreatePage />)

    await user.type(screen.getByLabelText(/name/i), 'my-new-topic')
    await user.type(screen.getByLabelText(/partitions/i), '4')
    await user.type(screen.getByLabelText(/retention hours/i), '24')

    const submitButton = screen.getByRole('button', { name: /create topic/i })
    await user.click(submitButton)

    await waitFor(() => {
      expect(mockCreateTopic).toHaveBeenCalledTimes(1)
    })

    expect(mockCreateTopic).toHaveBeenCalledWith({
      name: 'my-new-topic',
      partitions: 4,
      retention_hours: 24,
    })
  })

  it('shows invalid pattern error when name does not match the required format', async () => {
    const user = userEvent.setup()
    renderWithProviders(<TopicCreatePage />)

    // Name starts with uppercase — invalid
    await user.type(screen.getByLabelText(/name/i), 'Invalid-Name')

    const submitButton = screen.getByRole('button', { name: /create topic/i })
    await user.click(submitButton)

    await waitFor(() => {
      expect(screen.getByRole('alert')).toBeInTheDocument()
    })

    expect(screen.getByRole('alert')).toHaveTextContent(/lowercase/i)
  })

  it('shows a conflict error when createTopic returns 409', async () => {
    const { createTopic } = await import('../../../api/topics')
    const { ApiError } = await import('../../../api/client')
    const mockCreateTopic = vi.mocked(createTopic)
    mockCreateTopic.mockRejectedValueOnce(
      new ApiError(409, 'CONFLICT', 'Topic already exists', {})
    )

    const user = userEvent.setup()
    renderWithProviders(<TopicCreatePage />)

    await user.type(screen.getByLabelText(/name/i), 'my-existing-topic')
    await user.click(screen.getByRole('button', { name: /create topic/i }))

    await waitFor(() => {
      expect(
        screen.getByText(/a topic with this name already exists/i)
      ).toBeInTheDocument()
    })
  })
})
