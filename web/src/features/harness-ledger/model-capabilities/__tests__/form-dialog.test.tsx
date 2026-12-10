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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { CapabilityFormDialog } from '../components/capability-form-dialog'
import type { ModelCapabilityRow } from '../types'

function capabilityRow(
  overrides: Partial<ModelCapabilityRow> = {}
): ModelCapabilityRow {
  return {
    id: 1,
    model_name: 'image-model',
    resource_pool: 'image',
    kind: 'image',
    input_modes: ['text_to_image'],
    aspect_ratios: ['1:1'],
    resolutions: ['1K'],
    duration_min: 0,
    duration_max: 0,
    duration_step: 0,
    fixed_durations: [],
    max_reference_images: 0,
    max_reference_videos: 0,
    ...overrides,
  }
}

function renderDialog(row: ModelCapabilityRow) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <CapabilityFormDialog open onOpenChange={() => undefined} row={row} />
    </QueryClientProvider>
  )
}

describe('model capability form dialog', () => {
  it('hides video-only fields for an image row', async () => {
    renderDialog(capabilityRow())

    expect(await screen.findByText('Maximum reference images')).toBeVisible()
    expect(
      screen.queryByText('Maximum reference videos')
    ).not.toBeInTheDocument()
    expect(
      screen.queryByText('Reference video billing')
    ).not.toBeInTheDocument()
    expect(screen.queryByText('Supports audio')).not.toBeInTheDocument()
    expect(
      screen.getByText(
        'First frame and last frame support are derived from the selected input modes.'
      )
    ).toBeVisible()
  })

  it('shows video-only controls for a video row', async () => {
    renderDialog(
      capabilityRow({
        model_name: 'video-model',
        resource_pool: 'video',
        kind: 'video',
        input_modes: ['text_to_video'],
        max_reference_images: 2,
        max_reference_videos: 2,
      })
    )

    expect(await screen.findByText('Reference video billing')).toBeVisible()
    expect(screen.getByText('Supports audio')).toBeVisible()
    expect(screen.getByText('Maximum reference videos')).toBeVisible()
  })

  it('keeps internal fields collapsed until the section is opened', async () => {
    renderDialog(capabilityRow({ internal_vendor: 'hidden vendor' }))

    expect(await screen.findByText('Internal fields')).toBeVisible()
    expect(screen.queryByText('Internal vendor')).not.toBeInTheDocument()

    await userEvent.click(screen.getByText('Internal fields'))

    expect(await screen.findByText('Internal vendor')).toBeVisible()
  })
})
