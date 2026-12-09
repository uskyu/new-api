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
