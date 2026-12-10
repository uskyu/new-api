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
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { CapabilityFormDialog } from '../components/capability-form-dialog'
import type { ModelCapabilityRow } from '../types'

const api = vi.hoisted(() => ({
  createModelCapability: vi.fn(),
  updateModelCapability: vi.fn(),
}))

vi.mock('../api', () => api)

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

function renderDialog(row: ModelCapabilityRow | null) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <CapabilityFormDialog open onOpenChange={() => undefined} row={row} />
    </QueryClientProvider>
  )
}

async function selectResourcePool(pool: 'video' | 'image' | 'plan') {
  const user = userEvent.setup()
  await user.click(screen.getByRole('combobox', { name: /Resource pool/ }))
  await user.click(screen.getByRole('option', { name: pool }))
}

beforeEach(() => {
  api.createModelCapability.mockReset()
  api.updateModelCapability.mockReset()
  api.createModelCapability.mockResolvedValue({ success: true, data: {} })
  api.updateModelCapability.mockResolvedValue({ success: true, data: {} })
})

describe('model capability form dialog layout', () => {
  it('derives the type from the pool and hides video-only controls for an image row', async () => {
    renderDialog(capabilityRow())

    const type = await screen.findByRole('textbox', { name: /^Type/ })
    expect(type).toHaveValue('Image')
    expect(type).toHaveAttribute('readonly')

    // The only selector left is the resource pool: Type is not editable.
    expect(screen.getAllByRole('combobox')).toHaveLength(1)
    expect(screen.getByText('Maximum reference images')).toBeVisible()
    expect(
      screen.queryByText('Maximum reference videos')
    ).not.toBeInTheDocument()
    expect(
      screen.queryByText('Maximum reference audios')
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('switch', { name: /Automatic duration/ })
    ).not.toBeInTheDocument()
    expect(screen.queryByText('Generation limits')).not.toBeInTheDocument()
    expect(
      screen.getByText(
        'First frame and last frame support are derived from the selected input modes.'
      )
    ).toBeVisible()
  })

  it('shows automatic duration and the audio limit only for a video row', async () => {
    renderDialog(
      capabilityRow({
        model_name: 'video-model',
        resource_pool: 'video',
        kind: 'video',
        input_modes: ['text_to_video'],
      })
    )

    expect(
      await screen.findByRole('switch', { name: /Automatic duration/ })
    ).toBeVisible()
    expect(
      screen.getByText(
        'The provider accepts seconds=-1 and chooses the duration automatically.'
      )
    ).toBeVisible()
    expect(screen.getByText('Maximum reference videos')).toBeVisible()
    expect(screen.getByText('Maximum reference audios')).toBeVisible()
  })

  it('does not render the retired billing, verification, contract and internal sections', async () => {
    renderDialog(capabilityRow({ verification: [] }))

    expect(await screen.findByText('Reference limits')).toBeVisible()
    expect(screen.queryByText('Billing metadata')).not.toBeInTheDocument()
    expect(screen.queryByText('Verification')).not.toBeInTheDocument()
    expect(screen.queryByText('Request protocol')).not.toBeInTheDocument()
    expect(screen.queryByText('Internal fields')).not.toBeInTheDocument()
  })

  it('switches kind and clears video-only values when the pool changes to image', async () => {
    renderDialog(
      capabilityRow({
        model_name: 'video-model',
        resource_pool: 'video',
        kind: 'video',
        input_modes: ['text_to_video'],
        duration_min: 4,
        duration_max: 12,
        max_reference_videos: 3,
        max_reference_audios: 2,
        supports_auto_duration: true,
      })
    )

    expect(await screen.findByText('Generation limits')).toBeVisible()

    await selectResourcePool('image')

    expect(screen.getByRole('textbox', { name: /^Type/ })).toHaveValue('Image')
    expect(screen.queryByText('Generation limits')).not.toBeInTheDocument()
    expect(
      screen.queryByText('Maximum reference videos')
    ).not.toBeInTheDocument()
    expect(
      screen.queryByText('Maximum reference audios')
    ).not.toBeInTheDocument()
  })
})

describe('model capability form dialog payload', () => {
  it('sends the audio limit and automatic duration for a video row', async () => {
    renderDialog(
      capabilityRow({
        model_name: 'video-model',
        resource_pool: 'video',
        kind: 'video',
        input_modes: ['text_to_video'],
        max_reference_audios: 3,
        supports_auto_duration: true,
      })
    )

    await userEvent.click(await screen.findByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(api.updateModelCapability).toHaveBeenCalledWith(
        1,
        expect.objectContaining({
          kind: 'video',
          max_reference_audios: 3,
          supports_auto_duration: true,
        })
      )
    )
  })

  it('forces the audio limit and automatic duration to zero and false for an image row', async () => {
    renderDialog(
      capabilityRow({
        kind: 'image',
        max_reference_audios: 4,
        supports_auto_duration: true,
      })
    )

    await userEvent.click(await screen.findByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(api.updateModelCapability).toHaveBeenCalledWith(
        1,
        expect.objectContaining({
          kind: 'image',
          max_reference_audios: 0,
          supports_auto_duration: false,
        })
      )
    )
  })

  it('preserves hidden billing, verification, contract and internal values', async () => {
    renderDialog(
      capabilityRow({
        model_name: 'video-model',
        resource_pool: 'video',
        kind: 'video',
        input_modes: ['text_to_video'],
        aspect_ratios: ['16:9'],
        resolutions: ['720p'],
        billing_basis: 'billing_second',
        billing_note: 'billing note',
        reference_video_billing: 'additive_ceil',
        request_contract: { name: 'vendor_private_contract' },
        internal_vendor: 'vendor-a',
        internal_cost: '1.25',
        internal_note: 'internal note',
        source: 'docs',
        supports_audio: true,
        verification: [
          {
            input_mode: 'text_to_video',
            aspect_ratio: '16:9',
            resolution: '720p',
            status: 'declared',
            evidence_request_id: '',
            note: 'kept',
          },
        ],
      })
    )

    await userEvent.click(await screen.findByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(api.updateModelCapability).toHaveBeenCalledWith(
        1,
        expect.objectContaining({
          billing_basis: 'billing_second',
          billing_note: 'billing note',
          reference_video_billing: 'additive_ceil',
          request_contract: { name: 'vendor_private_contract' },
          internal_vendor: 'vendor-a',
          internal_cost: '1.25',
          internal_note: 'internal note',
          source: 'docs',
          supports_audio: true,
          verification: [
            expect.objectContaining({
              input_mode: 'text_to_video',
              status: 'declared',
            }),
          ],
        })
      )
    )
  })

  it('saves fixed durations added while the list is empty', async () => {
    renderDialog(
      capabilityRow({
        model_name: 'video-model',
        resource_pool: 'video',
        kind: 'video',
        input_modes: ['text_to_video'],
        fixed_durations: [],
      })
    )

    const input = await screen.findByPlaceholderText('e.g. 4, 8, 12')
    await userEvent.type(input, '4{Enter}')

    expect(screen.getByText('4')).toBeVisible()

    await userEvent.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(api.updateModelCapability).toHaveBeenCalledWith(
        1,
        expect.objectContaining({ fixed_durations: [4] })
      )
    )
  })
})

describe('model capability form dialog request contract', () => {
  it('auto-matches the Gemini image contract for a new Nano Banana row', async () => {
    renderDialog(null)

    await userEvent.type(
      await screen.findByRole('textbox', { name: /Model ID/ }),
      'Nano Banana 2.1 1K'
    )
    await selectResourcePool('image')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(api.createModelCapability).toHaveBeenCalledWith(
        expect.objectContaining({
          model_name: 'Nano Banana 2.1 1K',
          kind: 'image',
          request_contract: expect.objectContaining({
            name: 'gemini_image_v1',
          }),
        })
      )
    )
  })

  it('defaults a new video row to the standard video contract', async () => {
    renderDialog(null)

    await userEvent.type(
      await screen.findByRole('textbox', { name: /Model ID/ }),
      'seedance-new'
    )
    await selectResourcePool('video')
    await userEvent.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(api.createModelCapability).toHaveBeenCalledWith(
        expect.objectContaining({
          kind: 'video',
          request_contract: expect.objectContaining({
            name: 'openai_video_v1',
          }),
        })
      )
    )
  })

  it('keeps an existing row contract unchanged', async () => {
    renderDialog(
      capabilityRow({
        model_name: 'Nano Banana 2.1 1K',
        request_contract: {
          name: 'vendor_private_contract',
          endpoint: '/vendor/generate',
        },
      })
    )

    await userEvent.click(await screen.findByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(api.updateModelCapability).toHaveBeenCalledWith(
        1,
        expect.objectContaining({
          request_contract: {
            name: 'vendor_private_contract',
            endpoint: '/vendor/generate',
          },
        })
      )
    )
  })

  it('shows the protocol hint when a new image model matches no contract', async () => {
    renderDialog(null)

    await userEvent.type(
      await screen.findByRole('textbox', { name: /Model ID/ }),
      'vendor-image-model'
    )
    await selectResourcePool('image')

    expect(
      await screen.findByText(
        'Protocol not matched; R&D must supply it after saving'
      )
    ).toBeVisible()
  })
})
