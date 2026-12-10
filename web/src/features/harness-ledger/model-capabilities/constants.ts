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
import type { StatusVariant } from '@/components/status-badge'

import type { CapabilityVerificationStatus } from './types'

export const DEFAULT_MODEL_CAPABILITIES_PAGE_SIZE = 20

export const MODEL_CAPABILITIES_QUERY_KEY = [
  'harness',
  'model-capabilities',
] as const

// kind is the media category the backend normalizes; text/audio/multimodal
// values are rejected.
export const MODEL_CAPABILITY_KIND_OPTIONS = ['video', 'image'] as const

export const MODEL_CAPABILITY_VIDEO_INPUT_MODE_OPTIONS = [
  'text_to_video',
  'first_frame',
  'last_frame',
  'reference_image',
  'reference_video',
  'first_last_frame',
  'video_edit',
] as const

export const MODEL_CAPABILITY_IMAGE_INPUT_MODE_OPTIONS = [
  'text_to_image',
  'image_edit',
  'reference_image',
] as const

// The union stays in the backend enum order so the form schema accepts every
// value the API can return, including legacy rows whose mode would not be
// offered for the current kind.
export const MODEL_CAPABILITY_INPUT_MODE_OPTIONS = [
  'text_to_video',
  'first_frame',
  'last_frame',
  'reference_image',
  'reference_video',
  'first_last_frame',
  'text_to_image',
  'image_edit',
  'video_edit',
] as const

export const MODEL_CAPABILITY_BILLING_BASIS_OPTIONS = [
  'billing_second',
  'per_request',
  'per_image',
  'token',
] as const

export const MODEL_CAPABILITY_RESOURCE_POOL_OPTIONS = [
  'video',
  'image',
  'plan',
] as const

export const MODEL_CAPABILITY_REFERENCE_VIDEO_BILLING_OPTIONS = [
  'none',
  'additive_ceil',
  'separate_reference_price',
  'conditional_io',
  'unknown',
] as const

export const MODEL_CAPABILITY_VERIFICATION_STATUS_VALUES: CapabilityVerificationStatus[] =
  ['verified', 'declared', 'unknown']

export const MODEL_CAPABILITY_KIND_LABEL_KEYS: Record<string, string> = {
  video: 'Video',
  image: 'Image',
}

export const MODEL_CAPABILITY_INPUT_MODE_LABEL_KEYS: Record<string, string> = {
  text_to_video: 'Text to video',
  first_frame: 'First frame',
  last_frame: 'Last frame',
  reference_image: 'Reference image',
  reference_video: 'Reference video',
  first_last_frame: 'First-last frame',
  text_to_image: 'Text to image',
  image_edit: 'Image edit',
  video_edit: 'Video edit',
}

export const MODEL_CAPABILITY_BILLING_BASIS_LABEL_KEYS: Record<string, string> =
  {
    billing_second: 'Billing second',
    per_request: 'Per request',
    per_image: 'Per image',
    token: 'Token',
  }

export const MODEL_CAPABILITY_REFERENCE_VIDEO_BILLING_LABEL_KEYS: Record<
  string,
  string
> = {
  none: 'No reference-video billing',
  additive_ceil: 'Additive ceiling',
  separate_reference_price: 'Two-stage reference billing',
  conditional_io: 'Conditional input/output billing',
  unknown: 'Unknown',
}

export const MODEL_CAPABILITY_VERIFICATION_PRESENTATION: Record<
  CapabilityVerificationStatus,
  { labelKey: string; variant: StatusVariant }
> = {
  verified: { labelKey: 'Verified', variant: 'success' },
  declared: { labelKey: 'Declared', variant: 'warning' },
  unknown: { labelKey: 'Unknown', variant: 'neutral' },
}

export function isModelCapabilityInputMode(value: string): boolean {
  return MODEL_CAPABILITY_INPUT_MODE_OPTIONS.includes(
    value as (typeof MODEL_CAPABILITY_INPUT_MODE_OPTIONS)[number]
  )
}

export function getModelCapabilityInputModeOptions(
  kind: string | null | undefined
): string[] {
  if (kind === 'image') {
    return [...MODEL_CAPABILITY_IMAGE_INPUT_MODE_OPTIONS]
  }
  return [...MODEL_CAPABILITY_VIDEO_INPUT_MODE_OPTIONS]
}

// The admin contract derives kind from the resource pool: image is the only
// pool that publishes image media, while video and plan both publish video.
// An unknown legacy pool keeps the row's stored kind when it is still valid.
export function getModelCapabilityKindForResourcePool(
  resourcePool: string | null | undefined,
  fallbackKind: string | null | undefined = 'video'
): 'video' | 'image' {
  switch (resourcePool?.trim().toLowerCase()) {
    case 'image':
      return 'image'
    case 'video':
    case 'plan':
      return 'video'
    default:
      return fallbackKind === 'image' ? 'image' : 'video'
  }
}

export function isModelCapabilityReferenceVideoBilling(value: string): boolean {
  return MODEL_CAPABILITY_REFERENCE_VIDEO_BILLING_OPTIONS.includes(
    value as (typeof MODEL_CAPABILITY_REFERENCE_VIDEO_BILLING_OPTIONS)[number]
  )
}
