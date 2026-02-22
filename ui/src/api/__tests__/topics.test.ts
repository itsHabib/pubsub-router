import { describe, it, expect, vi, afterEach } from 'vitest'
import { listTopics, getTopic, createTopic, deleteTopic } from '../topics'
import { ApiError } from '../client'

function makeFetchResponse(body: unknown, status = 200): Response {
  return new Response(status === 204 ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

afterEach(() => {
  vi.restoreAllMocks()
})

const sampleTopic = {
  id: 'topic-123',
  name: 'my-topic',
  partitions: 3,
  retention_hours: 24,
  created_at: '2024-01-01T00:00:00Z',
}

describe('listTopics', () => {
  it('calls GET /v1/admin/topics and returns topics array', async () => {
    const spy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      makeFetchResponse({ topics: [sampleTopic] })
    )

    const result = await listTopics()

    expect(spy).toHaveBeenCalledOnce()
    const [url, init] = spy.mock.calls[0] as [string, RequestInit | undefined]
    expect(url).toBe('/v1/admin/topics')
    expect(init?.method).toBeUndefined()
    expect(result).toEqual([sampleTopic])
  })
})

describe('getTopic', () => {
  it('calls GET /v1/admin/topics/{id} and returns a topic', async () => {
    const spy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      makeFetchResponse({ topic: sampleTopic })
    )

    const result = await getTopic('topic-123')

    expect(spy).toHaveBeenCalledOnce()
    const [url] = spy.mock.calls[0] as [string, RequestInit | undefined]
    expect(url).toBe('/v1/admin/topics/topic-123')
    expect(result).toEqual(sampleTopic)
  })
})

describe('createTopic', () => {
  it('calls POST /v1/admin/topics with JSON body and returns the created topic', async () => {
    const spy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      makeFetchResponse({ topic: sampleTopic }, 201)
    )

    const result = await createTopic({ name: 'my-topic', partitions: 3 })

    expect(spy).toHaveBeenCalledOnce()
    const [url, init] = spy.mock.calls[0] as [string, RequestInit | undefined]
    expect(url).toBe('/v1/admin/topics')
    expect(init?.method).toBe('POST')
    expect(JSON.parse(init?.body as string)).toEqual({ name: 'my-topic', partitions: 3 })
    expect(result).toEqual(sampleTopic)
  })

  it('throws ApiError with status 409 when the server returns 409', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({ error: 'ALREADY_EXISTS', message: 'Topic already exists', details: {} }),
        { status: 409, headers: { 'Content-Type': 'application/json' } }
      )
    )

    await expect(createTopic({ name: 'my-topic' })).rejects.toSatisfy(
      (err: unknown) =>
        err instanceof ApiError && err.status === 409 && err.code === 'ALREADY_EXISTS'
    )
  })
})

describe('deleteTopic', () => {
  it('calls DELETE /v1/admin/topics/{id} and resolves with undefined on 204', async () => {
    const spy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(makeFetchResponse(null, 204))

    const result = await deleteTopic('topic-123')

    expect(spy).toHaveBeenCalledOnce()
    const [url, init] = spy.mock.calls[0] as [string, RequestInit | undefined]
    expect(url).toBe('/v1/admin/topics/topic-123')
    expect(init?.method).toBe('DELETE')
    expect(result).toBeUndefined()
  })
})
