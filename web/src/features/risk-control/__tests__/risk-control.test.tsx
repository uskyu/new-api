/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or (at your
option) any later version.
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import * as riskApi from '../api'
import { RiskControl } from '../index'
import type {
  RiskInviter,
  RiskInviteeGroups,
  RiskSharedIP,
  RiskUserDetail,
} from '../types'

const user = {
  user_id: 42,
  username: 'alice',
  display_name: 'Alice Doe',
  email: 'alice@example.test',
  status: 1,
  quota: 500,
  ip: '203.0.113.8',
  created_at: 1_700_000_000,
  used_quota: 15,
  request_count: 2,
  last_login_at: 1_700_000_100,
  checkin_count: 3,
  recharge_quota: 100,
  recharge_count: 1,
  group: 'default',
  role: 1,
  inviter_id: 9,
  token_id: 11,
  source: 'token' as const,
  first_seen_at: 1_700_000_000,
  last_seen_at: 1_700_000_100,
  event_count: 4,
}

const sharedIP: RiskSharedIP = {
  ip: '203.0.113.8',
  source: 'token',
  subnet: '203.0.113.0/24',
  subnet_user_count: 2,
  user_count: 2,
  event_count: 6,
  last_seen_at: 1_700_000_100,
  users: [user],
}

const inviter: RiskInviter = {
  inviter_id: 9,
  username: 'parent-user',
  display_name: 'Parent User',
  email: 'parent@example.test',
  status: 1,
  quota: 100,
  group: 'default',
  direct_invite_count: 3,
  recent_invite_count: 1,
  shared_ip_count: 1,
  suspicious: true,
  invitees: [user],
  matched_invitees: [],
}

const detail: RiskUserDetail = {
  id: user.user_id,
  username: user.username,
  display_name: user.display_name,
  email: user.email,
  status: user.status,
  quota: user.quota,
  group: user.group,
  inviter_id: user.inviter_id,
  last_login_at: user.last_login_at,
  last_login_ip: user.ip,
  ip_records: [
    {
      id: 1,
      user_id: user.user_id,
      token_id: user.token_id,
      ip: user.ip,
      source: 'token',
      first_seen_at: user.first_seen_at,
      last_seen_at: user.last_seen_at,
      event_count: user.event_count,
    },
  ],
}

const groups: RiskInviteeGroups = {
  inviter_id: inviter.inviter_id,
  group_by: 'ip',
  time_window: 3600,
  total_users: 3,
  loaded_users: 3,
  truncated: false,
  group_count: 1,
  groups_truncated: false,
  groups: [
    {
      key: sharedIP.ip,
      kind: 'ip',
      label: sharedIP.ip,
      bucket_start: 0,
      user_count: 1,
      banned_count: 0,
      zombie_count: 0,
      checkin_only_count: 0,
      active_count: 1,
      first_seen_at: user.first_seen_at,
      last_seen_at: user.last_seen_at,
      user_ids: [user.user_id],
      user_ids_truncated: false,
      users: [user],
    },
  ],
}

function page<T>(items: T[]) {
  return {
    success: true,
    data: { page: 1, page_size: 20, total: items.length, items },
  }
}

function renderPage() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  })
  return render(
    <QueryClientProvider client={queryClient}>
      <RiskControl />
    </QueryClientProvider>
  )
}

function mockBase() {
  vi.spyOn(riskApi, 'getRiskOverview').mockResolvedValue({
    success: true,
    data: {
      tracked_records: 18,
      tracked_users: 7,
      shared_ip_groups: 2,
      inviter_count: 1,
      active_records_24h: 3,
    },
  })
  vi.spyOn(riskApi, 'getSharedIPs').mockResolvedValue(page([sharedIP]))
  vi.spyOn(riskApi, 'getRiskInviters').mockResolvedValue(page([inviter]))
  vi.spyOn(riskApi, 'getRiskUser').mockResolvedValue({
    success: true,
    data: detail,
  })
  vi.spyOn(riskApi, 'getRiskInvitees').mockResolvedValue(page([user]))
  vi.spyOn(riskApi, 'getRiskInviteeGroups').mockResolvedValue({
    success: true,
    data: groups,
  })
  vi.spyOn(riskApi, 'batchRiskSharedIPStatus').mockResolvedValue({
    success: true,
    data: {
      action: 'disable',
      requested: 2,
      updated: 1,
      skipped: [{ user_id: 1, username: 'root', reason: 'root_user' }],
    },
  })
  vi.spyOn(riskApi, 'batchRiskInviterStatus').mockResolvedValue({
    success: true,
    data: { action: 'disable', requested: 4, updated: 3, skipped: [] },
  })
  vi.spyOn(riskApi, 'batchRiskUserStatus').mockResolvedValue({
    success: true,
    data: { action: 'disable', requested: 1, updated: 1, skipped: [] },
  })
}

afterEach(() => vi.restoreAllMocks())

it('filters shared IP rows and refreshes them after a keyword search', async () => {
  const api = vi
    .spyOn(riskApi, 'getSharedIPs')
    .mockResolvedValue(page([sharedIP]))
  mockBase()
  renderPage()

  expect((await screen.findAllByText('203.0.113.8')).length).toBeGreaterThan(0)
  expect(await screen.findByText('18')).toBeVisible()

  await userEvent.selectOptions(
    screen.getByRole('combobox', { name: 'IP source' }),
    'login'
  )
  fireEvent.change(
    screen.getByRole('textbox', { name: 'Search risk records' }),
    {
      target: { value: 'alice' },
    }
  )
  await userEvent.click(screen.getByRole('button', { name: 'Search' }))

  await waitFor(() => {
    expect(api).toHaveBeenLastCalledWith(
      expect.objectContaining({
        source: 'login',
        keyword: 'alice',
        search_type: 'ip',
      })
    )
  })
})

it('opens an account detail panel with its recorded token IP history', async () => {
  mockBase()
  renderPage()
  await screen.findAllByText('203.0.113.8')

  await userEvent.click(
    screen.getAllByRole('button', { name: 'View user 42 alice' })[0]
  )
  const dialog = await screen.findByRole('dialog')
  expect(within(dialog).getByText('Recorded IP history')).toBeVisible()
  expect(within(dialog).getByText('Token')).toBeVisible()
  expect(within(dialog).getByText('11')).toBeVisible()
})

it('confirms an individual account ban from the IP history details', async () => {
  const batch = vi.spyOn(riskApi, 'batchRiskUserStatus')
  mockBase()
  renderPage()
  await screen.findAllByText('203.0.113.8')
  await userEvent.click(
    screen.getAllByRole('button', { name: 'View user 42 alice' })[0]
  )
  const detailDialog = await screen.findByRole('dialog')
  await userEvent.click(
    within(detailDialog).getByRole('button', { name: 'Ban account' })
  )
  const confirmDialog = await screen.findByRole('alertdialog')
  await userEvent.click(
    within(confirmDialog).getByRole('button', { name: 'Ban account' })
  )

  await waitFor(() => expect(batch).toHaveBeenCalledWith([42], 'disable'))
})

it('requires confirmation before banning a shared-IP group and reports skipped protected accounts', async () => {
  const batch = vi.spyOn(riskApi, 'batchRiskSharedIPStatus')
  mockBase()
  renderPage()
  await screen.findAllByText('203.0.113.8')

  await userEvent.click(screen.getAllByRole('button', { name: 'Ban group' })[0])
  const dialog = await screen.findByRole('alertdialog')
  expect(
    within(dialog).getByText(/all accounts using 203\.0\.113\.8/)
  ).toBeVisible()
  expect(batch).not.toHaveBeenCalled()
  await userEvent.click(
    within(dialog).getByRole('button', { name: 'Ban accounts' })
  )

  await waitFor(() =>
    expect(batch).toHaveBeenCalledWith('203.0.113.8', 'token', 'disable')
  )
  expect(await screen.findByRole('status')).toHaveTextContent(
    '1 accounts updated; 1 skipped.'
  )
})

it('shows invitation groups and lets the reviewer choose the grouping dimension', async () => {
  const getGroups = vi.spyOn(riskApi, 'getRiskInviteeGroups')
  mockBase()
  renderPage()
  await userEvent.click(
    screen.getByRole('tab', { name: 'Invitation relations' })
  )
  await screen.findAllByRole('button', { name: 'View user 9 parent-user' })
  await userEvent.click(
    screen.getAllByRole('button', { name: 'View invitees' })[0]
  )

  const dialog = await screen.findByRole('dialog')
  expect(await within(dialog).findByText('Relationship groups')).toBeVisible()
  expect(within(dialog).getByText('203.0.113.8')).toBeVisible()
  await userEvent.selectOptions(
    within(dialog).getByRole('combobox', { name: 'Group invitees by' }),
    'subnet'
  )
  await waitFor(() =>
    expect(getGroups).toHaveBeenLastCalledWith(9, {
      group_by: 'subnet',
      time_window: 3600,
    })
  )
})
