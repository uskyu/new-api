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

import { seedModelCapabilities } from '../api'
import { CapabilityImportDialog } from '../components/capability-import-dialog'

vi.mock('../api', () => ({
  importModelCapabilities: vi.fn(),
  seedModelCapabilities: vi.fn(),
}))

function renderDialog() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <CapabilityImportDialog open onOpenChange={() => undefined} />
    </QueryClientProvider>
  )
}

describe('capability import dialog seed action', () => {
  beforeEach(() => {
    vi.mocked(seedModelCapabilities).mockReset()
  })

  it('imports the built-in seed without overwrite and shows the result counts and errors', async () => {
    vi.mocked(seedModelCapabilities).mockResolvedValue({
      success: true,
      data: {
        created: 2,
        updated: 1,
        skipped: 3,
        errors: [
          {
            index: 4,
            model_name: 'bad-model',
            resource_pool: 'video',
            message: 'kind must be video or image',
          },
        ],
      },
    })
    renderDialog()

    await userEvent.click(
      screen.getByRole('button', { name: 'Import built-in seed' })
    )

    await waitFor(() =>
      expect(seedModelCapabilities).toHaveBeenCalledWith(false)
    )
    expect(screen.getByText('Created').parentElement).toHaveTextContent('2')
    expect(screen.getByText('Updated').parentElement).toHaveTextContent('1')
    expect(screen.getByText('Skipped').parentElement).toHaveTextContent('3')
    expect(
      screen.getByText('#4 bad-model (video) kind must be video or image')
    ).toBeInTheDocument()
  })

  it('disables the seed action while overwrite mode is enabled', async () => {
    renderDialog()

    await userEvent.click(screen.getByRole('switch'))

    expect(
      screen.getByRole('button', { name: 'Import built-in seed' })
    ).toBeDisabled()
    expect(
      screen.getByText(
        'Built-in seed import is unavailable while overwrite is enabled because it always skips existing rows.'
      )
    ).toBeInTheDocument()
  })
})
