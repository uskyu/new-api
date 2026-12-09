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
import { z } from 'zod'

import {
  MODEL_CAPABILITY_BILLING_BASIS_OPTIONS,
  MODEL_CAPABILITY_KIND_OPTIONS,
  isModelCapabilityInputMode,
} from '../constants'
import type {
  CapabilityVerificationRow,
  CapabilityVerificationStatus,
  ModelCapabilityInput,
  ModelCapabilityRow,
} from '../types'

export interface CapabilityVerificationFormRow {
  input_mode: string
  aspect_ratio: string
  resolution: string
  status: CapabilityVerificationStatus
  evidence_request_id: string
  note: string
  verified_at?: number
}

export interface CapabilityFormValues {
  model_name: string
  resource_pool: string
  kind: string
  input_modes: string[]
  aspect_ratios: string[]
  resolutions: string[]
  duration_min: string
  duration_max: string
  duration_step: string
  fixed_durations: string[]
  max_reference_images: string
  max_reference_videos: string
  supports_first_frame: boolean
  supports_last_frame: boolean
  supports_audio: boolean
  request_contract_path: string
  request_contract_method: string
  request_contract_content_type: string
  request_contract_name: string
  request_contract_json: string
  billing_basis: string
  billing_note: string
  verification: CapabilityVerificationFormRow[]
  internal_vendor: string
  internal_cost: string
  internal_note: string
  source: string
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value)
}

function isNumericText(value: string): boolean {
  const trimmed = value.trim()
  return trimmed.length > 0 && Number.isFinite(Number(trimmed))
}

const optionalNumberText = z
  .string()
  .trim()
  .refine(
    (value) => value === '' || isNumericText(value),
    'Enter a valid number'
  )

const optionalNonNegativeIntegerText = optionalNumberText.refine(
  (value) =>
    value === '' || (Number(value) >= 0 && Number.isInteger(Number(value))),
  'Must be a non-negative whole number'
)

const optionalPositiveIntegerText = optionalNonNegativeIntegerText.refine(
  (value) => value === '' || Number(value) > 0,
  'Must be greater than zero'
)

const fixedDurationsSchema = z.array(z.string()).superRefine((values, ctx) => {
  values.forEach((value, index) => {
    if (
      !isNumericText(value) ||
      Number(value) < 0 ||
      !Number.isInteger(Number(value))
    ) {
      ctx.addIssue({
        code: 'custom',
        path: [index],
        message: 'Each fixed duration must be a non-negative whole number',
      })
    }
  })
})

const verificationRowSchema = z.object({
  input_mode: z
    .string()
    .trim()
    .refine(
      (value) => isModelCapabilityInputMode(value),
      'Select a valid input mode'
    ),
  aspect_ratio: z.string().trim(),
  resolution: z.string().trim(),
  status: z.enum(['verified', 'declared', 'unknown']),
  evidence_request_id: z.string().trim(),
  note: z.string(),
  verified_at: z.number().optional(),
})

const verificationSchema = z
  .array(verificationRowSchema)
  .superRefine((rows, ctx) => {
    rows.forEach((row, index) => {
      if (
        row.status === 'verified' &&
        row.evidence_request_id.trim().length === 0
      ) {
        ctx.addIssue({
          code: 'custom',
          path: [index, 'evidence_request_id'],
          message: 'Evidence request ID is required for verified entries',
        })
      }
    })
  })

export const capabilityFormSchema = z
  .object({
    model_name: z.string().trim().min(1, 'Model ID is required'),
    resource_pool: z.string().trim(),
    kind: z
      .string()
      .trim()
      .refine(
        (value) =>
          MODEL_CAPABILITY_KIND_OPTIONS.includes(
            value as (typeof MODEL_CAPABILITY_KIND_OPTIONS)[number]
          ),
        'Select Video or Image as the type'
      ),
    input_modes: z.array(z.string()),
    aspect_ratios: z.array(z.string()),
    resolutions: z.array(z.string()),
    duration_min: optionalNonNegativeIntegerText,
    duration_max: optionalNonNegativeIntegerText,
    duration_step: optionalPositiveIntegerText,
    fixed_durations: fixedDurationsSchema,
    max_reference_images: optionalNonNegativeIntegerText,
    max_reference_videos: optionalNonNegativeIntegerText,
    supports_first_frame: z.boolean(),
    supports_last_frame: z.boolean(),
    supports_audio: z.boolean(),
    request_contract_path: z.string().trim(),
    request_contract_method: z.string().trim(),
    request_contract_content_type: z.string().trim(),
    request_contract_name: z.string().trim(),
    request_contract_json: z
      .string()
      .refine(
        (value) => parseRequestContract(value) !== null,
        'Request contract must be a JSON object'
      ),
    billing_basis: z
      .string()
      .trim()
      .refine(
        (value) =>
          value === '' ||
          MODEL_CAPABILITY_BILLING_BASIS_OPTIONS.includes(
            value as (typeof MODEL_CAPABILITY_BILLING_BASIS_OPTIONS)[number]
          ),
        'Select a valid billing basis'
      ),
    billing_note: z.string(),
    verification: verificationSchema,
    internal_vendor: z.string().trim(),
    internal_cost: z.string().trim(),
    internal_note: z.string(),
    source: z.string().trim(),
  })
  .superRefine((values, ctx) => {
    if (
      !isNumericText(values.duration_min) ||
      !isNumericText(values.duration_max)
    ) {
      return
    }
    if (Number(values.duration_min) > Number(values.duration_max)) {
      ctx.addIssue({
        code: 'custom',
        path: ['duration_max'],
        message: 'Maximum duration cannot be less than the minimum duration',
      })
    }
  })

export const DEFAULT_CAPABILITY_FORM_VALUES: CapabilityFormValues = {
  model_name: '',
  resource_pool: '',
  kind: 'video',
  input_modes: [],
  aspect_ratios: [],
  resolutions: [],
  duration_min: '',
  duration_max: '',
  duration_step: '',
  fixed_durations: [],
  max_reference_images: '',
  max_reference_videos: '',
  supports_first_frame: false,
  supports_last_frame: false,
  supports_audio: false,
  request_contract_path: '',
  request_contract_method: '',
  request_contract_content_type: '',
  request_contract_name: '',
  request_contract_json: '',
  billing_basis: '',
  billing_note: '',
  verification: [],
  internal_vendor: '',
  internal_cost: '',
  internal_note: '',
  source: '',
}

export const DEFAULT_VERIFICATION_FORM_ROW: CapabilityVerificationFormRow = {
  input_mode: 'text_to_video',
  aspect_ratio: '',
  resolution: '',
  status: 'unknown',
  evidence_request_id: '',
  note: '',
}

// Empty input is a valid empty contract; null means the text is not a JSON object.
export function parseRequestContract(
  value: string
): Record<string, unknown> | null {
  if (!value.trim()) return {}
  try {
    const parsed: unknown = JSON.parse(value)
    return isRecord(parsed) ? parsed : null
  } catch {
    return null
  }
}

function normalizeVerificationStatus(
  status: string | null | undefined
): CapabilityVerificationStatus {
  if (status === 'verified' || status === 'declared') return status
  return 'unknown'
}

function numberToText(value: number | string | null | undefined): string {
  if (value === null || value === undefined) return ''
  return String(value)
}

// duration_step is persisted as a scalar that defaults to 0, and 0 means the
// provider has no step. The form field requires a positive value when present,
// so a stored 0 must edit as an empty (unset) field instead of failing.
function positiveNumberToText(
  value: number | string | null | undefined
): string {
  if (value === null || value === undefined) return ''
  const numeric = Number(value)
  if (!Number.isFinite(numeric) || numeric <= 0) return ''
  return String(value)
}

function verificationRowToForm(
  row: CapabilityVerificationRow
): CapabilityVerificationFormRow {
  return {
    input_mode: isModelCapabilityInputMode(row.input_mode)
      ? row.input_mode
      : 'text_to_video',
    aspect_ratio: row.aspect_ratio ?? '',
    resolution: row.resolution ?? '',
    status: normalizeVerificationStatus(row.status),
    evidence_request_id: row.evidence_request_id ?? '',
    note: row.note ?? '',
    ...(typeof row.verified_at === 'number'
      ? { verified_at: row.verified_at }
      : {}),
  }
}

export function modelCapabilityToFormValues(
  row: ModelCapabilityRow
): CapabilityFormValues {
  const contract = isRecord(row.request_contract)
    ? { ...row.request_contract }
    : {}
  let path = ''
  let method = ''
  let contentType = ''
  let contractName = ''
  if (typeof contract.path === 'string') {
    path = contract.path
    delete contract.path
  }
  if (typeof contract.method === 'string') {
    method = contract.method
    delete contract.method
  }
  if (typeof contract.content_type === 'string') {
    contentType = contract.content_type
    delete contract.content_type
  }
  if (typeof contract.name === 'string') {
    contractName = contract.name
    delete contract.name
  }
  const hasAdvancedContract = Object.keys(contract).length > 0

  return {
    model_name: row.model_name ?? '',
    resource_pool: row.resource_pool ?? '',
    kind: MODEL_CAPABILITY_KIND_OPTIONS.includes(
      (row.kind ?? '') as (typeof MODEL_CAPABILITY_KIND_OPTIONS)[number]
    )
      ? (row.kind ?? '')
      : 'video',
    input_modes: (row.input_modes ?? []).filter(isModelCapabilityInputMode),
    aspect_ratios: row.aspect_ratios ?? [],
    resolutions: row.resolutions ?? [],
    duration_min: numberToText(row.duration_min),
    duration_max: numberToText(row.duration_max),
    duration_step: positiveNumberToText(row.duration_step),
    fixed_durations: (row.fixed_durations ?? []).map(String),
    max_reference_images: numberToText(row.max_reference_images),
    max_reference_videos: numberToText(row.max_reference_videos),
    supports_first_frame: Boolean(row.supports_first_frame),
    supports_last_frame: Boolean(row.supports_last_frame),
    supports_audio: Boolean(row.supports_audio),
    request_contract_path: path,
    request_contract_method: method,
    request_contract_content_type: contentType,
    request_contract_name: contractName,
    request_contract_json: hasAdvancedContract
      ? JSON.stringify(contract, null, 2)
      : '',
    billing_basis: row.billing_basis ?? '',
    billing_note: row.billing_note ?? '',
    verification: (row.verification ?? []).map(verificationRowToForm),
    internal_vendor: row.internal_vendor ?? '',
    internal_cost: numberToText(row.internal_cost),
    internal_note: row.internal_note ?? '',
    source: row.source ?? '',
  }
}

function optionalNumber(value: string): number | undefined {
  const trimmed = value.trim()
  if (!trimmed) return undefined
  const parsed = Number(trimmed)
  return Number.isFinite(parsed) ? parsed : undefined
}

function normalizeList(values: string[]): string[] {
  const seen = new Set<string>()
  const normalized: string[] = []
  for (const value of values) {
    const trimmed = value.trim()
    if (!trimmed || seen.has(trimmed)) continue
    seen.add(trimmed)
    normalized.push(trimmed)
  }
  return normalized
}

export function formValuesToModelCapabilityInput(
  values: CapabilityFormValues
): ModelCapabilityInput {
  const contract = parseRequestContract(values.request_contract_json) ?? {}
  const path = values.request_contract_path.trim()
  const method = values.request_contract_method.trim()
  const contentType = values.request_contract_content_type.trim()
  const contractName = values.request_contract_name.trim()
  if (path) contract.path = path
  if (method) contract.method = method
  if (contentType) contract.content_type = contentType
  if (contractName) contract.name = contractName

  const payload: ModelCapabilityInput = {
    model_name: values.model_name.trim(),
    resource_pool: values.resource_pool.trim(),
    kind: values.kind.trim(),
    input_modes: normalizeList(values.input_modes).filter(
      isModelCapabilityInputMode
    ),
    aspect_ratios: normalizeList(values.aspect_ratios),
    resolutions: normalizeList(values.resolutions),
    fixed_durations: values.fixed_durations
      .map((value) => Number(value.trim()))
      .filter(
        (value) =>
          Number.isFinite(value) && value >= 0 && Number.isInteger(value)
      ),
    supports_first_frame: values.supports_first_frame,
    supports_last_frame: values.supports_last_frame,
    supports_audio: values.supports_audio,
    request_contract: contract,
    billing_basis: values.billing_basis.trim(),
    billing_note: values.billing_note,
    verification: values.verification.map((row) => ({
      input_mode: row.input_mode.trim(),
      aspect_ratio: row.aspect_ratio.trim(),
      resolution: row.resolution.trim(),
      status: row.status,
      evidence_request_id: row.evidence_request_id.trim(),
      note: row.note.trim(),
      ...(row.verified_at !== undefined
        ? { verified_at: row.verified_at }
        : {}),
    })),
    internal_vendor: values.internal_vendor.trim(),
    internal_cost: values.internal_cost.trim(),
    internal_note: values.internal_note,
    source: values.source.trim(),
  }

  const durationMin = optionalNumber(values.duration_min)
  const durationMax = optionalNumber(values.duration_max)
  const durationStep = optionalNumber(values.duration_step)
  const maxReferenceImages = optionalNumber(values.max_reference_images)
  const maxReferenceVideos = optionalNumber(values.max_reference_videos)
  if (durationMin !== undefined) payload.duration_min = durationMin
  if (durationMax !== undefined) payload.duration_max = durationMax
  if (durationStep !== undefined) payload.duration_step = durationStep
  if (maxReferenceImages !== undefined) {
    payload.max_reference_images = maxReferenceImages
  }
  if (maxReferenceVideos !== undefined) {
    payload.max_reference_videos = maxReferenceVideos
  }

  return payload
}
