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
import { api } from '@/lib/api'

import type {
  ApiResponse,
  PageResponse,
  SelfServiceAdminData,
  SelfServiceCheckResult,
  SelfServiceClaimAttempt,
  SelfServiceConfig,
  SelfServiceRefundHistory,
  SelfServiceSelfInfo,
  SelfServiceUpgradeHistory,
  SelfServiceUpgradeRule,
} from './types'

export async function getSelfServiceInfo(): Promise<
  ApiResponse<SelfServiceSelfInfo>
> {
  const response = await api.get('/api/self-service/self/')
  return response.data
}

export async function checkSelfService(): Promise<
  ApiResponse<SelfServiceCheckResult>
> {
  const response = await api.post('/api/self-service/self/check')
  return response.data
}

export async function upgradeSelfServiceGroup(): Promise<
  ApiResponse<{ current_group: string }>
> {
  const response = await api.post('/api/self-service/self/upgrade')
  return response.data
}

export async function getSelfServiceAdminConfig(): Promise<
  ApiResponse<SelfServiceAdminData>
> {
  const response = await api.get('/api/self-service/admin/config')
  return response.data
}

export async function updateSelfServiceConfig(
  config: SelfServiceConfig
): Promise<ApiResponse<SelfServiceConfig>> {
  const response = await api.put('/api/self-service/admin/config', config)
  return response.data
}

export async function updateSelfServiceRules(
  rules: Pick<
    SelfServiceUpgradeRule,
    'threshold_quota' | 'target_group' | 'description'
  >[]
): Promise<ApiResponse<SelfServiceUpgradeRule[]>> {
  const response = await api.put('/api/self-service/admin/upgrade-rules', {
    rules,
  })
  return response.data
}

export async function getSelfServiceClaimAttempts(params: {
  p: number
  page_size: number
}): Promise<ApiResponse<PageResponse<SelfServiceClaimAttempt>>> {
  const response = await api.get('/api/self-service/admin/claim-attempts', {
    params,
  })
  return response.data
}

export async function getSelfServiceRefundHistories(params: {
  p: number
  page_size: number
}): Promise<ApiResponse<PageResponse<SelfServiceRefundHistory>>> {
  const response = await api.get('/api/self-service/admin/refund-histories', {
    params,
  })
  return response.data
}

export async function getSelfServiceUpgradeHistories(params: {
  p: number
  page_size: number
}): Promise<ApiResponse<PageResponse<SelfServiceUpgradeHistory>>> {
  const response = await api.get('/api/self-service/admin/upgrade-histories', {
    params,
  })
  return response.data
}
