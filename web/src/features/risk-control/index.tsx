/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or (at your
option) any later version.
*/
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Activity,
  Ban,
  Clock3,
  Eye,
  RefreshCw,
  Search,
  ShieldAlert,
  Users,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { SectionPageLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { formatTimestamp } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import {
  batchRiskInviterStatus,
  batchRiskSharedIPStatus,
  batchRiskUserStatus,
  getRiskInviteeGroups,
  getRiskInvitees,
  getRiskInviters,
  getRiskOverview,
  getRiskUser,
  getSharedIPs,
  type RiskInviterParams,
  type RiskSharedIPParams,
} from './api'
import type {
  ApiResponse,
  RiskBatchStatusResult,
  RiskInviter,
  RiskInviteeGroup,
  RiskSharedIP,
  RiskUserDetail,
  RiskUserSummary,
} from './types'

const PAGE_SIZE = 20
type RiskTab = 'shared' | 'inviters'
type BatchAction = 'disable' | 'enable'
type BatchTarget =
  | { scope: 'ip'; item: RiskSharedIP; action: BatchAction }
  | { scope: 'inviter'; item: RiskInviter; action: BatchAction }

function unwrapRiskResponse<T>(response: ApiResponse<T>) {
  return requireServerSuccess(response).data
}

function number(value: number | undefined) {
  return new Intl.NumberFormat().format(value ?? 0)
}

function timestamp(value: number | undefined) {
  return value ? formatTimestamp(value) : '—'
}

function isDisabled(status: number) {
  return status === 2
}

function SourceBadge({ source }: { source: RiskSharedIP['source'] }) {
  const { t } = useTranslation()
  let label = t('All sources')
  if (source === 'login') label = t('Login')
  if (source === 'token') label = t('Token')
  return <Badge variant='secondary'>{label}</Badge>
}

function UserName({
  user,
  onOpen,
}: {
  user: Pick<
    RiskUserSummary,
    'user_id' | 'username' | 'display_name' | 'status'
  >
  onOpen: (userId: number) => void
}) {
  const { t } = useTranslation()
  return (
    <Button
      type='button'
      variant='link'
      size='sm'
      className='h-auto max-w-full justify-start gap-1 px-0 py-0 font-normal'
      aria-label={t('View user {{id}} {{username}}', {
        id: user.user_id,
        username: user.username,
      })}
      onClick={() => onOpen(user.user_id)}
    >
      <span className='truncate'>
        #{user.user_id} {user.username}
      </span>
      {isDisabled(user.status) && (
        <Badge variant='destructive' className='px-1 py-0 text-[10px]'>
          {t('Banned')}
        </Badge>
      )}
    </Button>
  )
}

function UserList({
  users,
  onOpen,
}: {
  users: RiskUserSummary[] | null | undefined
  onOpen: (userId: number) => void
}) {
  const { t } = useTranslation()
  const userItems = users ?? []
  if (userItems.length === 0) {
    return <span className='text-muted-foreground text-sm'>—</span>
  }
  return (
    <div className='flex min-w-44 flex-col items-start gap-1'>
      {userItems.slice(0, 6).map((user) => (
        <UserName
          key={`${user.user_id}-${user.token_id}`}
          user={user}
          onOpen={onOpen}
        />
      ))}
      {userItems.length > 6 && (
        <span className='text-muted-foreground text-xs'>
          {t('+{{count}} more', { count: userItems.length - 6 })}
        </span>
      )}
    </div>
  )
}

function StatCard({
  label,
  value,
  icon,
}: {
  label: string
  value: number
  icon: React.ReactNode
}) {
  return (
    <Card>
      <CardContent className='flex items-center gap-3 p-4'>
        <span className='text-muted-foreground rounded-lg border p-2'>
          {icon}
        </span>
        <div className='min-w-0'>
          <div className='text-muted-foreground truncate text-xs'>{label}</div>
          <div className='mt-1 text-xl font-semibold tabular-nums'>
            {number(value)}
          </div>
        </div>
      </CardContent>
    </Card>
  )
}

function RiskUserDialog({
  userId,
  onOpenChange,
}: {
  userId: number | null
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [statusAction, setStatusAction] = useState<BatchAction | null>(null)
  const [statusResult, setStatusResult] =
    useState<RiskBatchStatusResult | null>(null)
  const query = useQuery({
    queryKey: ['risk-control-user', userId],
    queryFn: async () => {
      if (userId === null) throw new Error('User ID is required')
      return unwrapRiskResponse(await getRiskUser(userId))
    },
    enabled: userId !== null,
  })
  const user = query.data as RiskUserDetail | undefined
  const statusMutation = useMutation({
    mutationFn: async (action: BatchAction) => {
      if (userId === null) throw new Error('User ID is required')
      return unwrapRiskResponse(await batchRiskUserStatus([userId], action))
    },
    onSuccess: async (result) => {
      setStatusResult(result)
      setStatusAction(null)
      await Promise.all([
        queryClient.invalidateQueries({
          queryKey: ['risk-control-user', userId],
        }),
        queryClient.invalidateQueries({ queryKey: ['risk-control-list'] }),
        queryClient.invalidateQueries({ queryKey: ['risk-control-overview'] }),
      ])
    },
    onError: (error) =>
      handleServerError(error, t('User status update failed')),
  })

  return (
    <>
      <Dialog open={userId !== null} onOpenChange={onOpenChange}>
        <DialogContent className='max-w-3xl'>
          <DialogHeader>
            <DialogTitle>
              {user ? `#${user.id} ${user.username}` : t('User details')}
            </DialogTitle>
            <DialogDescription>
              {t('Recent sign-in and token IP history for this account.')}
            </DialogDescription>
          </DialogHeader>
          {query.isLoading && (
            <div className='text-muted-foreground py-8 text-center'>
              {t('Loading...')}
            </div>
          )}
          {!query.isLoading && user && (
            <div className='space-y-4'>
              <div className='grid gap-3 rounded-lg border p-3 sm:grid-cols-2 lg:grid-cols-4'>
                <DetailValue
                  label={t('Display name')}
                  value={user.display_name || '—'}
                />
                <DetailValue label={t('Email')} value={user.email || '—'} />
                <DetailValue label={t('Group')} value={user.group || '—'} />
                <DetailValue
                  label={t('Account status')}
                  value={isDisabled(user.status) ? t('Banned') : t('Active')}
                />
                <DetailValue
                  label={t('Inviter ID')}
                  value={user.inviter_id || '—'}
                />
                <DetailValue
                  label={t('Last login')}
                  value={timestamp(user.last_login_at)}
                />
                <DetailValue
                  label={t('Last login IP')}
                  value={user.last_login_ip || '—'}
                />
                <DetailValue label={t('Quota')} value={number(user.quota)} />
              </div>
              <div className='flex flex-wrap items-center justify-between gap-2'>
                {statusResult && (
                  <span role='status' className='text-muted-foreground text-sm'>
                    {t('{{updated}} accounts updated; {{skipped}} skipped.', {
                      updated: statusResult.updated,
                      skipped: statusResult.skipped.length,
                    })}
                  </span>
                )}
                <Button
                  className='ml-auto'
                  size='sm'
                  variant={isDisabled(user.status) ? 'outline' : 'destructive'}
                  disabled={statusMutation.isPending}
                  onClick={() => {
                    setStatusResult(null)
                    setStatusAction(
                      isDisabled(user.status) ? 'enable' : 'disable'
                    )
                  }}
                >
                  {isDisabled(user.status)
                    ? t('Unban account')
                    : t('Ban account')}
                </Button>
              </div>
              <div className='space-y-2'>
                <h3 className='text-sm font-medium'>
                  {t('Recorded IP history')}
                </h3>
                {user.ip_records?.length ? (
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>{t('IP address')}</TableHead>
                        <TableHead>{t('Source')}</TableHead>
                        <TableHead>{t('Token ID')}</TableHead>
                        <TableHead>{t('Last seen')}</TableHead>
                        <TableHead>{t('Samples')}</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {user.ip_records.map((record) => (
                        <TableRow key={record.id}>
                          <TableCell className='font-mono'>
                            {record.ip}
                          </TableCell>
                          <TableCell>
                            <SourceBadge source={record.source} />
                          </TableCell>
                          <TableCell>{record.token_id || '—'}</TableCell>
                          <TableCell>
                            {timestamp(record.last_seen_at)}
                          </TableCell>
                          <TableCell>{number(record.event_count)}</TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                ) : (
                  <div className='text-muted-foreground rounded-lg border p-5 text-center text-sm'>
                    {t('No IP history has been recorded for this account.')}
                  </div>
                )}
              </div>
            </div>
          )}
          {!query.isLoading && !user && (
            <div className='text-muted-foreground py-8 text-center'>
              {t('Unable to load user details.')}
            </div>
          )}
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={statusAction !== null}
        onOpenChange={(open) => {
          if (!open && !statusMutation.isPending) setStatusAction(null)
        }}
        title={
          statusAction === 'disable'
            ? t('Ban this account?')
            : t('Unban this account?')
        }
        desc={t(
          'This account status will change after confirmation. The server verifies your role and may skip protected accounts.'
        )}
        destructive={statusAction === 'disable'}
        confirmText={
          statusAction === 'disable' ? t('Ban account') : t('Unban account')
        }
        disabled={statusMutation.isPending}
        isLoading={statusMutation.isPending}
        handleConfirm={() => {
          if (statusAction) statusMutation.mutate(statusAction)
        }}
      />
    </>
  )
}

function DetailValue({
  label,
  value,
}: {
  label: string
  value: React.ReactNode
}) {
  return (
    <div className='min-w-0'>
      <div className='text-muted-foreground text-xs'>{label}</div>
      <div className='mt-1 truncate text-sm font-medium'>{value}</div>
    </div>
  )
}

function InviteeDialog({
  inviter,
  onOpenChange,
  onOpenUser,
}: {
  inviter: RiskInviter | null
  onOpenChange: (open: boolean) => void
  onOpenUser: (userId: number) => void
}) {
  const { t } = useTranslation()
  const [groupBy, setGroupBy] = useState<'ip' | 'subnet' | 'time'>('ip')
  const groupsQuery = useQuery({
    queryKey: ['risk-control-invitee-groups', inviter?.inviter_id, groupBy],
    queryFn: async () => {
      if (!inviter) throw new Error('Inviter is required')
      return unwrapRiskResponse(
        await getRiskInviteeGroups(inviter.inviter_id, {
          group_by: groupBy,
          time_window: 3600,
        })
      )
    },
    enabled: inviter !== null,
  })
  const inviteesQuery = useQuery({
    queryKey: ['risk-control-invitees', inviter?.inviter_id],
    queryFn: async () => {
      if (!inviter) throw new Error('Inviter is required')
      return unwrapRiskResponse(await getRiskInvitees(inviter.inviter_id))
    },
    enabled: inviter !== null,
  })
  const groups = groupsQuery.data?.groups ?? []
  const invitees = inviteesQuery.data?.items ?? []

  return (
    <Dialog open={inviter !== null} onOpenChange={onOpenChange}>
      <DialogContent className='max-w-5xl'>
        <DialogHeader>
          <DialogTitle>
            {inviter
              ? t('Invitees of #{{id}} {{username}}', {
                  id: inviter.inviter_id,
                  username: inviter.username,
                })
              : t('Invitation details')}
          </DialogTitle>
          <DialogDescription>
            {t(
              'Inspect invitees by shared IP, network, or sign-up time. Group membership is for review only.'
            )}
          </DialogDescription>
        </DialogHeader>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <div className='text-muted-foreground text-sm'>
            {t('{{count}} direct invitees', {
              count: number(
                inviteesQuery.data?.total ?? inviter?.direct_invite_count ?? 0
              ),
            })}
          </div>
          <NativeSelect
            aria-label={t('Group invitees by')}
            value={groupBy}
            onChange={(event) =>
              setGroupBy(event.target.value as typeof groupBy)
            }
            className='w-48'
          >
            <option value='ip'>{t('Group by IP')}</option>
            <option value='subnet'>{t('Group by network')}</option>
            <option value='time'>{t('Group by sign-up time')}</option>
          </NativeSelect>
        </div>
        <div className='grid max-h-[60vh] gap-3 overflow-y-auto lg:grid-cols-2'>
          <section className='space-y-2'>
            <h3 className='text-sm font-medium'>{t('Relationship groups')}</h3>
            {groupsQuery.isLoading && (
              <div className='text-muted-foreground rounded-lg border p-4 text-sm'>
                {t('Loading...')}
              </div>
            )}
            {!groupsQuery.isLoading &&
              groups.length > 0 &&
              groups.map((group) => (
                <InviteeGroupCard
                  key={group.key}
                  group={group}
                  onOpenUser={onOpenUser}
                />
              ))}
            {!groupsQuery.isLoading && groups.length === 0 && (
              <div className='text-muted-foreground rounded-lg border p-4 text-sm'>
                {t('No relationship groups found.')}
              </div>
            )}
          </section>
          <section className='space-y-2'>
            <h3 className='text-sm font-medium'>{t('All direct invitees')}</h3>
            {inviteesQuery.isLoading && (
              <div className='text-muted-foreground rounded-lg border p-4 text-sm'>
                {t('Loading...')}
              </div>
            )}
            {!inviteesQuery.isLoading && invitees.length > 0 && (
              <div className='divide-y rounded-lg border'>
                {invitees.map((user) => (
                  <div
                    key={user.user_id}
                    className='flex items-center justify-between gap-2 p-2'
                  >
                    <UserName user={user} onOpen={onOpenUser} />
                    <span className='text-muted-foreground shrink-0 text-xs'>
                      {user.group || '—'}
                    </span>
                  </div>
                ))}
              </div>
            )}
            {!inviteesQuery.isLoading && invitees.length === 0 && (
              <div className='text-muted-foreground rounded-lg border p-4 text-sm'>
                {t('No invitees found.')}
              </div>
            )}
          </section>
        </div>
      </DialogContent>
    </Dialog>
  )
}

function InviteeGroupCard({
  group,
  onOpenUser,
}: {
  group: RiskInviteeGroup
  onOpenUser: (userId: number) => void
}) {
  const { t } = useTranslation()
  const label =
    group.label ||
    (group.kind === 'no_ip' ? t('No IP recorded') : t('Time group'))
  return (
    <div className='space-y-2 rounded-lg border p-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <span className='max-w-full font-mono text-sm font-medium break-all'>
          {label}
        </span>
        <Badge variant={group.banned_count ? 'destructive' : 'secondary'}>
          {t('{{count}} users', { count: group.user_count })}
        </Badge>
      </div>
      <div className='text-muted-foreground flex flex-wrap gap-x-3 gap-y-1 text-xs'>
        <span>{t('Banned: {{count}}', { count: group.banned_count })}</span>
        <span>{t('Active: {{count}}', { count: group.active_count })}</span>
        <span>
          {t('Check-in only: {{count}}', { count: group.checkin_only_count })}
        </span>
        <span>
          {t('No activity: {{count}}', { count: group.zombie_count })}
        </span>
      </div>
      <div className='flex flex-wrap gap-x-3 gap-y-1'>
        {group.users.slice(0, 10).map((user) => (
          <UserName key={user.user_id} user={user} onOpen={onOpenUser} />
        ))}
      </div>
      {group.user_ids_truncated && (
        <p className='text-muted-foreground text-xs'>
          {t('The full group is larger than the returned user list.')}
        </p>
      )}
    </div>
  )
}

function FilterSelect({
  label,
  value,
  onChange,
  children,
  className = 'w-full sm:w-44',
}: {
  label: string
  value: string
  onChange: (value: string) => void
  children: React.ReactNode
  className?: string
}) {
  return (
    <NativeSelect
      aria-label={label}
      value={value}
      onChange={(event) => onChange(event.target.value)}
      className={className}
    >
      {children}
    </NativeSelect>
  )
}

function SharedIPRows({
  items,
  onOpenUser,
  onAction,
}: {
  items: RiskSharedIP[]
  onOpenUser: (userId: number) => void
  onAction: (item: RiskSharedIP, action: BatchAction) => void
}) {
  const { t } = useTranslation()
  return (
    <>
      <div className='hidden overflow-x-auto sm:block'>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('IP and network')}</TableHead>
              <TableHead>{t('Source')}</TableHead>
              <TableHead>{t('Associated accounts')}</TableHead>
              <TableHead>{t('Activity')}</TableHead>
              <TableHead className='text-right'>{t('Actions')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((item) => (
              <TableRow key={`${item.ip}-${item.source}`}>
                <TableCell>
                  <div className='font-mono font-medium'>{item.ip}</div>
                  {item.subnet && item.subnet !== item.ip && (
                    <div className='text-muted-foreground mt-1 text-xs'>
                      {t('Network')}:{' '}
                      <span className='font-mono'>{item.subnet}</span>
                      {item.subnet_user_count > 1 &&
                        ` · ${t('{{count}} accounts in network', { count: item.subnet_user_count })}`}
                    </div>
                  )}
                </TableCell>
                <TableCell>
                  <SourceBadge source={item.source} />
                </TableCell>
                <TableCell>
                  <UserList users={item.users} onOpen={onOpenUser} />
                </TableCell>
                <TableCell>
                  <div>
                    {t('{{count}} accounts', { count: item.user_count })}
                  </div>
                  <div className='text-muted-foreground mt-1 text-xs'>
                    {number(item.event_count)} {t('samples')} ·{' '}
                    {timestamp(item.last_seen_at)}
                  </div>
                </TableCell>
                <TableCell>
                  <div className='flex justify-end gap-1'>
                    <Button
                      size='sm'
                      variant='destructive'
                      onClick={() => onAction(item, 'disable')}
                    >
                      <Ban />
                      {t('Ban group')}
                    </Button>
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() => onAction(item, 'enable')}
                    >
                      {t('Unban group')}
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <div className='grid gap-3 sm:hidden'>
        {items.map((item) => (
          <article
            key={`${item.ip}-${item.source}`}
            className='space-y-3 rounded-lg border p-3'
          >
            <div className='flex flex-wrap items-start justify-between gap-2'>
              <div className='min-w-0'>
                <div className='font-mono font-medium break-all'>{item.ip}</div>
                {item.subnet && (
                  <div className='text-muted-foreground text-xs'>
                    {item.subnet}
                  </div>
                )}
              </div>
              <SourceBadge source={item.source} />
            </div>
            <div className='text-muted-foreground text-xs'>
              {t('{{count}} accounts', { count: item.user_count })} ·{' '}
              {number(item.event_count)} {t('samples')} ·{' '}
              {timestamp(item.last_seen_at)}
            </div>
            <UserList users={item.users} onOpen={onOpenUser} />
            <div className='flex gap-2 border-t pt-2'>
              <Button
                size='sm'
                variant='destructive'
                className='flex-1'
                onClick={() => onAction(item, 'disable')}
              >
                <Ban />
                {t('Ban group')}
              </Button>
              <Button
                size='sm'
                variant='outline'
                className='flex-1'
                onClick={() => onAction(item, 'enable')}
              >
                {t('Unban group')}
              </Button>
            </div>
          </article>
        ))}
      </div>
    </>
  )
}

function InviterRows({
  items,
  onOpenUser,
  onOpenInvitees,
  onAction,
}: {
  items: RiskInviter[]
  onOpenUser: (userId: number) => void
  onOpenInvitees: (item: RiskInviter) => void
  onAction: (item: RiskInviter, action: BatchAction) => void
}) {
  const { t } = useTranslation()
  return (
    <>
      <div className='hidden overflow-x-auto sm:block'>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('Inviter')}</TableHead>
              <TableHead>{t('Invite totals')}</TableHead>
              <TableHead>{t('Shared IPs')}</TableHead>
              <TableHead>{t('Matched invitees')}</TableHead>
              <TableHead>{t('Risk status')}</TableHead>
              <TableHead className='text-right'>{t('Actions')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((item) => (
              <TableRow key={item.inviter_id}>
                <TableCell>
                  <UserName
                    user={{
                      user_id: item.inviter_id,
                      username: item.username,
                      display_name: item.display_name,
                      status: item.status,
                    }}
                    onOpen={onOpenUser}
                  />
                  {item.display_name && (
                    <div className='text-muted-foreground text-xs'>
                      {item.display_name}
                    </div>
                  )}
                </TableCell>
                <TableCell>
                  <div>
                    {t('{{count}} direct', { count: item.direct_invite_count })}
                  </div>
                  <div className='text-muted-foreground text-xs'>
                    {t('{{count}} recent', { count: item.recent_invite_count })}
                  </div>
                </TableCell>
                <TableCell>
                  <Badge
                    variant={item.shared_ip_count ? 'destructive' : 'outline'}
                  >
                    {number(item.shared_ip_count)}
                  </Badge>
                </TableCell>
                <TableCell>
                  <UserList
                    users={
                      item.matched_invitees?.length
                        ? item.matched_invitees
                        : item.invitees
                    }
                    onOpen={onOpenUser}
                  />
                </TableCell>
                <TableCell>
                  <Badge
                    variant={item.suspicious ? 'destructive' : 'secondary'}
                  >
                    {item.suspicious ? t('Review') : t('No shared IPs')}
                  </Badge>
                </TableCell>
                <TableCell>
                  <div className='flex justify-end gap-1'>
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() => onOpenInvitees(item)}
                    >
                      <Eye />
                      {t('Invitees')}
                    </Button>
                    <Button
                      size='sm'
                      variant='destructive'
                      onClick={() => onAction(item, 'disable')}
                    >
                      {t('Ban invitees')}
                    </Button>
                    <Button
                      size='sm'
                      variant='outline'
                      onClick={() => onAction(item, 'enable')}
                    >
                      {t('Unban invitees')}
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <div className='grid gap-3 sm:hidden'>
        {items.map((item) => (
          <article
            key={item.inviter_id}
            className='space-y-3 rounded-lg border p-3'
          >
            <div className='flex items-start justify-between gap-3'>
              <div className='min-w-0'>
                <UserName
                  user={{
                    user_id: item.inviter_id,
                    username: item.username,
                    display_name: item.display_name,
                    status: item.status,
                  }}
                  onOpen={onOpenUser}
                />
                <div className='text-muted-foreground text-xs'>
                  {item.display_name}
                </div>
              </div>
              <Badge variant={item.suspicious ? 'destructive' : 'secondary'}>
                {item.suspicious ? t('Review') : t('Normal')}
              </Badge>
            </div>
            <div className='flex flex-wrap gap-2'>
              <Badge variant='outline'>
                {t('{{count}} direct invites', {
                  count: item.direct_invite_count,
                })}
              </Badge>
              <Badge variant={item.shared_ip_count ? 'destructive' : 'outline'}>
                {t('{{count}} shared IPs', { count: item.shared_ip_count })}
              </Badge>
            </div>
            <UserList
              users={
                item.matched_invitees?.length
                  ? item.matched_invitees
                  : item.invitees
              }
              onOpen={onOpenUser}
            />
            <div className='flex flex-wrap gap-2 border-t pt-2'>
              <Button
                size='sm'
                variant='outline'
                onClick={() => onOpenInvitees(item)}
              >
                <Eye />
                {t('View invitees')}
              </Button>
              <Button
                size='sm'
                variant='destructive'
                onClick={() => onAction(item, 'disable')}
              >
                {t('Ban invitees')}
              </Button>
              <Button
                size='sm'
                variant='outline'
                onClick={() => onAction(item, 'enable')}
              >
                {t('Unban invitees')}
              </Button>
            </div>
          </article>
        ))}
      </div>
    </>
  )
}

export function RiskControl() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [tab, setTab] = useState<RiskTab>('shared')
  const [page, setPage] = useState(1)
  const [keywordDraft, setKeywordDraft] = useState('')
  const [keyword, setKeyword] = useState('')
  const [source, setSource] = useState('all')
  const [sharedSearchType, setSharedSearchType] = useState('ip')
  const [minUsers, setMinUsers] = useState('2')
  const [banState, setBanState] = useState('')
  const [active24h, setActive24h] = useState(false)
  const [sortBy, setSortBy] = useState('last_seen_at')
  const [order, setOrder] = useState<'asc' | 'desc'>('desc')
  const [inviterSearchType, setInviterSearchType] = useState('any')
  const [suspiciousOnly, setSuspiciousOnly] = useState(false)
  const [minInvites, setMinInvites] = useState('0')
  const [inviterStatus, setInviterStatus] = useState('')
  const [recentWindow, setRecentWindow] = useState('86400')
  const [minRecentInvites, setMinRecentInvites] = useState('0')
  const [minSharedIPs, setMinSharedIPs] = useState('0')
  const [userId, setUserId] = useState<number | null>(null)
  const [inviteeTarget, setInviteeTarget] = useState<RiskInviter | null>(null)
  const [batchTarget, setBatchTarget] = useState<BatchTarget | null>(null)
  const [includeInviter, setIncludeInviter] = useState(false)
  const [batchResult, setBatchResult] = useState<RiskBatchStatusResult | null>(
    null
  )

  const overviewQuery = useQuery({
    queryKey: ['risk-control-overview'],
    queryFn: async () => unwrapRiskResponse(await getRiskOverview()),
  })
  const sharedParams = useMemo<RiskSharedIPParams>(
    () => ({
      p: page,
      page_size: PAGE_SIZE,
      source,
      search_type: sharedSearchType,
      keyword,
      min_users: Number(minUsers) || 2,
      ban_state: banState,
      active_24h: active24h,
      sort_by: sortBy,
      order,
    }),
    [
      page,
      source,
      sharedSearchType,
      keyword,
      minUsers,
      banState,
      active24h,
      sortBy,
      order,
    ]
  )
  const inviterParams = useMemo<RiskInviterParams>(
    () => ({
      p: page,
      page_size: PAGE_SIZE,
      keyword,
      search_type: inviterSearchType,
      ban_state: banState,
      suspicious_only: suspiciousOnly,
      min_invites: Number(minInvites) || 0,
      inviter_status: inviterStatus,
      recent_invites_window: Number(recentWindow),
      min_recent_invites: Number(minRecentInvites) || 0,
      min_shared_ips: Number(minSharedIPs) || 0,
      sort_by: sortBy === 'last_seen_at' ? 'direct_invite_count' : sortBy,
      order,
    }),
    [
      page,
      keyword,
      inviterSearchType,
      banState,
      suspiciousOnly,
      minInvites,
      inviterStatus,
      recentWindow,
      minRecentInvites,
      minSharedIPs,
      sortBy,
      order,
    ]
  )
  const listQuery = useQuery({
    queryKey: [
      'risk-control-list',
      tab,
      tab === 'shared' ? sharedParams : inviterParams,
    ],
    queryFn: async () =>
      tab === 'shared'
        ? unwrapRiskResponse(await getSharedIPs(sharedParams))
        : unwrapRiskResponse(await getRiskInviters(inviterParams)),
    placeholderData: (previousData, previousQuery) =>
      previousQuery?.queryKey[1] === tab ? previousData : undefined,
  })
  const batchMutation = useMutation({
    mutationFn: async (target: BatchTarget) => {
      if (target.scope === 'ip') {
        return unwrapRiskResponse(
          await batchRiskSharedIPStatus(
            target.item.ip,
            target.item.source,
            target.action
          )
        )
      }
      return unwrapRiskResponse(
        await batchRiskInviterStatus(
          target.item.inviter_id,
          target.action,
          includeInviter
        )
      )
    },
    onSuccess: async (result) => {
      setBatchResult(result)
      setBatchTarget(null)
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['risk-control-list'] }),
        queryClient.invalidateQueries({ queryKey: ['risk-control-overview'] }),
        queryClient.invalidateQueries({ queryKey: ['risk-control-invitees'] }),
        queryClient.invalidateQueries({
          queryKey: ['risk-control-invitee-groups'],
        }),
      ])
    },
    onError: (error) =>
      handleServerError(error, t('Risk-control action failed')),
  })
  const items = listQuery.data?.items ?? []
  const total = listQuery.data?.total ?? 0
  const sharedItems = tab === 'shared' ? (items as RiskSharedIP[]) : []
  const inviterItems = tab === 'inviters' ? (items as RiskInviter[]) : []
  const overview = overviewQuery.data
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))

  function applySearch() {
    setPage(1)
    setKeyword(keywordDraft.trim())
    setBatchResult(null)
  }

  function changeTab(value: RiskTab) {
    setTab(value)
    setPage(1)
    setKeywordDraft(keyword)
    setBatchResult(null)
  }

  function confirmBatch(target: BatchTarget) {
    setIncludeInviter(false)
    setBatchResult(null)
    setBatchTarget(target)
  }

  function submitBatch() {
    if (batchTarget) batchMutation.mutate(batchTarget)
  }

  const refresh = async () => {
    await Promise.all([overviewQuery.refetch(), listQuery.refetch()])
  }
  const confirmAction =
    batchTarget?.action === 'disable' ? t('ban') : t('unban')
  const confirmScope =
    batchTarget?.scope === 'ip'
      ? t('all accounts using {{ip}}', { ip: batchTarget.item.ip })
      : t('invitees of {{username}}', {
          username: batchTarget?.item.username ?? '',
        })

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title>
          {t('IP risk control')}
        </SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <Button
            variant='outline'
            size='sm'
            onClick={() => void refresh()}
            disabled={overviewQuery.isFetching || listQuery.isFetching}
          >
            <RefreshCw
              className={
                overviewQuery.isFetching || listQuery.isFetching
                  ? 'animate-spin'
                  : ''
              }
            />
            {t('Refresh')}
          </Button>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <div className='mx-auto flex w-full max-w-7xl flex-col gap-4'>
            <p className='text-muted-foreground text-sm'>
              {t(
                'Review shared sign-in and token IPs and invitation relationships. Enforcement is always confirmed before accounts are changed.'
              )}
            </p>
            <div className='grid grid-cols-2 gap-3 xl:grid-cols-5'>
              <StatCard
                label={t('Tracked records')}
                value={overview?.tracked_records ?? 0}
                icon={<Activity className='size-4' />}
              />
              <StatCard
                label={t('Tracked users')}
                value={overview?.tracked_users ?? 0}
                icon={<Users className='size-4' />}
              />
              <StatCard
                label={t('Shared IP groups')}
                value={overview?.shared_ip_groups ?? 0}
                icon={<ShieldAlert className='size-4' />}
              />
              <StatCard
                label={t('Inviters')}
                value={overview?.inviter_count ?? 0}
                icon={<Users className='size-4' />}
              />
              <StatCard
                label={t('Active records in 24h')}
                value={overview?.active_records_24h ?? 0}
                icon={<Clock3 className='size-4' />}
              />
            </div>
            <Card>
              <CardHeader className='gap-4'>
                <div className='flex flex-wrap items-center justify-between gap-3'>
                  <CardTitle className='flex items-center gap-2 text-base'>
                    <ShieldAlert className='size-4' />
                    {t('Risk review')}
                  </CardTitle>
                  <Tabs
                    value={tab}
                    onValueChange={(value) => changeTab(value as RiskTab)}
                  >
                    <TabsList>
                      <TabsTrigger value='shared'>
                        {t('Shared IPs')}
                      </TabsTrigger>
                      <TabsTrigger value='inviters'>
                        {t('Invitation relations')}
                      </TabsTrigger>
                    </TabsList>
                  </Tabs>
                </div>
                <form
                  className='space-y-3'
                  onSubmit={(event) => {
                    event.preventDefault()
                    applySearch()
                  }}
                >
                  <div className='flex flex-col gap-2 lg:flex-row'>
                    {tab === 'shared' ? (
                      <>
                        <FilterSelect
                          label={t('IP source')}
                          value={source}
                          onChange={(value) => {
                            setSource(value)
                            setPage(1)
                          }}
                        >
                          <option value='all'>{t('All sources')}</option>
                          <option value='login'>{t('Login')}</option>
                          <option value='token'>{t('Token')}</option>
                        </FilterSelect>
                        <FilterSelect
                          label={t('Search field')}
                          value={sharedSearchType}
                          onChange={(value) => {
                            setSharedSearchType(value)
                            setPage(1)
                          }}
                        >
                          <option value='ip'>{t('IP address')}</option>
                          <option value='username'>
                            {t('Username / name / email')}
                          </option>
                          <option value='email'>{t('Email')}</option>
                          <option value='user_id'>{t('User ID')}</option>
                        </FilterSelect>
                      </>
                    ) : (
                      <FilterSelect
                        label={t('Search field')}
                        value={inviterSearchType}
                        onChange={(value) => {
                          setInviterSearchType(value)
                          setPage(1)
                        }}
                      >
                        <option value='any'>
                          {t('Inviters and invitees')}
                        </option>
                        <option value='ip'>{t('IP address')}</option>
                      </FilterSelect>
                    )}
                    <div className='relative min-w-0 flex-1'>
                      <Search className='text-muted-foreground absolute top-1/2 left-3 size-4 -translate-y-1/2' />
                      <Input
                        aria-label={t('Search risk records')}
                        className='pl-9'
                        value={keywordDraft}
                        onChange={(event) =>
                          setKeywordDraft(event.target.value)
                        }
                        placeholder={
                          tab === 'shared'
                            ? t('Search IP, account, or email')
                            : t('Search inviter, invitee, or IP')
                        }
                      />
                    </div>
                    <Button type='submit'>
                      <Search />
                      {t('Search')}
                    </Button>
                  </div>
                  <div className='flex flex-wrap items-center gap-2'>
                    <FilterSelect
                      label={t('Ban-state filter')}
                      value={banState}
                      onChange={(value) => {
                        setBanState(value)
                        setPage(1)
                      }}
                      className='w-full sm:w-48'
                    >
                      <option value=''>{t('Any account status')}</option>
                      <option value='has_banned'>
                        {t('At least one banned')}
                      </option>
                      <option value='all_banned'>
                        {t('All accounts banned')}
                      </option>
                    </FilterSelect>
                    {tab === 'shared' ? (
                      <>
                        <FilterSelect
                          label={t('Minimum account count')}
                          value={minUsers}
                          onChange={(value) => {
                            setMinUsers(value)
                            setPage(1)
                          }}
                          className='w-full sm:w-44'
                        >
                          {[2, 3, 5, 10].map((value) => (
                            <option key={value} value={value}>
                              {t('{{count}} or more users', { count: value })}
                            </option>
                          ))}
                        </FilterSelect>
                        <label className='flex h-8 items-center gap-2 rounded-lg border px-2.5 text-sm'>
                          <Checkbox
                            checked={active24h}
                            onCheckedChange={(checked) => {
                              setActive24h(checked === true)
                              setPage(1)
                            }}
                          />
                          {t('Active in 24h')}
                        </label>
                      </>
                    ) : (
                      <>
                        <FilterSelect
                          label={t('Inviter account status')}
                          value={inviterStatus}
                          onChange={(value) => {
                            setInviterStatus(value)
                            setPage(1)
                          }}
                          className='w-full sm:w-44'
                        >
                          <option value=''>{t('Any inviter status')}</option>
                          <option value='disabled'>
                            {t('Disabled inviters')}
                          </option>
                        </FilterSelect>
                        <FilterSelect
                          label={t('Minimum direct invites')}
                          value={minInvites}
                          onChange={(value) => {
                            setMinInvites(value)
                            setPage(1)
                          }}
                          className='w-full sm:w-44'
                        >
                          {[0, 2, 5, 10, 20].map((value) => (
                            <option key={value} value={value}>
                              {value === 0
                                ? t('Any invite count')
                                : t('{{count}} or more', { count: value })}
                            </option>
                          ))}
                        </FilterSelect>
                        <FilterSelect
                          label={t('Recent invite window')}
                          value={recentWindow}
                          onChange={(value) => {
                            setRecentWindow(value)
                            setPage(1)
                          }}
                          className='w-full sm:w-44'
                        >
                          <option value='3600'>{t('Last hour')}</option>
                          <option value='21600'>{t('Last 6 hours')}</option>
                          <option value='86400'>{t('Last 24 hours')}</option>
                          <option value='604800'>{t('Last 7 days')}</option>
                        </FilterSelect>
                        <FilterSelect
                          label={t('Minimum recent invites')}
                          value={minRecentInvites}
                          onChange={(value) => {
                            setMinRecentInvites(value)
                            setPage(1)
                          }}
                          className='w-full sm:w-44'
                        >
                          {[0, 2, 5, 10].map((value) => (
                            <option key={value} value={value}>
                              {value === 0
                                ? t('Any recent invites')
                                : t('{{count}} or more', { count: value })}
                            </option>
                          ))}
                        </FilterSelect>
                        <FilterSelect
                          label={t('Minimum shared IP count')}
                          value={minSharedIPs}
                          onChange={(value) => {
                            setMinSharedIPs(value)
                            setPage(1)
                          }}
                          className='w-full sm:w-44'
                        >
                          {[0, 1, 2, 3, 5].map((value) => (
                            <option key={value} value={value}>
                              {value === 0
                                ? t('Any shared IP count')
                                : t('{{count}} or more', { count: value })}
                            </option>
                          ))}
                        </FilterSelect>
                        <label className='flex h-8 items-center gap-2 rounded-lg border px-2.5 text-sm'>
                          <Checkbox
                            checked={suspiciousOnly}
                            onCheckedChange={(checked) => {
                              setSuspiciousOnly(checked === true)
                              setPage(1)
                            }}
                          />
                          {t('Shared-IP risk only')}
                        </label>
                      </>
                    )}
                    <FilterSelect
                      label={t('Sort records by')}
                      value={sortBy}
                      onChange={(value) => {
                        setSortBy(value)
                        setPage(1)
                      }}
                      className='w-full sm:w-48'
                    >
                      {tab === 'shared' ? (
                        <>
                          <option value='last_seen_at'>{t('Last seen')}</option>
                          <option value='user_count'>
                            {t('Account count')}
                          </option>
                          <option value='event_count'>
                            {t('Sample count')}
                          </option>
                          <option value='first_seen_at'>
                            {t('First seen')}
                          </option>
                          <option value='ip'>{t('IP address')}</option>
                        </>
                      ) : (
                        <>
                          <option value='direct_invite_count'>
                            {t('Direct invite count')}
                          </option>
                          <option value='shared_ip_count'>
                            {t('Shared IP count')}
                          </option>
                          <option value='inviter_id'>{t('Inviter ID')}</option>
                          <option value='created_at'>
                            {t('Account creation date')}
                          </option>
                        </>
                      )}
                    </FilterSelect>
                    <FilterSelect
                      label={t('Sort direction')}
                      value={order}
                      onChange={(value) => {
                        setOrder(value as 'asc' | 'desc')
                        setPage(1)
                      }}
                      className='w-full sm:w-32'
                    >
                      <option value='desc'>{t('Descending')}</option>
                      <option value='asc'>{t('Ascending')}</option>
                    </FilterSelect>
                  </div>
                </form>
              </CardHeader>
              <CardContent className='space-y-4'>
                {batchResult && (
                  <div
                    role='status'
                    className='rounded-lg border px-3 py-2 text-sm'
                  >
                    {t('{{updated}} accounts updated; {{skipped}} skipped.', {
                      updated: batchResult.updated,
                      skipped: batchResult.skipped.length,
                    })}
                  </div>
                )}
                {listQuery.isLoading && (
                  <div className='text-muted-foreground py-12 text-center text-sm'>
                    {t('Loading risk records...')}
                  </div>
                )}
                {listQuery.isError && (
                  <div
                    role='alert'
                    className='text-destructive rounded-lg border px-3 py-3 text-sm'
                  >
                    {t(
                      'Failed to load risk records. Refresh the page or try again.'
                    )}
                  </div>
                )}
                {!listQuery.isLoading &&
                  !listQuery.isError &&
                  items.length === 0 && (
                    <div className='text-muted-foreground rounded-lg border border-dashed py-12 text-center text-sm'>
                      {t(
                        'No risk records found. Try changing your search or filters.'
                      )}
                    </div>
                  )}
                {!listQuery.isLoading &&
                  !listQuery.isError &&
                  items.length > 0 &&
                  tab === 'shared' && (
                    <SharedIPRows
                      items={sharedItems}
                      onOpenUser={setUserId}
                      onAction={(item, action) =>
                        confirmBatch({ scope: 'ip', item, action })
                      }
                    />
                  )}
                {!listQuery.isLoading &&
                  !listQuery.isError &&
                  items.length > 0 &&
                  tab === 'inviters' && (
                    <InviterRows
                      items={inviterItems}
                      onOpenUser={setUserId}
                      onOpenInvitees={setInviteeTarget}
                      onAction={(item, action) =>
                        confirmBatch({ scope: 'inviter', item, action })
                      }
                    />
                  )}
                <div className='flex flex-wrap items-center justify-between gap-3 border-t pt-3'>
                  <span className='text-muted-foreground text-sm'>
                    {t('{{count}} results', { count: number(total) })}
                    {listQuery.isFetching && !listQuery.isLoading
                      ? ` · ${t('Updating...')}`
                      : ''}
                  </span>
                  <div className='flex items-center gap-2'>
                    <Button
                      variant='outline'
                      size='sm'
                      disabled={page <= 1 || listQuery.isFetching}
                      onClick={() => setPage((current) => current - 1)}
                    >
                      {t('Previous')}
                    </Button>
                    <span className='text-muted-foreground min-w-24 text-center text-xs'>
                      {t('Page {{page}} of {{pages}}', {
                        page,
                        pages: totalPages,
                      })}
                    </span>
                    <Button
                      variant='outline'
                      size='sm'
                      disabled={page >= totalPages || listQuery.isFetching}
                      onClick={() => setPage((current) => current + 1)}
                    >
                      {t('Next')}
                    </Button>
                  </div>
                </div>
              </CardContent>
            </Card>
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>
      <RiskUserDialog
        userId={userId}
        onOpenChange={(open) => {
          if (!open) setUserId(null)
        }}
      />
      <InviteeDialog
        inviter={inviteeTarget}
        onOpenChange={(open) => {
          if (!open) setInviteeTarget(null)
        }}
        onOpenUser={setUserId}
      />
      <ConfirmDialog
        open={batchTarget !== null}
        onOpenChange={(open) => {
          if (!open && !batchMutation.isPending) setBatchTarget(null)
        }}
        title={
          batchTarget?.action === 'disable'
            ? t('Ban accounts?')
            : t('Unban accounts?')
        }
        desc={t(
          'This will {{action}} {{scope}}. The server checks role permissions and skips protected accounts.',
          {
            action: confirmAction,
            scope: confirmScope,
          }
        )}
        destructive={batchTarget?.action === 'disable'}
        confirmText={
          batchTarget?.action === 'disable'
            ? t('Ban accounts')
            : t('Unban accounts')
        }
        disabled={batchMutation.isPending}
        isLoading={batchMutation.isPending}
        handleConfirm={submitBatch}
      >
        {batchTarget?.scope === 'inviter' && (
          <label className='flex items-center gap-2 rounded-md border p-3 text-sm'>
            <Checkbox
              checked={includeInviter}
              onCheckedChange={(checked) => setIncludeInviter(checked === true)}
            />
            {t('Also include the inviter account')}
          </label>
        )}
      </ConfirmDialog>
    </>
  )
}
