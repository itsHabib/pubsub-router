import { describe, it, expect, vi, afterEach } from 'vitest'
import {
  listSubscriptions,
  createSubscription,
  updateSubscription,
  deleteSubscription,
} from '../subscriptions'

function makeFetchResponse(body: unknown, status = 200): Response {
  return new Response(status === 204 ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

afterEach(() => {
  vi.restoreAllMocks()
})

const sampleSubscription = {
  id: 'sub-abc',
  name: 'my-subscription',
  topic_id: 'topic-123',
  filter: {},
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
}

describe('listSubscriptions', () => {
  it('calls GET /v1/admin/subscriptions without query param when no topicId provided', async () => {
    const spy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      makeFetchResponse({ subscriptions: [sampleSubscription] })
    )

    const result = await listSubscriptions()

    expect(spy).toHaveBeenCalledOnce()
    const [url] = spy.mock.calls[0] as [string, RequestInit | undefined]
    expect(url).toBe('/v1/admin/subscriptions')
    expect(result).toEqual([sampleSubscription])
  })

  it('calls GET /v1/admin/subscriptions?topic_id=... when topicId is provided', async () => {
    const spy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      makeFetchResponse({ subscriptions: [sampleSubscription] })
    )

    const result = await listSubscriptions('topic-123')

    expect(spy).toHaveBeenCalledOnce()
    const [url] = spy.mock.calls[0] as [string, RequestInit | undefined]
    expect(url).toBe('/v1/admin/subscriptions?topic_id=topic-123')
    expect(result).toEqual([sampleSubscription])
  })
})

describe('createSubscription', () => {
  it('calls POST /v1/admin/subscriptions with JSON body and returns the created subscription', async () => {
    const spy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      makeFetchResponse({ subscription: sampleSubscription }, 201)
    )

    const req = {
      name: 'my-subscription',
      topic_id: 'topic-123',
      target_endpoint: 'grpc://localhost:9090',
      target_method: 'my.Service/Method',
    }

    const result = await createSubscription(req)

    expect(spy).toHaveBeenCalledOnce()
    const [url, init] = spy.mock.calls[0] as [string, RequestInit | undefined]
    expect(url).toBe('/v1/admin/subscriptions')
    expect(init?.method).toBe('POST')
    expect(JSON.parse(init?.body as string)).toEqual(req)
    expect(result).toEqual(sampleSubscription)
  })
})

describe('updateSubscription', () => {
  it('calls PATCH /v1/admin/subscriptions/{id} with JSON body and returns the updated subscription', async () => {
    const patch = { enabled: false, retry_max_attempts: 5 }
    const updated = { ...sampleSubscription, ...patch }

    const spy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      makeFetchResponse({ subscription: updated })
    )

    const result = await updateSubscription('sub-abc', patch)

    expect(spy).toHaveBeenCalledOnce()
    const [url, init] = spy.mock.calls[0] as [string, RequestInit | undefined]
    expect(url).toBe('/v1/admin/subscriptions/sub-abc')
    expect(init?.method).toBe('PATCH')
    expect(JSON.parse(init?.body as string)).toEqual(patch)
    expect(result).toEqual(updated)
  })
})

describe('deleteSubscription', () => {
  it('calls DELETE /v1/admin/subscriptions/{id} and resolves with undefined on 204', async () => {
    const spy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(makeFetchResponse(null, 204))

    const result = await deleteSubscription('sub-abc')

    expect(spy).toHaveBeenCalledOnce()
    const [url, init] = spy.mock.calls[0] as [string, RequestInit | undefined]
    expect(url).toBe('/v1/admin/subscriptions/sub-abc')
    expect(init?.method).toBe('DELETE')
    expect(result).toBeUndefined()
  })
})
