/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { api } from '@/lib/api'

import type {
  CapabilityListFilters,
  ModelCapabilityImportResult,
  ModelCapabilityInput,
  ModelCapabilityPage,
  ModelCapabilityRow,
} from './types'

export interface ModelCapabilityListResponse {
  success: boolean
  message?: string
  data?: ModelCapabilityPage
}

export interface ModelCapabilityMutationResponse {
  success: boolean
  message?: string
  data?: ModelCapabilityRow
}

export interface ModelCapabilityDeleteResponse {
  success: boolean
  message?: string
  data?: { id: number }
}

export interface ModelCapabilityImportResponse {
  success: boolean
  message?: string
  data?: ModelCapabilityImportResult
}

export interface ModelCapabilitySeedResponse {
  success: boolean
  message?: string
  data?: ModelCapabilityImportResult
}

export interface ModelCapabilityListQuery extends CapabilityListFilters {
  page: number
  pageSize: number
}

// fetchModelCapabilities reads one page of the capability registry. The admin
// endpoint uses the project's standard success/message envelope, so business
// failures arrive as success:false instead of a thrown transport error.
export async function fetchModelCapabilities(
  query: ModelCapabilityListQuery
): Promise<ModelCapabilityListResponse> {
  const params = new URLSearchParams()
  params.set('page', String(query.page))
  params.set('page_size', String(query.pageSize))
  if (query.keyword.trim()) {
    params.set('keyword', query.keyword.trim())
  }
  if (query.resourcePool.trim()) {
    params.set('resource_pool', query.resourcePool.trim())
  }
  if (query.kind.trim()) {
    params.set('kind', query.kind.trim())
  }
  if (query.status) {
    params.set('status', query.status)
  }
  const res = await api.get(
    `/api/harness/model-capabilities?${params.toString()}`
  )
  return res.data as ModelCapabilityListResponse
}

export async function createModelCapability(
  input: ModelCapabilityInput
): Promise<ModelCapabilityMutationResponse> {
  const res = await api.post('/api/harness/model-capabilities', input)
  return res.data as ModelCapabilityMutationResponse
}

export async function updateModelCapability(
  id: number,
  input: ModelCapabilityInput
): Promise<ModelCapabilityMutationResponse> {
  const res = await api.put(`/api/harness/model-capabilities/${id}`, input)
  return res.data as ModelCapabilityMutationResponse
}

export async function deleteModelCapability(
  id: number
): Promise<ModelCapabilityDeleteResponse> {
  const res = await api.delete(`/api/harness/model-capabilities/${id}`)
  return res.data as ModelCapabilityDeleteResponse
}

export async function importModelCapabilities(
  items: unknown[],
  overwrite: boolean
): Promise<ModelCapabilityImportResponse> {
  const res = await api.post('/api/harness/model-capabilities/import', {
    items,
    overwrite,
  })
  return res.data as ModelCapabilityImportResponse
}

export async function seedModelCapabilities(
  overwrite: boolean
): Promise<ModelCapabilitySeedResponse> {
  const res = await api.post('/api/harness/model-capabilities/seed', {
    overwrite,
  })
  return res.data as ModelCapabilitySeedResponse
}
