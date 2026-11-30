/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.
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

import {
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

const schema = z.object({
  inviteeRewardRequireRecharge: z.boolean(),
  inviterWithdrawRequireInviteeRecharge: z.boolean(),
  unrechargedWithdrawRatio: z.coerce.number().int().min(0).max(100),
  rechargedWithdrawRatio: z.coerce.number().int().min(0).max(100),
})

type Values = z.infer<typeof schema>

export function AffiliateSettingsSection({ defaultValues }: { defaultValues: Values }) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const form = useForm<Values>({
    resolver: zodResolver(schema) as unknown as Resolver<Values>,
    defaultValues,
  })
  const { isDirty, isSubmitting } = form.formState
  const withdrawalRulesEnabled = form.watch('inviterWithdrawRequireInviteeRecharge')

  async function onSubmit(values: Values) {
    const valuesByKey: Array<[keyof Values, string, string]> = [
      ['inviteeRewardRequireRecharge', 'affiliate_setting.invitee_reward_require_recharge', String(values.inviteeRewardRequireRecharge)],
      ['inviterWithdrawRequireInviteeRecharge', 'affiliate_setting.inviter_withdraw_require_invitee_recharge', String(values.inviterWithdrawRequireInviteeRecharge)],
      ['unrechargedWithdrawRatio', 'affiliate_setting.unrecharged_withdraw_ratio', String(values.unrechargedWithdrawRatio)],
      ['rechargedWithdrawRatio', 'affiliate_setting.recharged_withdraw_ratio', String(values.rechargedWithdrawRatio)],
    ]
    const updates = valuesByKey
      .filter(([field]) => values[field] !== defaultValues[field])
      .map(([, key, value]) => ({ key, value }))
    if (updates.length === 0) {
      toast.info(t('No changes to save'))
      return
    }
    for (const update of updates) await updateOption.mutateAsync(update)
    form.reset(values)
  }

  return (
    <SettingsSection title={t('Affiliate reward rules')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)} autoComplete='off'>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending || isSubmitting}
            isSaveDisabled={!isDirty}
            saveLabel='Save affiliate settings'
          />
          <FormField
            control={form.control}
            name='inviteeRewardRequireRecharge'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Require invitee recharge for invitee bonus')}</FormLabel>
                  <FormDescription>{t('The invitee bonus is granted after the first successful recharge')}</FormDescription>
                </SettingsSwitchContent>
                <FormControl><Switch checked={field.value} onCheckedChange={field.onChange} /></FormControl>
              </SettingsSwitchItem>
            )}
          />
          <FormField
            control={form.control}
            name='inviterWithdrawRequireInviteeRecharge'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Require invitee recharge to unlock inviter withdrawal')}</FormLabel>
                  <FormDescription>{t('Legacy balances remain fully withdrawable')}</FormDescription>
                </SettingsSwitchContent>
                <FormControl><Switch checked={field.value} onCheckedChange={field.onChange} /></FormControl>
              </SettingsSwitchItem>
            )}
          />
          {withdrawalRulesEnabled && (
            <div className='grid gap-6 sm:grid-cols-2'>
              <FormField
                control={form.control}
                name='unrechargedWithdrawRatio'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Unrecharged inviter withdrawal ratio (%)')}</FormLabel>
                    <FormControl><Input type='number' min={0} max={100} {...field} /></FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name='rechargedWithdrawRatio'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Recharged inviter withdrawal ratio (%)')}</FormLabel>
                    <FormControl><Input type='number' min={0} max={100} {...field} /></FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>
          )}
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
