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
  DEFAULT_CAPABILITY_FORM_VALUES,
  applyResourcePoolToFormValues,
  capabilityFormSchema,
  formValuesToModelCapabilityInput,
  modelCapabilityToFormValues,
  type CapabilityFormValues,
} from '../lib/form'
import { matchNewRequestContract } from '../lib/request-contract-templates'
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

function inputRow(overrides: Partial<ModelCapabilityRow> = {}) {
  return videoRow({
    model_name: 'image-model',
    resource_pool: 'image',
    kind: 'image',
    ...overrides,
  })
}

function contractName(
  values: CapabilityFormValues,
  isNew: boolean
): unknown {
  return formValuesToModelCapabilityInput(values, { isNew }).request_contract
    .name
}

describe('model capability form duration step', () => {
  it('keeps a stored zero step in form state and sends it back unchanged', () => {
    const values = modelCapabilityToFormValues(videoRow({ duration_step: 0 }))

    expect(values.duration_step).toBe('0')
    expect(capabilityFormSchema.safeParse(values).success).toBe(true)
    expect(formValuesToModelCapabilityInput(values).duration_step).toBe(0)
  })

  it('keeps a positive stored step and submits it as a number', () => {
    const values = modelCapabilityToFormValues(videoRow({ duration_step: 5 }))

    expect(values.duration_step).toBe('5')
    expect(formValuesToModelCapabilityInput(values).duration_step).toBe(5)
  })

  it('defaults a new row step to 1', () => {
    expect(DEFAULT_CAPABILITY_FORM_VALUES.duration_step).toBe('1')
  })
})

describe('model capability form kind derivation', () => {
  it('derives video kind for video and plan pools', () => {
    for (const pool of ['video', 'plan']) {
      const values = modelCapabilityToFormValues(
        videoRow({ resource_pool: pool, kind: '' })
      )
      expect(values.kind).toBe('video')
      expect(formValuesToModelCapabilityInput(values).kind).toBe('video')
    }
  })

  it('derives image kind for the image pool regardless of stored kind', () => {
    const values = modelCapabilityToFormValues(
      inputRow({ kind: 'video', max_reference_audios: 3 })
    )
    const input = formValuesToModelCapabilityInput(values)

    expect(values.kind).toBe('image')
    expect(input.kind).toBe('image')
    // Image rows must not advertise video-only values even when they are stale.
    expect(input.max_reference_audios).toBe(0)
    expect(input.supports_auto_duration).toBe(false)
  })

  it('filters image input modes when the pool switches to image', () => {
    const values = modelCapabilityToFormValues(
      videoRow({ input_modes: ['text_to_video', 'reference_image'] })
    )
    const next = applyResourcePoolToFormValues(values, 'image')

    expect(next.kind).toBe('image')
    expect(next.input_modes).toEqual(['reference_image'])
    expect(next.duration_min).toBe('')
    expect(next.duration_max).toBe('')
    expect(next.fixed_durations).toEqual([])
    expect(next.max_reference_videos).toBe('')
    expect(next.max_reference_audios).toBe('')
    expect(next.supports_auto_duration).toBe(false)
  })
})

describe('model capability reference limits', () => {
  it('sends audio limit and auto duration for a video payload', () => {
    const values = modelCapabilityToFormValues(
      videoRow({
        max_reference_audios: 2,
        supports_auto_duration: true,
        input_modes: ['text_to_video'],
      })
    )
    const input = formValuesToModelCapabilityInput(values)

    expect(input.max_reference_audios).toBe(2)
    expect(input.supports_auto_duration).toBe(true)
  })

  it('sends 0 and false for an image payload', () => {
    const values = modelCapabilityToFormValues(
      inputRow({ max_reference_audios: 4, supports_auto_duration: true })
    )
    const input = formValuesToModelCapabilityInput(values)

    expect(input.max_reference_audios).toBe(0)
    expect(input.supports_auto_duration).toBe(false)
  })

  it('omits video-only limits from an image payload', () => {
    const values = modelCapabilityToFormValues(
      inputRow({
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
    // duration_step is a hidden field that keeps its stored value.
    expect(input.duration_step).toBe(5)
    expect('max_reference_videos' in input).toBe(false)
    expect('reference_video_billing' in input).toBe(false)
    expect(input.fixed_durations).toEqual([])
  })
})

describe('hidden capability fields', () => {
  it('returns hidden billing, verification, contract and internal values unchanged', () => {
    const storedContract = {
      name: 'vendor_private_contract',
      endpoint: '/vendor/generate',
    }
    const values = modelCapabilityToFormValues(
      videoRow({
        input_modes: ['text_to_video'],
        aspect_ratios: ['16:9'],
        resolutions: ['720p'],
        billing_basis: 'billing_second',
        billing_note: 'internal note',
        reference_video_billing: 'additive_ceil',
        request_contract: storedContract,
        internal_vendor: 'vendor-a',
        internal_cost: '1.25',
        internal_note: 'keep me',
        source: 'docs',
        verification: [
          {
            input_mode: 'text_to_video',
            aspect_ratio: '16:9',
            resolution: '720p',
            status: 'declared',
            evidence_request_id: '',
            note: 'declared by vendor',
          },
        ],
        supports_audio: true,
      })
    )
    const input = formValuesToModelCapabilityInput(values)

    expect(input.request_contract).toEqual(storedContract)
    expect(input.billing_basis).toBe('billing_second')
    expect(input.billing_note).toBe('internal note')
    expect(input.reference_video_billing).toBe('additive_ceil')
    expect(input.internal_vendor).toBe('vendor-a')
    expect(input.internal_cost).toBe('1.25')
    expect(input.internal_note).toBe('keep me')
    expect(input.source).toBe('docs')
    expect(input.verification).toEqual([
      {
        input_mode: 'text_to_video',
        aspect_ratio: '16:9',
        resolution: '720p',
        status: 'declared',
        evidence_request_id: '',
        note: 'declared by vendor',
      },
    ])
    expect(input.supports_audio).toBe(true)
  })

  it('drops hidden verification rows whose spec no longer matches', () => {
    const values = modelCapabilityToFormValues(
      videoRow({
        input_modes: ['text_to_video'],
        aspect_ratios: ['16:9'],
        verification: [
          {
            input_mode: 'text_to_video',
            aspect_ratio: '16:9',
            resolution: '',
            status: 'declared',
            evidence_request_id: '',
            note: '',
          },
          {
            input_mode: 'reference_image',
            aspect_ratio: '16:9',
            resolution: '',
            status: 'declared',
            evidence_request_id: '',
            note: '',
          },
        ],
      })
    )

    expect(formValuesToModelCapabilityInput(values).verification).toHaveLength(
      1
    )
  })
})

describe('new-row request contract matching', () => {
  it('matches the Gemini image contract for Nano Banana', () => {
    const values = modelCapabilityToFormValues(
      inputRow({ model_name: 'Nano Banana 2.1 1K', kind: '' })
    )

    expect(contractName(values, true)).toBe('gemini_image_v1')
  })

  it('matches the OpenAI image contract for gpt-image', () => {
    const values = modelCapabilityToFormValues(
      inputRow({ model_name: 'gpt-image-2.5-flare' })
    )

    expect(contractName(values, true)).toBe('openai_image_v1')
  })

  it('matches the MiniMax video contract for MiniMax-H3', () => {
    const values = modelCapabilityToFormValues(
      videoRow({ model_name: 'MiniMax-H3-1080p' })
    )

    expect(contractName(values, true)).toBe('openai_video_minimax_v1')
  })

  it('matches the Omni video contract for gemini-omni', () => {
    const values = modelCapabilityToFormValues(
      videoRow({ model_name: 'gemini-omni-720p' })
    )

    expect(contractName(values, true)).toBe('openai_video_omni_v1')
  })

  it('matches the video edit contract for names ending in -edit-second', () => {
    const values = modelCapabilityToFormValues(
      videoRow({ model_name: 'seedance-edit-second' })
    )

    expect(contractName(values, true)).toBe('openai_video_edit_v1')
  })

  it('falls back to the standard video contract for other video models', () => {
    const values = modelCapabilityToFormValues(
      videoRow({ model_name: 'seedance-1.0' })
    )

    expect(contractName(values, true)).toBe('openai_video_v1')
  })

  it('leaves an unknown image contract empty so R&D can supply it', () => {
    const values = modelCapabilityToFormValues(
      inputRow({ model_name: 'vendor-image-model' })
    )

    expect(matchNewRequestContract('vendor-image-model', 'image')).toBe(
      undefined
    )
    expect(formValuesToModelCapabilityInput(values, { isNew: true })
      .request_contract).toEqual({})
  })

  it('keeps an existing row contract exactly as stored', () => {
    const storedContract = {
      name: 'vendor_private_contract',
      endpoint: '/vendor/generate',
    }
    const values = modelCapabilityToFormValues(
      videoRow({
        model_name: 'Nano Banana 2.1 1K',
        resource_pool: 'image',
        kind: 'image',
        request_contract: storedContract,
      })
    )

    expect(
      formValuesToModelCapabilityInput(values).request_contract
    ).toEqual(storedContract)
  })
})
