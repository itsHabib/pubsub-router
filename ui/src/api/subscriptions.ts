import { apiFetch } from './client'

export interface Subscription {
  id: string
  name: string
  topic_id: string
  filter: Record<string, string>
  target_endpoint: string
  target_method: string
  retry_max_attempts: number
  retry_initial_backoff_ms: number
  retry_max_backoff_ms: number
  retry_backoff_multiplier: number
  dlq_enabled: boolean
  enabled: boolean
  created_at: string
  updated_at: string
}

export interface CreateSubscriptionRequest {
  name: string
  topic_id: string
  filter?: Record<string, string>
  target_endpoint: string
  target_method: string
  retry_max_attempts?: number
  retry_initial_backoff_ms?: number
  retry_max_backoff_ms?: number
  retry_backoff_multiplier?: number
  dlq_enabled?: boolean
  enabled?: boolean
}

export type UpdateSubscriptionRequest = Partial<{
  filter: Record<string, string>
  target_endpoint: string
  target_method: string
  retry_max_attempts: number
  retry_initial_backoff_ms: number
  retry_max_backoff_ms: number
  retry_backoff_multiplier: number
  dlq_enabled: boolean
  enabled: boolean
}>

interface ListSubscriptionsResponse {
  subscriptions: Subscription[]
}

interface SubscriptionResponse {
  subscription: Subscription
}

export async function listSubscriptions(topicId?: string): Promise<Subscription[]> {
  const url =
    topicId !== undefined
      ? `/v1/admin/subscriptions?topic_id=${encodeURIComponent(topicId)}`
      : '/v1/admin/subscriptions'
  const response = await apiFetch<ListSubscriptionsResponse>(url)
  return response.subscriptions
}

export async function getSubscription(id: string): Promise<Subscription> {
  const response = await apiFetch<SubscriptionResponse>(`/v1/admin/subscriptions/${id}`)
  return response.subscription
}

export async function createSubscription(req: CreateSubscriptionRequest): Promise<Subscription> {
  const response = await apiFetch<SubscriptionResponse>('/v1/admin/subscriptions', {
    method: 'POST',
    body: JSON.stringify(req),
  })
  return response.subscription
}

export async function updateSubscription(
  id: string,
  patch: UpdateSubscriptionRequest
): Promise<Subscription> {
  const response = await apiFetch<SubscriptionResponse>(`/v1/admin/subscriptions/${id}`, {
    method: 'PATCH',
    body: JSON.stringify(patch),
  })
  return response.subscription
}

export async function deleteSubscription(id: string): Promise<void> {
  await apiFetch<void>(`/v1/admin/subscriptions/${id}`, {
    method: 'DELETE',
  })
}
