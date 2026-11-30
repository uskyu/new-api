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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowUpRight, CheckCircle2, RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { LoadingState } from '@/components/loading-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Progress } from '@/components/ui/progress'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { formatNumber, formatQuota, formatTimestampToDate } from '@/lib/format'

import {
  checkSelfService,
  getSelfServiceInfo,
  upgradeSelfServiceGroup,
} from './api'
import type {
  SelfServiceCheckResult,
  SelfServiceIssueRecord,
  SelfServiceSelfInfo,
} from './types'

const SELF_SERVICE_QUERY_KEY = ['self-service', 'info']

function Metric(props: { label: string; value: string; hint?: string }) {
  return (
    <div className='rounded-lg border p-3'>
      <div className='text-muted-foreground text-xs'>{props.label}</div>
      <div className='mt-1 text-lg font-semibold'>{props.value}</div>
      {props.hint && (
        <p className='text-muted-foreground mt-1 text-xs'>{props.hint}</p>
      )}
    </div>
  )
}

function IssueRecords(props: { records: SelfServiceIssueRecord[] }) {
  const { t } = useTranslation()
  if (props.records.length === 0) {
    return (
      <div className='text-muted-foreground rounded-lg border px-4 py-8 text-center text-sm'>
        {t('No records to display')}
      </div>
    )
  }

  return (
    <div className='overflow-x-auto'>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('Time')}</TableHead>
            <TableHead>{t('Model')}</TableHead>
            <TableHead>{t('Charged')}</TableHead>
            <TableHead>{t('Refunded')}</TableHead>
            <TableHead>{t('Status')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {props.records.map((record) => (
            <TableRow key={record.log_id}>
              <TableCell className='whitespace-nowrap'>
                {formatTimestampToDate(record.created_at)}
              </TableCell>
              <TableCell className='max-w-56 truncate'>
                {record.model_name || '—'}
              </TableCell>
              <TableCell>{formatQuota(record.quota)}</TableCell>
              <TableCell>{formatQuota(record.refunded_quota)}</TableCell>
              <TableCell>
                <Badge
                  variant={record.status === 'fixed' ? 'default' : 'outline'}
                >
                  {record.status === 'fixed' ? t('Processed') : t('Checked')}
                </Badge>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

function UpgradeProgress(props: { info: SelfServiceSelfInfo }) {
  const { t } = useTranslation()
  const offer = props.info.upgrade_offer
  const nextRule = [...props.info.upgrade_rules]
    .filter(
      (rule) =>
        rule.enabled &&
        rule.target_group !== props.info.current_group &&
        rule.threshold_quota > props.info.total_quota
    )
    .sort((a, b) => a.threshold_quota - b.threshold_quota)[0]
  const target = offer ?? nextRule
  if (!target) {
    return (
      <p className='text-muted-foreground text-sm'>
        {t('No upgrade rule is available for your account.')}
      </p>
    )
  }

  const progress = Math.min(
    100,
    Math.round((props.info.total_quota / target.threshold_quota) * 100)
  )
  const gap = Math.max(0, target.threshold_quota - props.info.total_quota)
  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <span className='font-medium'>
          {t('Next group')}: {target.target_group}
        </span>
        <span className='text-muted-foreground text-sm'>
          {offer ? t('Available now') : `${formatQuota(gap)} ${t('remaining')}`}
        </span>
      </div>
      <Progress value={progress} aria-label={t('Upgrade progress')} />
      <div className='text-muted-foreground text-xs'>
        {formatQuota(props.info.total_quota)} /{' '}
        {formatQuota(target.threshold_quota)}
      </div>
    </div>
  )
}

export function SelfService() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [checkResult, setCheckResult] = useState<SelfServiceCheckResult | null>(
    null
  )
  const infoQuery = useQuery({
    queryKey: SELF_SERVICE_QUERY_KEY,
    queryFn: async () => (await getSelfServiceInfo()).data,
    retry: false,
  })
  const info = checkResult ?? infoQuery.data

  const checkMutation = useMutation({
    mutationFn: async () => (await checkSelfService()).data,
    onSuccess: (result) => {
      setCheckResult(result)
      queryClient.setQueryData(SELF_SERVICE_QUERY_KEY, result)
      toast.success(t(result.message))
    },
    onError: () => toast.error(t('Unable to check self-service records')),
  })
  const upgradeMutation = useMutation({
    mutationFn: upgradeSelfServiceGroup,
    onSuccess: (response) => {
      setCheckResult(null)
      queryClient.invalidateQueries({ queryKey: SELF_SERVICE_QUERY_KEY })
      toast.success(t('Group upgraded successfully'))
      if (response.data.current_group) {
        queryClient.setQueryData<SelfServiceSelfInfo>(
          SELF_SERVICE_QUERY_KEY,
          (current) =>
            current
              ? { ...current, current_group: response.data.current_group }
              : current
        )
      }
    },
    onError: () => toast.error(t('Unable to upgrade your group')),
  })

  if (infoQuery.isLoading) {
    return (
      <SectionPageLayout>
        <SectionPageLayout.Title>{t('Self-Service')}</SectionPageLayout.Title>
        <SectionPageLayout.Content>
          <LoadingState />
        </SectionPageLayout.Content>
      </SectionPageLayout>
    )
  }
  if (infoQuery.isError || !info) {
    return (
      <SectionPageLayout>
        <SectionPageLayout.Title>{t('Self-Service')}</SectionPageLayout.Title>
        <SectionPageLayout.Content>
          <ErrorState
            description={t('Unable to load self-service information.')}
            onRetry={() => infoQuery.refetch()}
          />
        </SectionPageLayout.Content>
      </SectionPageLayout>
    )
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Self-Service')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button
          variant='outline'
          onClick={() => infoQuery.refetch()}
          disabled={infoQuery.isFetching}
        >
          <RefreshCw className='size-4' />
          {t('Refresh')}
        </Button>
        <Button
          onClick={() => checkMutation.mutate()}
          disabled={
            !info?.enabled || checkMutation.isPending || infoQuery.isLoading
          }
        >
          <CheckCircle2 className='size-4' />
          {checkMutation.isPending ? t('Checking...') : t('Check and refund')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='mx-auto flex w-full max-w-7xl flex-col gap-4'>
          {!info.enabled && (
            <div className='rounded-lg border border-amber-500/40 bg-amber-500/5 px-4 py-3 text-sm'>
              {t('Self-service is currently disabled.')}
            </div>
          )}
          <div className='grid gap-3 sm:grid-cols-2 xl:grid-cols-4'>
            <Metric
              label={t('Current Group')}
              value={info.current_group || '—'}
            />
            <Metric
              label={t('Available Balance')}
              value={formatQuota(info.quota)}
            />
            <Metric
              label={t('Total Usage')}
              value={formatQuota(info.total_quota)}
              hint={t('Remaining balance plus consumed quota')}
            />
            <Metric
              label={t('Total Refunded')}
              value={formatQuota(info.total_refunded_quota)}
            />
          </div>

          <div className='grid gap-4 xl:grid-cols-[minmax(0,1.2fr)_minmax(320px,0.8fr)]'>
            <Card>
              <CardHeader>
                <CardTitle>{t('Empty-output refund')}</CardTitle>
                <CardDescription>
                  {t(
                    'Find eligible empty responses and return their charged quota.'
                  )}
                </CardDescription>
              </CardHeader>
              <CardContent className='space-y-4'>
                <div className='grid gap-3 sm:grid-cols-3'>
                  <Metric
                    label={t('Lookback window')}
                    value={`${formatNumber(info.config.lookback_hours)} ${t('hours')}`}
                  />
                  <Metric
                    label={t('Refund rate')}
                    value={`${formatNumber(info.config.refund_percent)}%`}
                  />
                  <Metric
                    label={t('Daily refund limit')}
                    value={formatNumber(info.config.daily_refund_limit)}
                  />
                </div>
                {checkResult && (
                  <div className='grid gap-3 sm:grid-cols-2 xl:grid-cols-4'>
                    <Metric
                      label={t('Scanned records')}
                      value={formatNumber(checkResult.scanned_count)}
                    />
                    <Metric
                      label={t('Eligible records')}
                      value={formatNumber(checkResult.candidate_count)}
                    />
                    <Metric
                      label={t('Refunded records')}
                      value={formatNumber(checkResult.refunded_count)}
                    />
                    <Metric
                      label={t('Refunded quota')}
                      value={formatQuota(checkResult.refunded_quota)}
                    />
                  </div>
                )}
                <IssueRecords records={checkResult?.records ?? []} />
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>{t('Group upgrade')}</CardTitle>
                <CardDescription>
                  {t('Progress is based on your remaining and consumed quota.')}
                </CardDescription>
              </CardHeader>
              <CardContent className='space-y-5'>
                <UpgradeProgress info={info} />
                {info.upgrade_offer && (
                  <div className='rounded-lg border p-3'>
                    <div className='flex items-center justify-between gap-3'>
                      <div>
                        <div className='font-medium'>
                          {t('Eligible for')} {info.upgrade_offer.target_group}
                        </div>
                        {info.upgrade_offer.description && (
                          <p className='text-muted-foreground mt-1 text-sm'>
                            {info.upgrade_offer.description}
                          </p>
                        )}
                      </div>
                      <Button
                        onClick={() => upgradeMutation.mutate()}
                        disabled={upgradeMutation.isPending}
                      >
                        <ArrowUpRight className='size-4' />
                        {upgradeMutation.isPending
                          ? t('Upgrading...')
                          : t('Upgrade')}
                      </Button>
                    </div>
                  </div>
                )}
                <div className='space-y-2'>
                  <h3 className='text-sm font-medium'>
                    {t('Upgrade thresholds')}
                  </h3>
                  {info.upgrade_rules.filter((rule) => rule.enabled).length ===
                  0 ? (
                    <p className='text-muted-foreground text-sm'>
                      {t('No upgrade rules configured')}
                    </p>
                  ) : (
                    <ul className='space-y-2'>
                      {info.upgrade_rules
                        .filter((rule) => rule.enabled)
                        .map((rule) => (
                          <li
                            key={rule.id || rule.target_group}
                            className='flex flex-wrap items-center justify-between gap-2 rounded-md border px-3 py-2 text-sm'
                          >
                            <span className='flex items-center gap-2'>
                              <Badge variant='secondary'>
                                {rule.target_group}
                              </Badge>
                              {rule.description && (
                                <span className='text-muted-foreground'>
                                  {rule.description}
                                </span>
                              )}
                            </span>
                            <span>{formatQuota(rule.threshold_quota)}</span>
                          </li>
                        ))}
                    </ul>
                  )}
                </div>
              </CardContent>
            </Card>
          </div>
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
