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
import { isRedirect } from '@tanstack/react-router'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { Route as LegacyRoutingIndexRoute } from '@/routes/_authenticated/system-settings/intelligent-routing'
import { Route as LegacyRoutingSectionRoute } from '@/routes/_authenticated/system-settings/intelligent-routing/$section'

import { IntelligentRoutingPage, type IntelligentRoutingSection } from '..'

vi.mock('@/lib/api', () => ({ api: { get: vi.fn(), put: vi.fn() } }))
vi.mock('@/lib/handle-server-error', () => ({ handleServerError: vi.fn() }))

function mockGet(routing: unknown) {
  vi.mocked(api.get).mockImplementation(
    async () => ({ data: { success: true, data: routing } }) as never
  )
}
afterEach(cleanup)

function renderPage(section: IntelligentRoutingSection = 'resource-pools') {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <IntelligentRoutingPage section={section} />
    </QueryClientProvider>
  )
}

describe('intelligent routing management', () => {
  it('saves resource pool channel selection and order without pool pricing fields', async () => {
    mockGet({
      groups: [
        {
          id: 'pool',
          name: 'Pool',
          channel_order: [11],
        },
      ],
      channels: [
        {
          id: 11,
          name: 'Alpha',
          status: 1,
          models: ['m-a'],
          priority: 0,
          enabled_cost_groups: { default: ['m-a'], economy: ['m-a'] },
          enabled_groups: [{ id: 'vip', label: 'VIP group' }],
        },
        {
          id: 12,
          name: 'Beta',
          status: 1,
          models: ['m-b'],
          priority: 1,
          enabled_cost_groups: { default: ['m-b'], economy: ['m-b'] },
          enabled_groups: [],
        },
      ],
    })
    vi.mocked(api.put).mockResolvedValue({ data: { success: true, data: {} } })
    const user = userEvent.setup()
    renderPage('resource-pools')
    expect(
      await screen.findByRole('heading', { name: 'Resource pool groups' })
    ).toBeVisible()
    await user.click(await screen.findByRole('button', { name: 'Edit' }))
    expect(
      screen.queryByLabelText('Discount percentage')
    ).not.toBeInTheDocument()
    expect(
      screen.queryByLabelText('Tax rate percentage')
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('combobox', { name: 'Cost group' })
    ).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Move Alpha down' }))
    await user.click(screen.getByRole('checkbox', { name: /Beta/ }))
    await user.click(
      screen.getByRole('button', { name: 'Add or update group' })
    )
    await user.click(screen.getByRole('button', { name: 'Move Alpha down' }))
    await user.click(screen.getByRole('button', { name: 'Save changes' }))
    expect(api.put).toHaveBeenCalledWith('/api/intelligent-routing', {
      groups: [
        {
          id: 'pool',
          name: 'Pool',
          channel_order: [12, 11],
        },
      ],
      pricing_group_order: [],
    })
  })

  it('confirms deletion before removing a resource pool group', async () => {
    mockGet({
      groups: [
        {
          id: 'pool',
          name: 'Pool',
          channel_order: [],
        },
      ],
      channels: [],
    })
    const user = userEvent.setup()
    renderPage('resource-pools')
    await user.click(await screen.findByRole('button', { name: /^Delete$/ }))
    expect(await screen.findByRole('alertdialog')).toBeVisible()
    await user.click(screen.getByRole('button', { name: /^Delete$/ }))
    expect(
      screen.queryByRole('heading', { name: /Pool/ })
    ).not.toBeInTheDocument()
  })
})

describe('opt-in pricing group order', () => {
  it('saves only checked groups in the configured order', async () => {
    mockGet({
      groups: [],
      pricing_group_order: ['vip'],
      pricing_group_options: [
        { id: 'vip', name: 'VIP', ratio: 0.8 },
        { id: 'supplier', name: 'Supplier', ratio: 0.7 },
      ],
      channels: [
        {
          id: 11,
          name: 'Alpha',
          models: ['model'],
          status: 1,
          priority: 0,
          enabled_groups: [],
        },
      ],
    })
    vi.mocked(api.put).mockResolvedValue({ data: { success: true, data: {} } })
    const user = userEvent.setup()
    renderPage('pricing-groups')
    await user.click(await screen.findByRole('checkbox', { name: /Supplier/ }))
    await user.click(
      screen.getByRole('button', { name: 'Move pricing group supplier up' })
    )
    await user.click(screen.getByRole('button', { name: 'Save changes' }))
    expect(api.put).toHaveBeenCalledWith('/api/intelligent-routing', {
      groups: [],
      pricing_group_order: ['supplier', 'vip'],
    })
  })
})

describe('legacy intelligent routing URLs', () => {
  function redirectTarget(run: () => void): string | undefined {
    try {
      run()
    } catch (error) {
      if (isRedirect(error)) return error.options.to
    }
    return undefined
  }

  it('redirects bookmarked system-settings URLs into the ledger workspace', () => {
    expect(
      redirectTarget(() =>
        LegacyRoutingIndexRoute.options.beforeLoad?.({
          location: { pathname: '/system-settings/intelligent-routing' },
        } as never)
      )
    ).toBe('/harness-ledger/resource-pools')

    expect(
      redirectTarget(() =>
        LegacyRoutingSectionRoute.options.beforeLoad?.({
          params: { section: 'resource-pools' },
        } as never)
      )
    ).toBe('/harness-ledger/resource-pools')

    expect(
      redirectTarget(() =>
        LegacyRoutingSectionRoute.options.beforeLoad?.({
          params: { section: 'pricing-groups' },
        } as never)
      )
    ).toBe('/harness-ledger/pricing-groups')
  })
})
