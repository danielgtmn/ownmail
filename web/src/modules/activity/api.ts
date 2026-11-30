import { request } from '../../shared/api/index.ts'
import type { Activity } from './types.ts'

export async function listActivity(limit: number): Promise<Activity[]> {
  return (await request<Activity[] | null>(`/activity?limit=${limit}`)) ?? []
}
