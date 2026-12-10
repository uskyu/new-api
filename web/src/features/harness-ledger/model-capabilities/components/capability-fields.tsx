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
import type { ReactNode } from 'react'
import type { UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { TagInput } from '@/components/tag-input'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'

import {
  MODEL_CAPABILITY_INPUT_MODE_LABEL_KEYS,
  MODEL_CAPABILITY_KIND_LABEL_KEYS,
  MODEL_CAPABILITY_RESOURCE_POOL_OPTIONS,
  getModelCapabilityInputModeOptions,
  getModelCapabilityKindForResourcePool,
} from '../constants'
import {
  applyResourcePoolToFormValues,
  type CapabilityFormValues,
} from '../lib/form'
import { CheckableBadgeGroup } from './checkable-badge-group'

interface FormSectionProps {
  form: UseFormReturn<CapabilityFormValues>
}

interface BasicCapabilityFieldsProps extends FormSectionProps {
  unmatchedRequestContract?: boolean
}

function FormSection(props: {
  title: string
  description?: string
  children: ReactNode
}) {
  return (
    <section className='space-y-3'>
      <div className='space-y-1'>
        <h3 className='text-sm font-semibold'>{props.title}</h3>
        {props.description ? (
          <p className='text-muted-foreground text-xs'>{props.description}</p>
        ) : null}
      </div>
      {props.children}
    </section>
  )
}

export function BasicCapabilityFields(props: BasicCapabilityFieldsProps) {
  const { t } = useTranslation()
  const resourcePool = props.form.watch('resource_pool')
  const kind = getModelCapabilityKindForResourcePool(
    resourcePool,
    props.form.watch('kind')
  )
  const inputModeOptions = getModelCapabilityInputModeOptions(kind)

  return (
    <FormSection
      title={t('Basic information')}
      description={t(
        'Identify the model and the values it accepts. Arrays can be edited as tags.'
      )}
    >
      <div className='grid gap-3 sm:grid-cols-2'>
        <FormField
          control={props.form.control}
          name='model_name'
          render={({ field }) => (
            <FormItem>
              <FormLabel required>{t('Model ID')}</FormLabel>
              <FormControl>
                <Input
                  placeholder={t('e.g. gpt-4o, seedance-1.0-pro')}
                  autoComplete='off'
                  {...field}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={props.form.control}
          name='resource_pool'
          render={({ field }) => (
            <FormItem>
              <FormLabel required>{t('Resource pool')}</FormLabel>
              <Select
                value={field.value}
                onValueChange={(value) => {
                  const pool = value ?? ''
                  field.onChange(pool)
                  const next = applyResourcePoolToFormValues(
                    props.form.getValues(),
                    pool
                  )
                  props.form.setValue('kind', next.kind, {
                    shouldDirty: true,
                    shouldValidate: true,
                  })
                  props.form.setValue('input_modes', next.input_modes, {
                    shouldDirty: true,
                  })
                  props.form.setValue('verification', next.verification, {
                    shouldDirty: true,
                  })
                  props.form.setValue('duration_min', next.duration_min, {
                    shouldDirty: true,
                  })
                  props.form.setValue('duration_max', next.duration_max, {
                    shouldDirty: true,
                  })
                  props.form.setValue(
                    'fixed_durations',
                    next.fixed_durations,
                    { shouldDirty: true }
                  )
                  props.form.setValue(
                    'max_reference_videos',
                    next.max_reference_videos,
                    { shouldDirty: true }
                  )
                  props.form.setValue(
                    'max_reference_audios',
                    next.max_reference_audios,
                    { shouldDirty: true }
                  )
                  props.form.setValue(
                    'supports_auto_duration',
                    next.supports_auto_duration,
                    { shouldDirty: true }
                  )
                }}
              >
                <FormControl>
                  <SelectTrigger className='w-full'>
                    <SelectValue placeholder={t('Select a resource pool')} />
                  </SelectTrigger>
                </FormControl>
                <SelectContent>
                  {MODEL_CAPABILITY_RESOURCE_POOL_OPTIONS.map((pool) => (
                    <SelectItem key={pool} value={pool}>
                      {pool}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <FormDescription>
                {t('Use video, image, or plan for media capabilities.')}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={props.form.control}
          name='kind'
          render={() => (
            <FormItem>
              <FormLabel>{t('Type')}</FormLabel>
              <FormControl>
                <Input
                  readOnly
                  tabIndex={-1}
                  aria-readonly='true'
                  className='bg-muted/40'
                  value={
                    resourcePool
                      ? t(MODEL_CAPABILITY_KIND_LABEL_KEYS[kind] ?? kind)
                      : '—'
                  }
                />
              </FormControl>
              <FormDescription>
                {t('Derived from the resource pool and not editable.')}
              </FormDescription>
              {props.unmatchedRequestContract ? (
                <p className='text-warning text-xs'>
                  {t('Protocol not matched; R&D must supply it after saving')}
                </p>
              ) : null}
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={props.form.control}
          name='input_modes'
          render={({ field }) => (
            <FormItem className='sm:col-span-2'>
              <FormLabel>{t('Input modes')}</FormLabel>
              <CheckableBadgeGroup
                options={inputModeOptions}
                value={field.value}
                onChange={field.onChange}
                labelKeys={MODEL_CAPABILITY_INPUT_MODE_LABEL_KEYS}
              />
              <FormDescription>
                {t('Modes this model accepts in requests.')}
              </FormDescription>
              <p className='text-muted-foreground rounded-md border border-dashed px-3 py-2 text-xs'>
                {t(
                  'First frame and last frame support are derived from the selected input modes.'
                )}
              </p>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={props.form.control}
          name='aspect_ratios'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Aspect ratios')}</FormLabel>
              <FormControl>
                <TagInput
                  value={field.value}
                  onChange={field.onChange}
                  placeholder={t('e.g. 16:9, 9:16, 1:1')}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        <FormField
          control={props.form.control}
          name='resolutions'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Resolutions')}</FormLabel>
              <FormControl>
                <TagInput
                  value={field.value}
                  onChange={field.onChange}
                  placeholder={t('e.g. 1280x720, 1920x1080')}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
      </div>
    </FormSection>
  )
}

export function GenerationCapabilityFields(props: FormSectionProps) {
  const { t } = useTranslation()

  return (
    <FormSection
      title={t('Generation limits')}
      description={t(
        'Optional integer duration limits. Leave a field blank when it does not apply.'
      )}
    >
      <div className='grid gap-3 sm:grid-cols-2'>
        <FormField
          control={props.form.control}
          name='duration_min'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Minimum duration (seconds)')}</FormLabel>
              <FormControl>
                <Input type='number' min={0} step={1} {...field} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={props.form.control}
          name='duration_max'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Maximum duration (seconds)')}</FormLabel>
              <FormControl>
                <Input type='number' min={0} step={1} {...field} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={props.form.control}
          name='fixed_durations'
          render={({ field }) => (
            <FormItem className='sm:col-span-2'>
              <FormLabel>{t('Fixed durations (seconds)')}</FormLabel>
              <FormControl>
                <TagInput
                  value={field.value}
                  onChange={field.onChange}
                  placeholder={t('e.g. 4, 8, 12')}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'Use this when the provider only accepts a fixed set of whole-second durations instead of a range.'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      </div>

      <FormField
        control={props.form.control}
        name='supports_auto_duration'
        render={({ field }) => (
          <FormItem className='flex flex-row items-center justify-between gap-3 rounded-lg border p-3'>
            <div className='space-y-0.5'>
              <FormLabel>{t('Automatic duration')}</FormLabel>
              <FormDescription>
                {t(
                  'The provider accepts seconds=-1 and chooses the duration automatically.'
                )}
              </FormDescription>
            </div>
            <FormControl>
              <Switch checked={field.value} onCheckedChange={field.onChange} />
            </FormControl>
          </FormItem>
        )}
      />
    </FormSection>
  )
}

export function ReferenceLimitsCapabilityFields(props: FormSectionProps) {
  const { t } = useTranslation()
  const kind = getModelCapabilityKindForResourcePool(
    props.form.watch('resource_pool'),
    props.form.watch('kind')
  )
  const isVideo = kind === 'video'

  return (
    <FormSection
      title={t('Reference limits')}
      description={t(
        'Limits for reference material accepted in a request. Leave a field blank when it does not apply.'
      )}
    >
      <div className='grid gap-3 sm:grid-cols-2'>
        <FormField
          control={props.form.control}
          name='max_reference_images'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Maximum reference images')}</FormLabel>
              <FormControl>
                <Input type='number' min={0} step={1} {...field} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        {isVideo ? (
          <>
            <FormField
              control={props.form.control}
              name='max_reference_videos'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Maximum reference videos')}</FormLabel>
                  <FormControl>
                    <Input type='number' min={0} step={1} {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={props.form.control}
              name='max_reference_audios'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Maximum reference audios')}</FormLabel>
                  <FormControl>
                    <Input type='number' min={0} step={1} {...field} />
                  </FormControl>
                  <FormDescription>
                    {t('0 means the model does not accept reference audio.')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </>
        ) : null}
      </div>
    </FormSection>
  )
}
