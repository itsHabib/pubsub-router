import { apiFetch } from './client'

export interface HealthStatus {
  status: string
}

export interface ConfigVersion {
  config_version: number
  updated_at: string
}

export async function getHealth(): Promise<HealthStatus> {
  return apiFetch<HealthStatus>('/healthz')
}

export async function getConfigVersion(): Promise<ConfigVersion> {
  return apiFetch<ConfigVersion>('/v1/admin/config/version')
}
