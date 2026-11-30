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
import { Plus, Save, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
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
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  formatNumber,
  formatQuota,
  formatTimestampToDate,
  parseQuotaFromDollars,
  quotaUnitsToDollars,
} from '@/lib/format'

import {
  getSelfServiceAdminConfig,
  getSelfServiceClaimAttempts,
  getSelfServiceRefundHistories,
  getSelfServiceUpgradeHistories,
  updateSelfServiceConfig,
  updateSelfServiceRules,
} from './api'
import type {
  SelfServiceClaimAttempt,
  SelfServiceConfig,
  SelfServiceRefundHistory,
  SelfServiceUpgradeHistory,
  SelfServiceUpgradeRule,
} from './types'

const ADMIN_QUERY_KEY = ['self-service', 'admin']
const PAGE = { p: 1, page_size: 20 }

const DEFAULT_CONFIG: SelfServiceConfig = {
  enabled: true,
  lookback_hours: 24,
  max_refunds_per_claim: 10,
  daily_refund_limit: 10,
  display_limit: 10,
  refund_percent: 100,
  exclude_models: 'gpt-image,dall-e',
  scan_limit: 200,
}

type EditableRule = {
  id?: number
  key: string
  threshold_amount: number
  target_group: string
  description: string
}

let nextRuleKey = 0

function ConfigSettings(props: {
  config: SelfServiceConfig
  saving: boolean
  onSave: (config: SelfServiceConfig) => void
}) {
  const { t } = useTranslation()
  const [config, setConfig] = useState(props.config)
  useEffect(() => setConfig(props.config), [props.config])
  const patch = (values: Partial<SelfServiceConfig>) =>
    setConfig((current) => ({ ...current, ...values }))

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Self-Service Settings')}</CardTitle>
        <CardDescription>
          {t('Control empty-output refund eligibility and limits.')}
        </CardDescription>
      </CardHeader>
      <CardContent className='space-y-5'>
        <div className='flex items-center justify-between gap-4 rounded-lg border p-3'>
          <div>
            <div className='font-medium'>{t('Enable Self-Service')}</div>
            <p className='text-muted-foreground mt-1 text-sm'>
              {t('Allow users to check records and upgrade their groups.')}
            </p>
          </div>
          <Switch
            aria-label={t('Enable Self-Service')}
            checked={config.enabled}
            onCheckedChange={(enabled) => patch({ enabled })}
          />
        </div>
        <div className='grid gap-4 sm:grid-cols-2 xl:grid-cols-3'>
          <NumberField
            label={t('Lookback Hours')}
            value={config.lookback_hours}
            min={1}
            max={720}
            onChange={(lookback_hours) => patch({ lookback_hours })}
          />
          <NumberField
            label={t('Daily Refund Limit')}
            value={config.daily_refund_limit}
            min={1}
            max={1000}
            onChange={(daily_refund_limit) => patch({ daily_refund_limit })}
          />
          <NumberField
            label={t('Max Refunds Per Check')}
            value={config.max_refunds_per_claim}
            min={1}
            max={100}
            onChange={(max_refunds_per_claim) =>
              patch({ max_refunds_per_claim })
            }
          />
          <NumberField
            label={t('Display Limit')}
            value={config.display_limit}
            min={1}
            max={100}
            onChange={(display_limit) => patch({ display_limit })}
          />
          <NumberField
            label={t('Refund Percent')}
            value={config.refund_percent}
            min={1}
            max={100}
            onChange={(refund_percent) => patch({ refund_percent })}
          />
          <NumberField
            label={t('Scan Limit')}
            value={config.scan_limit}
            min={1}
            max={1000}
            onChange={(scan_limit) => patch({ scan_limit })}
          />
        </div>
        <div className='space-y-2'>
          <Label htmlFor='self-service-excluded-models'>
            {t('Excluded Models')}
          </Label>
          <Input
            id='self-service-excluded-models'
            value={config.exclude_models}
            onChange={(event) => patch({ exclude_models: event.target.value })}
            placeholder='gpt-image,dall-e'
            maxLength={2048}
          />
          <p className='text-muted-foreground text-xs'>
            {t('Comma-separated model names or name fragments.')}
          </p>
        </div>
        <Button onClick={() => props.onSave(config)} disabled={props.saving}>
          <Save className='size-4' />
          {props.saving ? t('Saving...') : t('Save Settings')}
        </Button>
      </CardContent>
    </Card>
  )
}

function NumberField(props: {
  label: string
  value: number
  min: number
  max: number
  onChange: (value: number) => void
}) {
  const id = `self-service-${props.label.toLowerCase().replaceAll(' ', '-')}`
  return (
    <div className='space-y-2'>
      <Label htmlFor={id}>{props.label}</Label>
      <Input
        id={id}
        type='number'
        min={props.min}
        max={props.max}
        value={props.value}
        onChange={(event) => props.onChange(Number(event.target.value))}
      />
    </div>
  )
}

function UpgradeRules(props: {
  rules: SelfServiceUpgradeRule[]
  saving: boolean
  onSave: (rules: EditableRule[]) => void
}) {
  const { t } = useTranslation()
  const [rules, setRules] = useState<EditableRule[]>([])
  useEffect(() => {
    setRules(
      props.rules
        .filter((rule) => rule.enabled)
        .map((rule) => ({
          id: rule.id,
          key: `rule-${rule.id}`,
          threshold_amount: quotaUnitsToDollars(rule.threshold_quota),
          target_group: rule.target_group,
          description: rule.description,
        }))
    )
  }, [props.rules])

  const updateRule = (index: number, values: Partial<EditableRule>) => {
    setRules((current) =>
      current.map((rule, ruleIndex) =>
        ruleIndex === index ? { ...rule, ...values } : rule
      )
    )
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('Upgrade Rules')}</CardTitle>
        <CardDescription>
          {t('Set cumulative quota thresholds and their target groups.')}
        </CardDescription>
      </CardHeader>
      <CardContent className='space-y-4'>
        {rules.length === 0 && (
          <p className='text-muted-foreground rounded-md border px-3 py-5 text-center text-sm'>
            {t('No upgrade rules configured')}
          </p>
        )}
        <div className='space-y-3'>
          {rules.map((rule, index) => (
            <div
              key={rule.key}
              className='grid gap-3 rounded-lg border p-3 sm:grid-cols-[minmax(0,0.8fr)_minmax(0,0.8fr)_minmax(0,1.2fr)_auto]'
            >
              <Input
                type='number'
                min={0.0001}
                step='any'
                aria-label={`${t('Threshold Amount')} ${index + 1}`}
                value={rule.threshold_amount}
                onChange={(event) =>
                  updateRule(index, {
                    threshold_amount: Number(event.target.value),
                  })
                }
                placeholder={t('Threshold Amount')}
              />
              <Input
                aria-label={`${t('Target Group')} ${index + 1}`}
                value={rule.target_group}
                onChange={(event) =>
                  updateRule(index, { target_group: event.target.value })
                }
                placeholder={t('Target Group')}
              />
              <Input
                aria-label={`${t('Description')} ${index + 1}`}
                value={rule.description}
                onChange={(event) =>
                  updateRule(index, { description: event.target.value })
                }
                placeholder={t('Description')}
              />
              <Button
                type='button'
                variant='outline'
                size='icon'
                aria-label={`${t('Remove rule')} ${index + 1}`}
                onClick={() =>
                  setRules((current) => current.filter((_, i) => i !== index))
                }
              >
                <Trash2 className='size-4' />
              </Button>
            </div>
          ))}
        </div>
        <div className='flex flex-wrap gap-2'>
          <Button
            type='button'
            variant='outline'
            onClick={() =>
              setRules((current) => [
                ...current,
                {
                  key: `new-${++nextRuleKey}`,
                  threshold_amount: 1,
                  target_group: '',
                  description: '',
                },
              ])
            }
            disabled={rules.length >= 50}
          >
            <Plus className='size-4' />
            {t('Add Rule')}
          </Button>
          <Button onClick={() => props.onSave(rules)} disabled={props.saving}>
            <Save className='size-4' />
            {props.saving ? t('Saving...') : t('Save Rules')}
          </Button>
        </div>
      </CardContent>
    </Card>
  )
}

function StatCard(props: { label: string; value: string }) {
  return (
    <div className='rounded-lg border p-3'>
      <div className='text-muted-foreground text-xs'>{props.label}</div>
      <div className='mt-1 text-lg font-semibold'>{props.value}</div>
    </div>
  )
}

function HistoryTable(props: {
  items: (
    | SelfServiceClaimAttempt
    | SelfServiceRefundHistory
    | SelfServiceUpgradeHistory
  )[]
  kind: 'attempt' | 'refund' | 'upgrade'
}) {
  const { t } = useTranslation()
  return (
    <div className='overflow-x-auto'>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('Time')}</TableHead>
            <TableHead>{t('User')}</TableHead>
            {props.kind === 'attempt' && (
              <>
                <TableHead>{t('Scanned')}</TableHead>
                <TableHead>{t('Refunded')}</TableHead>
              </>
            )}
            {props.kind === 'refund' && (
              <>
                <TableHead>{t('Model')}</TableHead>
                <TableHead>{t('Refunded')}</TableHead>
              </>
            )}
            {props.kind === 'upgrade' && (
              <>
                <TableHead>{t('From group')}</TableHead>
                <TableHead>{t('To group')}</TableHead>
                <TableHead>{t('Total quota')}</TableHead>
              </>
            )}
            <TableHead>{t('Status')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {props.items.map((item) => {
            const createdAt = item.created_at
            return (
              <TableRow key={item.id}>
                <TableCell className='whitespace-nowrap'>
                  {formatTimestampToDate(createdAt)}
                </TableCell>
                <TableCell>{item.username || item.user_id}</TableCell>
                {props.kind === 'attempt' && (
                  <>
                    <TableCell>
                      {formatNumber(
                        (item as SelfServiceClaimAttempt).scanned_count
                      )}
                    </TableCell>
                    <TableCell>
                      {formatQuota(
                        (item as SelfServiceClaimAttempt).refunded_quota
                      )}
                    </TableCell>
                  </>
                )}
                {props.kind === 'refund' && (
                  <>
                    <TableCell>
                      {(item as SelfServiceRefundHistory).model_name || '—'}
                    </TableCell>
                    <TableCell>
                      {formatQuota(
                        (item as SelfServiceRefundHistory).refunded_quota
                      )}
                    </TableCell>
                  </>
                )}
                {props.kind === 'upgrade' && (
                  <>
                    <TableCell>
                      {(item as SelfServiceUpgradeHistory).from_group}
                    </TableCell>
                    <TableCell>
                      {(item as SelfServiceUpgradeHistory).to_group}
                    </TableCell>
                    <TableCell>
                      {formatQuota(
                        (item as SelfServiceUpgradeHistory).total_quota
                      )}
                    </TableCell>
                  </>
                )}
                <TableCell>
                  <Badge
                    variant={item.status === 'success' ? 'default' : 'outline'}
                  >
                    {t(item.status)}
                  </Badge>
                </TableCell>
              </TableRow>
            )
          })}
          {props.items.length === 0 && (
            <TableRow>
              <TableCell
                colSpan={props.kind === 'upgrade' ? 6 : 5}
                className='text-muted-foreground py-8 text-center'
              >
                {t('No records to display')}
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
    </div>
  )
}

function HistoryResult(props: {
  isLoading: boolean
  isError: boolean
  refetch: () => void
  items: (
    | SelfServiceClaimAttempt
    | SelfServiceRefundHistory
    | SelfServiceUpgradeHistory
  )[]
  kind: 'attempt' | 'refund' | 'upgrade'
  errorMessage: string
}) {
  const { t } = useTranslation()
  if (props.isError) {
    return (
      <ErrorState description={t(props.errorMessage)} onRetry={props.refetch} />
    )
  }
  if (props.isLoading) {
    return <LoadingState />
  }
  return <HistoryTable items={props.items} kind={props.kind} />
}

export function SelfServiceAdmin() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const adminQuery = useQuery({
    queryKey: ADMIN_QUERY_KEY,
    queryFn: async () => (await getSelfServiceAdminConfig()).data,
    retry: false,
  })
  const attemptsQuery = useQuery({
    queryKey: [...ADMIN_QUERY_KEY, 'attempts'],
    queryFn: async () => (await getSelfServiceClaimAttempts(PAGE)).data,
    retry: false,
  })
  const refundsQuery = useQuery({
    queryKey: [...ADMIN_QUERY_KEY, 'refunds'],
    queryFn: async () => (await getSelfServiceRefundHistories(PAGE)).data,
    retry: false,
  })
  const upgradesQuery = useQuery({
    queryKey: [...ADMIN_QUERY_KEY, 'upgrades'],
    queryFn: async () => (await getSelfServiceUpgradeHistories(PAGE)).data,
    retry: false,
  })
  const saveConfig = useMutation({
    mutationFn: updateSelfServiceConfig,
    onSuccess: () => {
      toast.success(t('Settings saved'))
      queryClient.invalidateQueries({ queryKey: ADMIN_QUERY_KEY })
    },
    onError: () => toast.error(t('Unable to save settings')),
  })
  const saveRules = useMutation({
    mutationFn: (rules: EditableRule[]) =>
      updateSelfServiceRules(
        rules.map((rule) => ({
          threshold_quota: parseQuotaFromDollars(Number(rule.threshold_amount)),
          target_group: rule.target_group.trim(),
          description: rule.description.trim(),
        }))
      ),
    onSuccess: () => {
      toast.success(t('Upgrade rules saved'))
      queryClient.invalidateQueries({ queryKey: ADMIN_QUERY_KEY })
    },
    onError: () => toast.error(t('Unable to save upgrade rules')),
  })

  if (adminQuery.isLoading) {
    return <LoadingState />
  }
  if (adminQuery.isError || !adminQuery.data) {
    return (
      <ErrorState
        description={t('Unable to load self-service settings.')}
        onRetry={() => adminQuery.refetch()}
      />
    )
  }

  const config = adminQuery.data.config ?? DEFAULT_CONFIG
  const stats = adminQuery.data.stats ?? {}
  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        {t('Self-Service Administration')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Content>
        <div className='mx-auto flex w-full max-w-7xl flex-col gap-4'>
          <div className='grid gap-3 sm:grid-cols-2 xl:grid-cols-4'>
            <StatCard
              label={t('Today Refunds')}
              value={formatNumber(stats.today_refunds ?? 0)}
            />
            <StatCard
              label={t('Today Refunded Quota')}
              value={formatQuota(stats.today_refund_quota ?? 0)}
            />
            <StatCard
              label={t('Total Refunds')}
              value={formatNumber(stats.total_refunds ?? 0)}
            />
            <StatCard
              label={t('Total Upgrades')}
              value={formatNumber(stats.total_upgrades ?? 0)}
            />
          </div>

          <ConfigSettings
            config={config}
            saving={saveConfig.isPending}
            onSave={(next) => saveConfig.mutate(next)}
          />
          <UpgradeRules
            rules={adminQuery.data.rules ?? []}
            saving={saveRules.isPending}
            onSave={(rules) => saveRules.mutate(rules)}
          />

          <Card>
            <CardHeader>
              <CardTitle>{t('Self-Service History')}</CardTitle>
              <CardDescription>
                {t(
                  'Review user refund claims, refunded requests, and group upgrades.'
                )}
              </CardDescription>
            </CardHeader>
            <CardContent>
              <Tabs defaultValue='attempts'>
                <TabsList className='w-full sm:w-auto'>
                  <TabsTrigger value='attempts'>
                    {t('Claim attempts')}
                  </TabsTrigger>
                  <TabsTrigger value='refunds'>{t('Refunds')}</TabsTrigger>
                  <TabsTrigger value='upgrades'>{t('Upgrades')}</TabsTrigger>
                </TabsList>
                <TabsContent value='attempts' className='mt-4'>
                  <HistoryResult
                    isError={attemptsQuery.isError}
                    isLoading={attemptsQuery.isLoading}
                    refetch={() => attemptsQuery.refetch()}
                    items={attemptsQuery.data?.items ?? []}
                    kind='attempt'
                    errorMessage='Unable to load claim attempts.'
                  />
                </TabsContent>
                <TabsContent value='refunds' className='mt-4'>
                  <HistoryResult
                    isError={refundsQuery.isError}
                    isLoading={refundsQuery.isLoading}
                    refetch={() => refundsQuery.refetch()}
                    items={refundsQuery.data?.items ?? []}
                    kind='refund'
                    errorMessage='Unable to load refund history.'
                  />
                </TabsContent>
                <TabsContent value='upgrades' className='mt-4'>
                  <HistoryResult
                    isError={upgradesQuery.isError}
                    isLoading={upgradesQuery.isLoading}
                    refetch={() => upgradesQuery.refetch()}
                    items={upgradesQuery.data?.items ?? []}
                    kind='upgrade'
                    errorMessage='Unable to load upgrade history.'
                  />
                </TabsContent>
              </Tabs>
            </CardContent>
          </Card>
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
