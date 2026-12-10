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
// The capability registry describes what a harness model can actually accept.
// Unknown arrays and objects are nullable because rows written before a field
// existed must still render instead of crashing the table.

export type CapabilityVerificationStatus = 'verified' | 'declared' | 'unknown'

export interface CapabilityVerificationRow {
  input_mode: string
  aspect_ratio: string
  resolution: string
  status: CapabilityVerificationStatus
  evidence_request_id: string
  verified_at?: number | null
  note: string
}

export interface ModelCapabilityRow {
  id: number
  model_name: string
  resource_pool?: string | null
  kind?: string | null
  input_modes?: string[] | null
  aspect_ratios?: string[] | null
  resolutions?: string[] | null
  duration_min?: number | null
  duration_max?: number | null
  duration_step?: number | null
  fixed_durations?: number[] | null
  max_reference_images?: number | null
  max_reference_videos?: number | null
  max_reference_audios?: number | null
  supports_auto_duration?: boolean | null
  supports_first_frame?: boolean | null
  supports_last_frame?: boolean | null
  supports_audio?: boolean | null
  request_contract?: Record<string, unknown> | null
  billing_basis?: string | null
  billing_note?: string | null
  reference_video_billing?: string | null
  verification?: CapabilityVerificationRow[] | null
  internal_vendor?: string | null
  internal_cost?: string | null
  internal_note?: string | null
  source?: string | null
  created_at?: number | null
  updated_at?: number | string | null
  updated_by?: string | number | null
}

export interface ModelCapabilityPage {
  items: ModelCapabilityRow[]
  total: number
  page: number
  page_size: number
}

export interface CapabilityListFilters {
  keyword: string
  resourcePool: string
  kind: string
  status: CapabilityVerificationStatus | ''
}

// Optional numeric fields are omitted from the payload when unset. That lets
// the backend's zero value mean "not applicable" for both pointer and scalar
// struct fields without sending null into an int column.
export interface ModelCapabilityInput {
  model_name: string
  resource_pool: string
  kind: string
  input_modes: string[]
  aspect_ratios: string[]
  resolutions: string[]
  duration_min?: number
  duration_max?: number
  duration_step?: number
  fixed_durations: number[]
  max_reference_images?: number
  max_reference_videos?: number
  // Sent for every row: video/plan carries the configured limit (0 means the
  // model rejects reference audio), image rows always send 0.
  max_reference_audios: number
  // Sent for every row: true only when the provider accepts seconds=-1.
  supports_auto_duration: boolean
  // The gateway derives frame support from the declared input modes, so the
  // console no longer sends these legacy booleans.
  supports_first_frame?: boolean
  supports_last_frame?: boolean
  supports_audio?: boolean
  request_contract: Record<string, unknown>
  billing_basis: string
  billing_note: string
  reference_video_billing?: string
  verification: CapabilityVerificationRow[]
  internal_vendor: string
  internal_cost: string
  internal_note: string
  source: string
}

export interface ModelCapabilityImportError {
  index: number
  model_name: string
  resource_pool: string
  message: string
}

export interface ModelCapabilityImportResult {
  created: number
  updated: number
  skipped: number
  errors?: ModelCapabilityImportError[]
}
