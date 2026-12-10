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
  MODEL_CAPABILITY_KIND_OPTIONS,
  getModelCapabilityInputModeOptions,
  getModelCapabilityKindForResourcePool,
  isModelCapabilityInputMode,
  isModelCapabilityReferenceVideoBilling,
} from '../constants'
import type {
  CapabilityVerificationRow,
  CapabilityVerificationStatus,
  ModelCapabilityInput,
  ModelCapabilityRow,
} from '../types'
import {
  MODEL_CAPABILITY_CUSTOM_TEMPLATE_ID,
  matchNewRequestContract,
  matchRequestContractTemplate,
} from './request-contract-templates'

export interface CapabilityVerificationFormRow {
  input_mode: string
  aspect_ratio: string
  resolution: string
  status: CapabilityVerificationStatus
  evidence_request_id: string
  note: string
  verified_at?: number
}

// The daily editor only renders supplier specifications. Billing, verification,
// request-contract and internal values stay in form state so an update sends
// the row back without wiping fields the operator can no longer edit.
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
  max_reference_audios: string
  supports_auto_duration: boolean
  supports_audio: boolean
  request_contract_template: string
  request_contract_json: string
  billing_basis: string
  billing_note: string
  reference_video_billing: string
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

// Hidden verification values are returned unchanged; validation only keeps the
// form state type-safe so legacy evidence does not block an unrelated edit.
const verificationRowSchema = z.object({
  input_mode: z.string().trim(),
  aspect_ratio: z.string().trim(),
  resolution: z.string().trim(),
  status: z.enum(['verified', 'declared', 'unknown']),
  evidence_request_id: z.string().trim(),
  note: z.string(),
  verified_at: z.number().optional(),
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
    // A stored 0 means "no step"; it is sent back unchanged, so zero is valid.
    duration_step: optionalNonNegativeIntegerText,
    fixed_durations: fixedDurationsSchema,
    max_reference_images: optionalNonNegativeIntegerText,
    max_reference_videos: optionalNonNegativeIntegerText,
    max_reference_audios: optionalNonNegativeIntegerText,
    supports_auto_duration: z.boolean(),
    supports_audio: z.boolean(),
    request_contract_template: z.string(),
    request_contract_json: z
      .string()
      .refine(
        (value) => parseRequestContract(value) !== null,
        'Request contract must be a JSON object'
      ),
    billing_basis: z.string().trim(),
    billing_note: z.string(),
    reference_video_billing: z.string(),
    verification: z.array(verificationRowSchema),
    internal_vendor: z.string().trim(),
    internal_cost: z.string().trim(),
    internal_note: z.string(),
    source: z.string().trim(),
  })
  .superRefine((values, ctx) => {
    // Image rows hide duration fields; stale hidden values must not block saving.
    if (values.kind !== 'video') {
      return
    }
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
  duration_step: '1',
  fixed_durations: [],
  max_reference_images: '',
  max_reference_videos: '',
  max_reference_audios: '',
  supports_auto_duration: false,
  supports_audio: false,
  request_contract_template: MODEL_CAPABILITY_CUSTOM_TEMPLATE_ID,
  request_contract_json: '',
  billing_basis: '',
  billing_note: '',
  reference_video_billing: '',
  verification: [],
  internal_vendor: '',
  internal_cost: '',
  internal_note: '',
  source: '',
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

function verificationRowToForm(
  row: CapabilityVerificationRow
): CapabilityVerificationFormRow {
  return {
    input_mode: row.input_mode,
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

// The gateway prunes evidence that no longer matches the declared spec. The
// editor does the same locally so a hidden verification list is only sent back
// for combinations the row still advertises.
function pruneVerificationRows(
  rows: CapabilityVerificationFormRow[],
  values: Pick<
    CapabilityFormValues,
    'input_modes' | 'aspect_ratios' | 'resolutions'
  >
): CapabilityVerificationFormRow[] {
  const inputModes = new Set(normalizeList(values.input_modes))
  const aspectRatios = new Set(normalizeList(values.aspect_ratios))
  const resolutions = new Set(normalizeList(values.resolutions))
  return rows.filter((row) => {
    if (!inputModes.has(row.input_mode.trim())) return false
    if (
      row.aspect_ratio.trim() &&
      !aspectRatios.has(row.aspect_ratio.trim())
    ) {
      return false
    }
    if (row.resolution.trim() && !resolutions.has(row.resolution.trim())) {
      return false
    }
    return true
  })
}

// Switching the resource pool changes the derived media kind. Video-only
// values are cleared on an image pool so a stale duration or reference limit is
// never submitted for an image model.
export function applyResourcePoolToFormValues(
  values: CapabilityFormValues,
  resourcePool: string
): CapabilityFormValues {
  const kind = getModelCapabilityKindForResourcePool(resourcePool, values.kind)
  const allowedModes = getModelCapabilityInputModeOptions(kind)
  const inputModes = values.input_modes.filter((mode) =>
    allowedModes.includes(mode)
  )
  const next: CapabilityFormValues = {
    ...values,
    resource_pool: resourcePool,
    kind,
    input_modes: inputModes,
  }
  next.verification = pruneVerificationRows(values.verification, next)
  if (kind === 'image') {
    next.duration_min = ''
    next.duration_max = ''
    next.fixed_durations = []
    next.max_reference_videos = ''
    next.max_reference_audios = ''
    next.supports_auto_duration = false
  }
  return next
}

export function modelCapabilityToFormValues(
  row: ModelCapabilityRow
): CapabilityFormValues {
  const kind = getModelCapabilityKindForResourcePool(
    row.resource_pool,
    row.kind
  )
  const allowedModes = getModelCapabilityInputModeOptions(kind)
  const contract = isRecord(row.request_contract) ? row.request_contract : {}
  const template = matchRequestContractTemplate(contract, kind)
  const referenceVideoBilling = row.reference_video_billing ?? ''

  return {
    model_name: row.model_name ?? '',
    resource_pool: row.resource_pool ?? '',
    kind,
    input_modes: (row.input_modes ?? []).filter(
      (mode) => isModelCapabilityInputMode(mode) && allowedModes.includes(mode)
    ),
    aspect_ratios: row.aspect_ratios ?? [],
    resolutions: row.resolutions ?? [],
    duration_min: numberToText(row.duration_min),
    duration_max: numberToText(row.duration_max),
    // Hidden field: keep the stored value exactly, including a stored 0.
    duration_step: numberToText(row.duration_step),
    fixed_durations: (row.fixed_durations ?? []).map(String),
    max_reference_images: numberToText(row.max_reference_images),
    max_reference_videos: numberToText(row.max_reference_videos),
    max_reference_audios: numberToText(row.max_reference_audios),
    supports_auto_duration: Boolean(row.supports_auto_duration),
    supports_audio: Boolean(row.supports_audio),
    request_contract_template:
      template?.id ?? MODEL_CAPABILITY_CUSTOM_TEMPLATE_ID,
    request_contract_json:
      Object.keys(contract).length > 0 ? JSON.stringify(contract, null, 2) : '',
    billing_basis: row.billing_basis ?? '',
    billing_note: row.billing_note ?? '',
    reference_video_billing: isModelCapabilityReferenceVideoBilling(
      referenceVideoBilling
    )
      ? referenceVideoBilling
      : '',
    verification: (row.verification ?? [])
      .filter((entry) => isModelCapabilityInputMode(entry.input_mode))
      .map(verificationRowToForm),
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
  values: CapabilityFormValues,
  options: { isNew?: boolean } = {}
): ModelCapabilityInput {
  const kind = getModelCapabilityKindForResourcePool(
    values.resource_pool,
    values.kind
  )
  const isVideo = kind === 'video'
  const matchedTemplate =
    options.isNew === true
      ? matchNewRequestContract(values.model_name, kind)
      : undefined
  const contract = matchedTemplate
    ? matchedTemplate.build()
    : (parseRequestContract(values.request_contract_json) ?? {})
  const inputModes = normalizeList(values.input_modes).filter(
    isModelCapabilityInputMode
  )
  const aspectRatios = normalizeList(values.aspect_ratios)
  const resolutions = normalizeList(values.resolutions)

  const payload: ModelCapabilityInput = {
    model_name: values.model_name.trim(),
    resource_pool: values.resource_pool.trim(),
    kind,
    input_modes: inputModes,
    aspect_ratios: aspectRatios,
    resolutions: resolutions,
    fixed_durations: isVideo
      ? values.fixed_durations
          .map((value) => Number(value.trim()))
          .filter(
            (value) =>
              Number.isFinite(value) && value >= 0 && Number.isInteger(value)
          )
      : [],
    max_reference_audios: isVideo
      ? (optionalNumber(values.max_reference_audios) ?? 0)
      : 0,
    supports_auto_duration: isVideo ? values.supports_auto_duration : false,
    // Hidden legacy switch: new rows start false and stored values survive.
    supports_audio: values.supports_audio,
    request_contract: contract,
    billing_basis: values.billing_basis.trim(),
    billing_note: values.billing_note,
    verification: pruneVerificationRows(values.verification, {
      input_modes: inputModes,
      aspect_ratios: aspectRatios,
      resolutions: resolutions,
    }).map((row) => ({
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

  const maxReferenceImages = optionalNumber(values.max_reference_images)
  if (maxReferenceImages !== undefined) {
    payload.max_reference_images = maxReferenceImages
  }

  // Hidden field: a stored 0 is a real "no step" value and must survive an
  // edit instead of being dropped as empty.
  const durationStep = optionalNumber(values.duration_step)
  if (durationStep !== undefined) {
    payload.duration_step = durationStep
  }

  if (isVideo) {
    const durationMin = optionalNumber(values.duration_min)
    const durationMax = optionalNumber(values.duration_max)
    const maxReferenceVideos = optionalNumber(values.max_reference_videos)
    if (durationMin !== undefined) payload.duration_min = durationMin
    if (durationMax !== undefined) payload.duration_max = durationMax
    if (maxReferenceVideos !== undefined) {
      payload.max_reference_videos = maxReferenceVideos
    }
    const referenceVideoBilling = values.reference_video_billing.trim()
    if (isModelCapabilityReferenceVideoBilling(referenceVideoBilling)) {
      payload.reference_video_billing = referenceVideoBilling
    }
  }

  return payload
}
