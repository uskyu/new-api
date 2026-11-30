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
import { zodResolver } from '@hookform/resolvers/zod'
import { useForm, type Resolver } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

import {
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

type CheckinTier = { threshold: number; min_quota: number; max_quota: number }

function parseTierList(value: string): CheckinTier[] | undefined {
  try {
    const parsed: unknown = JSON.parse(value)
    if (!Array.isArray(parsed)) return undefined
    if (
      !parsed.every(
        (tier) =>
          typeof tier === 'object' &&
          tier !== null &&
          Number.isInteger(tier.threshold) &&
          tier.threshold >= 0 &&
          Number.isInteger(tier.min_quota) &&
          tier.min_quota >= 0 &&
          Number.isInteger(tier.max_quota) &&
          tier.max_quota >= tier.min_quota
      )
    ) {
      return undefined
    }
    return parsed as CheckinTier[]
  } catch {
    return undefined
  }
}

const tierText = z.string().refine((value) => parseTierList(value) !== undefined, {
  message: 'Use a JSON array of { threshold, min_quota, max_quota } objects',
})

const schema = z.object({
  enabled: z.boolean(),
  minQuota: z.coerce.number().int().min(0),
  maxQuota: z.coerce.number().int().min(0),
  captchaEnabled: z.boolean(),
  captchaKind: z.enum(['math', 'digit']),
  bonusEnabled: z.boolean(),
  bonusMetric: z.enum(['request_count', 'quota_consumed']),
  requestCountTiers: tierText,
  quotaConsumedTiers: tierText,
})

type Values = z.infer<typeof schema>

export function CheckinSettingsSection({
  defaultValues,
}: {
  defaultValues: {
    enabled: boolean
    minQuota: number
    maxQuota: number
    captchaEnabled: boolean
    captchaKind: 'math' | 'digit'
    bonusEnabled: boolean
    bonusMetric: 'request_count' | 'quota_consumed'
    requestCountTiers: string
    quotaConsumedTiers: string
  }
}) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()

  const form = useForm<Values>({
    resolver: zodResolver(schema) as unknown as Resolver<Values>,
    defaultValues: {
      enabled: defaultValues.enabled,
      minQuota: defaultValues.minQuota,
      maxQuota: defaultValues.maxQuota,
      captchaEnabled: defaultValues.captchaEnabled,
      captchaKind: defaultValues.captchaKind,
      bonusEnabled: defaultValues.bonusEnabled,
      bonusMetric: defaultValues.bonusMetric,
      requestCountTiers: defaultValues.requestCountTiers || '[]',
      quotaConsumedTiers: defaultValues.quotaConsumedTiers || '[]',
    },
  })

  const { isDirty, isSubmitting } = form.formState
  const enabled = form.watch('enabled')
  const captchaEnabled = form.watch('captchaEnabled')
  const bonusEnabled = form.watch('bonusEnabled')

  async function onSubmit(values: Values) {
    const updates: Array<{ key: string; value: string }> = []

    if (values.enabled !== defaultValues.enabled) {
      updates.push({
        key: 'checkin_setting.enabled',
        value: String(values.enabled),
      })
    }

    if (values.minQuota !== defaultValues.minQuota) {
      updates.push({
        key: 'checkin_setting.min_quota',
        value: String(values.minQuota),
      })
    }

    if (values.maxQuota !== defaultValues.maxQuota) {
      updates.push({
        key: 'checkin_setting.max_quota',
        value: String(values.maxQuota),
      })
    }

    const additionalUpdates: Array<[keyof Values, string, string]> = [
      ['captchaEnabled', 'checkin_setting.captcha_enabled', String(values.captchaEnabled)],
      ['captchaKind', 'checkin_setting.captcha_kind', values.captchaKind],
      ['bonusEnabled', 'checkin_setting.bonus_enabled', String(values.bonusEnabled)],
      ['bonusMetric', 'checkin_setting.bonus_metric', values.bonusMetric],
      ['requestCountTiers', 'checkin_setting.request_count_tiers', JSON.stringify(parseTierList(values.requestCountTiers))],
      ['quotaConsumedTiers', 'checkin_setting.quota_consumed_tiers', JSON.stringify(parseTierList(values.quotaConsumedTiers))],
    ]
    for (const [field, key, value] of additionalUpdates) {
      if (values[field] !== defaultValues[field]) updates.push({ key, value })
    }

    if (updates.length === 0) {
      toast.info(t('No changes to save'))
      return
    }

    for (const update of updates) {
      await updateOption.mutateAsync(update)
    }

    form.reset(values)
  }

  return (
    <SettingsSection title={t('Check-in Settings')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)} autoComplete='off'>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending || isSubmitting}
            isSaveDisabled={!isDirty}
            saveLabel='Save check-in settings'
          />
          <FormField
            control={form.control}
            name='enabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Enable check-in feature')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Allow users to check in daily for random quota rewards'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    disabled={updateOption.isPending || isSubmitting}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />

          {enabled && (
            <div className='grid gap-6 sm:grid-cols-2'>
              <FormField
                control={form.control}
                name='minQuota'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Minimum check-in quota')}</FormLabel>
                    <FormControl>
                      <Input
                        type='number'
                        min={0}
                        placeholder={t('1000')}
                        {...field}
                      />
                    </FormControl>
                    <FormDescription>
                      {t('Minimum quota amount awarded for check-in')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='maxQuota'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Maximum check-in quota')}</FormLabel>
                    <FormControl>
                      <Input
                        type='number'
                        min={0}
                        placeholder={t('10000')}
                        {...field}
                      />
                    </FormControl>
                    <FormDescription>
                      {t('Maximum quota amount awarded for check-in')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>
          )}
          {enabled && (
            <div className='space-y-5'>
              <FormField
                control={form.control}
                name='captchaEnabled'
                render={({ field }) => (
                  <SettingsSwitchItem>
                    <SettingsSwitchContent>
                      <FormLabel>{t('Enable local check-in captcha')}</FormLabel>
                      <FormDescription>
                        {t('Use a self-hosted image challenge for daily check-in')}
                      </FormDescription>
                    </SettingsSwitchContent>
                    <FormControl>
                      <Switch checked={field.value} onCheckedChange={field.onChange} />
                    </FormControl>
                  </SettingsSwitchItem>
                )}
              />
              {captchaEnabled && (
                <FormField
                  control={form.control}
                  name='captchaKind'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Check-in captcha type')}</FormLabel>
                      <Select value={field.value} onValueChange={field.onChange}>
                        <FormControl>
                          <SelectTrigger><SelectValue /></SelectTrigger>
                        </FormControl>
                        <SelectContent>
                          <SelectItem value='math'>{t('Math')}</SelectItem>
                          <SelectItem value='digit'>{t('Digits')}</SelectItem>
                        </SelectContent>
                      </Select>
                    </FormItem>
                  )}
                />
              )}
              <FormField
                control={form.control}
                name='bonusEnabled'
                render={({ field }) => (
                  <SettingsSwitchItem>
                    <SettingsSwitchContent>
                      <FormLabel>{t('Enable activity-tier check-in rewards')}</FormLabel>
                      <FormDescription>
                        {t('Reward ranges are selected using yesterday activity')}
                      </FormDescription>
                    </SettingsSwitchContent>
                    <FormControl>
                      <Switch checked={field.value} onCheckedChange={field.onChange} />
                    </FormControl>
                  </SettingsSwitchItem>
                )}
              />
              {bonusEnabled && (
                <div className='grid gap-5 sm:grid-cols-2'>
                  <FormField
                    control={form.control}
                    name='bonusMetric'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Activity metric')}</FormLabel>
                        <Select value={field.value} onValueChange={field.onChange}>
                          <FormControl>
                            <SelectTrigger><SelectValue /></SelectTrigger>
                          </FormControl>
                          <SelectContent>
                            <SelectItem value='request_count'>{t('Successful request count')}</SelectItem>
                            <SelectItem value='quota_consumed'>{t('Quota consumed')}</SelectItem>
                          </SelectContent>
                        </Select>
                      </FormItem>
                    )}
                  />
                  <p className='text-muted-foreground self-center text-sm'>
                    {t('Thresholds are inclusive; the highest matching tier is used.')}
                  </p>
                  <FormField
                    control={form.control}
                    name='requestCountTiers'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Request-count tiers')}</FormLabel>
                        <FormControl><Textarea rows={4} spellCheck={false} {...field} /></FormControl>
                        <FormDescription>{t('JSON array: threshold, min_quota, max_quota')}</FormDescription>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                  <FormField
                    control={form.control}
                    name='quotaConsumedTiers'
                    render={({ field }) => (
                      <FormItem>
                        <FormLabel>{t('Quota-consumed tiers')}</FormLabel>
                        <FormControl><Textarea rows={4} spellCheck={false} {...field} /></FormControl>
                        <FormDescription>{t('JSON array: threshold, min_quota, max_quota')}</FormDescription>
                        <FormMessage />
                      </FormItem>
                    )}
                  />
                </div>
              )}
            </div>
          )}
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
