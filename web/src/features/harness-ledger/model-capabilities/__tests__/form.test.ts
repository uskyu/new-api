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
import { describe, expect, it } from 'vitest'

import {
  capabilityFormSchema,
  formValuesToModelCapabilityInput,
  modelCapabilityToFormValues,
} from '../lib/form'
import { findRequestContractTemplate } from '../lib/request-contract-templates'
import type { ModelCapabilityRow } from '../types'

function videoRow(
  overrides: Partial<ModelCapabilityRow> = {}
): ModelCapabilityRow {
  return {
    id: 1,
    model_name: 'seedance-1.0',
    resource_pool: 'video',
    kind: 'video',
    duration_min: 0,
    duration_max: 0,
    duration_step: 0,
    fixed_durations: [],
    ...overrides,
  }
}

describe('model capability form duration step', () => {
  it('treats a stored zero step as unset so seed rows pass validation', () => {
    const values = modelCapabilityToFormValues(videoRow({ duration_step: 0 }))

    expect(values.duration_step).toBe('')
    expect(capabilityFormSchema.safeParse(values).success).toBe(true)
  })

  it('keeps a positive stored step and submits it as a number', () => {
    const values = modelCapabilityToFormValues(videoRow({ duration_step: 5 }))

    expect(values.duration_step).toBe('5')
    expect(formValuesToModelCapabilityInput(values).duration_step).toBe(5)
  })

  it('omits duration_step from the payload when it is unset', () => {
    const values = modelCapabilityToFormValues(videoRow({ duration_step: 0 }))
    const input = formValuesToModelCapabilityInput(values)

    expect('duration_step' in input).toBe(false)
  })
})

describe('model capability form kind filtering', () => {
  it('omits video-only fields from an image payload', () => {
    const values = modelCapabilityToFormValues(
      videoRow({
        kind: 'image',
        resource_pool: 'image',
        duration_min: 5,
        duration_max: 10,
        duration_step: 5,
        fixed_durations: [4, 8],
        max_reference_videos: 2,
        reference_video_billing: 'none',
      })
    )
    const input = formValuesToModelCapabilityInput(values)

    expect('duration_min' in input).toBe(false)
    expect('duration_max' in input).toBe(false)
    expect('duration_step' in input).toBe(false)
    expect('max_reference_videos' in input).toBe(false)
    expect('reference_video_billing' in input).toBe(false)
    expect(input.fixed_durations).toEqual([])
    expect(input.supports_audio).toBe(false)
  })

  it('keeps reference-video billing for video rows without sending frame booleans', () => {
    const values = modelCapabilityToFormValues(
      videoRow({ reference_video_billing: 'separate_reference_price' })
    )
    const input = formValuesToModelCapabilityInput(values)

    expect(input.reference_video_billing).toBe('separate_reference_price')
    expect('supports_first_frame' in input).toBe(false)
    expect('supports_last_frame' in input).toBe(false)
  })
})

describe('request contract templates', () => {
  it('selects a template from the stored contract name', () => {
    const values = modelCapabilityToFormValues(
      videoRow({
        request_contract: {
          name: 'openai_video_v1',
          endpoint: '/v1/videos',
        },
      })
    )

    expect(values.request_contract_template).toBe('openai_video_v1')
    expect(values.request_contract_json).toContain('"endpoint": "/v1/videos"')
  })

  it('falls back to a custom template while preserving unknown JSON', () => {
    const values = modelCapabilityToFormValues(
      videoRow({
        request_contract: {
          name: 'vendor_private_contract',
          endpoint: '/vendor/generate',
        },
      })
    )

    expect(values.request_contract_template).toBe('custom')
    expect(values.request_contract_json).toContain('/vendor/generate')
  })

  it('keeps the seed fields for the Omni video template', () => {
    const template = findRequestContractTemplate('openai_video_omni_v1')

    expect(template?.build()).toMatchObject({
      name: 'openai_video_omni_v1',
      endpoint: '/v1/videos',
      image_field: 'image_with_roles',
      image_aliases: ['images'],
      aspect_ratio_field: 'aspect_ratio',
      size_field: 'size',
      seconds_field: null,
    })
  })
})
