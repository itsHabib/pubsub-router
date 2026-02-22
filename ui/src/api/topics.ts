import { apiFetch } from './client'

export interface Topic {
  id: string
  name: string
  partitions: number
  retention_hours: number
  created_at: string
}

export interface CreateTopicRequest {
  name: string
  partitions?: number
  retention_hours?: number
}

interface ListTopicsResponse {
  topics: Topic[]
}

interface TopicResponse {
  topic: Topic
}

export async function listTopics(): Promise<Topic[]> {
  const response = await apiFetch<ListTopicsResponse>('/v1/admin/topics')
  return response.topics
}

export async function getTopic(id: string): Promise<Topic> {
  const response = await apiFetch<TopicResponse>(`/v1/admin/topics/${id}`)
  return response.topic
}

export async function createTopic(req: CreateTopicRequest): Promise<Topic> {
  const response = await apiFetch<TopicResponse>('/v1/admin/topics', {
    method: 'POST',
    body: JSON.stringify(req),
  })
  return response.topic
}

export async function deleteTopic(id: string): Promise<void> {
  await apiFetch<void>(`/v1/admin/topics/${id}`, {
    method: 'DELETE',
  })
}
