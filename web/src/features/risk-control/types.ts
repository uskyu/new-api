/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or (at your
option) any later version.
*/

export type ApiResponse<T> = {
  success: boolean
  message?: string
  data: T
}

export type PageResponse<T> = {
  page?: number
  p?: number
  page_size: number
  total: number
  items: T[]
}

export type RiskUserSummary = {
  user_id: number
  username: string
  display_name: string
  email: string
  status: number
  quota: number
  ip: string
  created_at: number
  used_quota: number
  request_count: number
  last_login_at: number
  checkin_count: number
  recharge_quota: number
  recharge_count: number
  group: string
  role: number
  inviter_id: number
  token_id: number
  source: 'login' | 'token' | ''
  first_seen_at: number
  last_seen_at: number
  event_count: number
}

export type RiskSharedIP = {
  ip: string
  source: 'login' | 'token' | 'all'
  subnet: string
  subnet_user_count: number
  user_count: number
  event_count: number
  last_seen_at: number
  users: RiskUserSummary[]
}

export type RiskInviter = {
  inviter_id: number
  username: string
  display_name: string
  email: string
  status: number
  quota: number
  group: string
  direct_invite_count: number
  recent_invite_count: number
  shared_ip_count: number
  suspicious: boolean
  invitees: RiskUserSummary[]
  matched_invitees: RiskUserSummary[]
}

export type RiskOverview = {
  tracked_records: number
  tracked_users: number
  shared_ip_groups: number
  inviter_count: number
  active_records_24h: number
}

export type RiskIPRecord = {
  id: number
  user_id: number
  token_id: number
  ip: string
  source: 'login' | 'token'
  first_seen_at: number
  last_seen_at: number
  event_count: number
}

export type RiskUserDetail = {
  id: number
  username: string
  display_name: string
  email: string
  status: number
  quota: number
  group: string
  inviter_id: number
  last_login_at: number
  last_login_ip: string
  ip_records: RiskIPRecord[]
}

export type RiskInviteeGroup = {
  key: string
  kind: 'ip' | 'subnet' | 'time' | 'no_ip'
  label: string
  bucket_start: number
  user_count: number
  banned_count: number
  zombie_count: number
  checkin_only_count: number
  active_count: number
  first_seen_at: number
  last_seen_at: number
  user_ids: number[]
  user_ids_truncated: boolean
  users: RiskUserSummary[]
}

export type RiskInviteeGroups = {
  inviter_id: number
  group_by: 'ip' | 'subnet' | 'time'
  time_window: number
  total_users: number
  loaded_users: number
  truncated: boolean
  group_count: number
  groups_truncated: boolean
  groups: RiskInviteeGroup[]
}

export type RiskStatusSkip = {
  user_id: number
  username: string
  reason: string
}

export type RiskBatchStatusResult = {
  action: 'disable' | 'enable'
  requested: number
  updated: number
  skipped: RiskStatusSkip[]
}
