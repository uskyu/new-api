/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or (at your
option) any later version.
*/
import { api } from '@/lib/api'

import type {
  ApiResponse,
  PageResponse,
  RiskBatchStatusResult,
  RiskInviter,
  RiskInviteeGroups,
  RiskOverview,
  RiskSharedIP,
  RiskUserDetail,
  RiskUserSummary,
} from './types'

export type RiskSharedIPParams = {
  p: number
  page_size: number
  source: string
  search_type: string
  keyword: string
  min_users: number
  ban_state: string
  active_24h: boolean
  sort_by: string
  order: 'asc' | 'desc'
}

export type RiskInviterParams = {
  p: number
  page_size: number
  keyword: string
  search_type: string
  ban_state: string
  suspicious_only: boolean
  min_invites: number
  inviter_status: string
  recent_invites_window: number
  min_recent_invites: number
  min_shared_ips: number
  sort_by: string
  order: 'asc' | 'desc'
}

export async function getRiskOverview(): Promise<ApiResponse<RiskOverview>> {
  const response = await api.get('/api/risk-control/overview')
  return response.data
}

export async function getSharedIPs(
  params: RiskSharedIPParams
): Promise<ApiResponse<PageResponse<RiskSharedIP>>> {
  const response = await api.get('/api/risk-control/shared-ips', { params })
  return response.data
}

export async function getRiskInviters(
  params: RiskInviterParams
): Promise<ApiResponse<PageResponse<RiskInviter>>> {
  const response = await api.get('/api/risk-control/inviters', { params })
  return response.data
}

export async function getRiskInvitees(
  inviterId: number,
  p = 1,
  pageSize = 20
): Promise<ApiResponse<PageResponse<RiskUserSummary>>> {
  const response = await api.get(
    `/api/risk-control/inviters/${inviterId}/invitees`,
    { params: { p, page_size: pageSize } }
  )
  return response.data
}

export async function getRiskInviteeGroups(
  inviterId: number,
  params: { group_by: string; time_window: number }
): Promise<ApiResponse<RiskInviteeGroups>> {
  const response = await api.get(
    `/api/risk-control/inviters/${inviterId}/invitee-groups`,
    { params }
  )
  return response.data
}

export async function getRiskUser(
  userId: number
): Promise<ApiResponse<RiskUserDetail>> {
  const response = await api.get(`/api/risk-control/users/${userId}`)
  return response.data
}

export async function batchRiskUserStatus(
  userIds: number[],
  action: 'disable' | 'enable'
): Promise<ApiResponse<RiskBatchStatusResult>> {
  const response = await api.post('/api/risk-control/users/batch-status', {
    user_ids: userIds,
    action,
  })
  return response.data
}

export async function batchRiskSharedIPStatus(
  ip: string,
  source: string,
  action: 'disable' | 'enable'
): Promise<ApiResponse<RiskBatchStatusResult>> {
  const response = await api.post('/api/risk-control/shared-ips/batch-status', {
    ip,
    source: source === 'all' ? '' : source,
    action,
  })
  return response.data
}

export async function batchRiskInviterStatus(
  inviterId: number,
  action: 'disable' | 'enable',
  includeInviter: boolean
): Promise<ApiResponse<RiskBatchStatusResult>> {
  const response = await api.post(
    `/api/risk-control/inviters/${inviterId}/batch-status`,
    { action, include_inviter: includeInviter }
  )
  return response.data
}
