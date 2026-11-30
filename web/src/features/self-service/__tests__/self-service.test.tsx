/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

import { SelfServiceAdmin } from '../admin'
import * as selfServiceApi from '../api'
import { SelfService } from '../index'
import type {
  SelfServiceAdminData,
  SelfServiceCheckResult,
  SelfServiceSelfInfo,
} from '../types'

const config = {
  enabled: true,
  lookback_hours: 24,
  max_refunds_per_claim: 10,
  daily_refund_limit: 10,
  display_limit: 10,
  refund_percent: 100,
  exclude_models: 'gpt-image,dall-e',
  scan_limit: 200,
}

const info: SelfServiceSelfInfo = {
  enabled: true,
  user_id: 7,
  username: 'test-user',
  current_group: 'standard',
  quota: 3_000_000,
  used_quota: 2_000_000,
  total_quota: 5_000_000,
  total_refunded_quota: 500_000,
  config,
  upgrade_offer: {
    rule_id: 9,
    target_group: 'premium',
    description: 'Eligible tier',
    threshold_quota: 4_000_000,
  },
  upgrade_rules: [
    {
      id: 9,
      threshold_quota: 4_000_000,
      target_group: 'premium',
      description: 'Eligible tier',
      enabled: true,
      created_at: 1,
      updated_at: 1,
    },
  ],
}

const checkResult: SelfServiceCheckResult = {
  ...info,
  scanned_count: 2,
  candidate_count: 2,
  new_candidate_count: 1,
  refunded_count: 1,
  refunded_quota: 125_000,
  remaining_daily: 9,
  records: [
    {
      log_id: 11,
      created_at: 1_700_000_000,
      model_name: 'test-model',
      quota: 125_000,
      refunded_quota: 125_000,
      request_id: 'req-11',
      status: 'fixed',
    },
  ],
  message: 'Empty output records were found and refunded',
}

const adminData: SelfServiceAdminData = {
  config,
  rules: info.upgrade_rules,
  stats: {
    today_refunds: 2,
    today_refund_quota: 125_000,
    total_refunds: 7,
    total_upgrades: 3,
  },
}

let client: QueryClient

function Wrapper(props: { children: ReactNode }) {
  return (
    <QueryClientProvider client={client}>{props.children}</QueryClientProvider>
  )
}

beforeEach(() => {
  client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  vi.spyOn(selfServiceApi, 'getSelfServiceInfo').mockResolvedValue({
    success: true,
    message: '',
    data: info,
  })
  vi.spyOn(selfServiceApi, 'checkSelfService').mockResolvedValue({
    success: true,
    message: '',
    data: checkResult,
  })
  vi.spyOn(selfServiceApi, 'upgradeSelfServiceGroup').mockResolvedValue({
    success: true,
    message: '',
    data: { current_group: 'premium' },
  })
  vi.spyOn(selfServiceApi, 'getSelfServiceAdminConfig').mockResolvedValue({
    success: true,
    message: '',
    data: adminData,
  })
  vi.spyOn(selfServiceApi, 'getSelfServiceClaimAttempts').mockResolvedValue({
    success: true,
    message: '',
    data: { page: 1, page_size: 20, total: 0, items: [] },
  })
  vi.spyOn(selfServiceApi, 'getSelfServiceRefundHistories').mockResolvedValue({
    success: true,
    message: '',
    data: { page: 1, page_size: 20, total: 0, items: [] },
  })
  vi.spyOn(selfServiceApi, 'getSelfServiceUpgradeHistories').mockResolvedValue({
    success: true,
    message: '',
    data: { page: 1, page_size: 20, total: 0, items: [] },
  })
  vi.spyOn(selfServiceApi, 'updateSelfServiceConfig').mockImplementation(
    async (next) => ({ success: true, message: '', data: next })
  )
  vi.spyOn(selfServiceApi, 'updateSelfServiceRules').mockResolvedValue({
    success: true,
    message: '',
    data: info.upgrade_rules,
  })
})

afterEach(() => {
  client.clear()
  vi.restoreAllMocks()
})

describe('self-service page', () => {
  test('checks empty-output charges and displays the refunded record', async () => {
    const user = userEvent.setup()
    render(<SelfService />, { wrapper: Wrapper })

    expect(await screen.findByText('standard')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Check and refund' }))

    expect(await screen.findByText('test-model')).toBeInTheDocument()
    expect(screen.getByText('Processed')).toBeInTheDocument()
    expect(screen.getByText('Refunded records')).toBeInTheDocument()
    expect(selfServiceApi.checkSelfService).toHaveBeenCalledOnce()
  })

  test('offers the eligible group upgrade and submits it', async () => {
    const user = userEvent.setup()
    render(<SelfService />, { wrapper: Wrapper })
    await screen.findByText('standard')

    await user.click(screen.getByRole('button', { name: 'Upgrade' }))

    await waitFor(() =>
      expect(selfServiceApi.upgradeSelfServiceGroup).toHaveBeenCalledOnce()
    )
  })
})

describe('self-service administration', () => {
  test('saves the enabled state from the settings form', async () => {
    const user = userEvent.setup()
    render(<SelfServiceAdmin />, { wrapper: Wrapper })
    const toggle = await screen.findByRole('switch', {
      name: 'Enable Self-Service',
    })
    await user.click(toggle)
    await user.click(screen.getByRole('button', { name: 'Save Settings' }))

    await waitFor(() => {
      expect(selfServiceApi.updateSelfServiceConfig).toHaveBeenCalled()
      expect(
        vi.mocked(selfServiceApi.updateSelfServiceConfig).mock.calls[0]?.[0]
      ).toEqual({
        ...config,
        enabled: false,
      })
    })
  })

  test('shows history sections and switches between tabs', async () => {
    const user = userEvent.setup()
    render(<SelfServiceAdmin />, { wrapper: Wrapper })
    const historyCard = await screen.findByText('Self-Service History')
    const card = historyCard.closest('[data-slot="card"]')
    expect(card).not.toBeNull()
    expect(
      within(card as HTMLElement).getByText('No records to display')
    ).toBeInTheDocument()

    await user.click(
      within(card as HTMLElement).getByRole('tab', { name: 'Refunds' })
    )
    expect(selfServiceApi.getSelfServiceRefundHistories).toHaveBeenCalledOnce()
  })
})
