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
export type ApiResponse<T> = {
  success: boolean
  message?: string
  data: T
}

export type RefundChannel = {
  id: number
  name: string
}

export type RefundOptions = {
  channels: RefundChannel[]
  models: string[]
}

export type RefundPayload = {
  start_time: number
  end_time: number
  channel_ids: number[]
  model_names: string[]
  ratio: number
  reason: string
}

export type RefundBreakdown = {
  items: number
  source_quota: number
  refund_quota: number
}

export type RefundPreview = {
  matched_items: number
  source_quota: number
  refund_quota: number
  skipped: number
  by_channel: Record<string, RefundBreakdown>
  by_model: Record<string, RefundBreakdown>
}

export type RefundItem = {
  id: number
  source_log_id: number
  user_id: number
  channel_id: number
  model_name: string
  source_quota: number
  refund_quota: number
  status: string
  message: string
}

export type RefundBatch = {
  id: number
  start_time: number
  end_time: number
  channel_ids: string
  model_names: string
  ratio: number
  reason: string
  operator_id: number
  status: string
  total_items: number
  success_items: number
  skipped_items: number
  failed_items: number
  total_quota: number
  refunded_quota: number
  error: string
  created_at: number
  updated_at: number
  items?: RefundItem[]
  item_page: number
  item_page_size: number
  item_total: number
}

export type RefundBatchPage = {
  page: number
  page_size: number
  total: number
  items: RefundBatch[]
}
