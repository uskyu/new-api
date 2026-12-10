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
import { ChevronDown } from 'lucide-react'
import type { ReactNode } from 'react'
import type { UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { TagInput } from '@/components/tag-input'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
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
import { Textarea } from '@/components/ui/textarea'

import {
  MODEL_CAPABILITY_BILLING_BASIS_LABEL_KEYS,
  MODEL_CAPABILITY_BILLING_BASIS_OPTIONS,
  MODEL_CAPABILITY_INPUT_MODE_LABEL_KEYS,
  MODEL_CAPABILITY_KIND_LABEL_KEYS,
  MODEL_CAPABILITY_KIND_OPTIONS,
  MODEL_CAPABILITY_REFERENCE_VIDEO_BILLING_LABEL_KEYS,
  MODEL_CAPABILITY_REFERENCE_VIDEO_BILLING_OPTIONS,
  MODEL_CAPABILITY_RESOURCE_POOL_OPTIONS,
  getModelCapabilityInputModeOptions,
} from '../constants'
import type { CapabilityFormValues } from '../lib/form'
import { CheckableBadgeGroup } from './checkable-badge-group'

interface FormSectionProps {
  form: UseFormReturn<CapabilityFormValues>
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

export function BasicCapabilityFields(props: FormSectionProps) {
  const { t } = useTranslation()
  const inputModeOptions = getModelCapabilityInputModeOptions(
    props.form.watch('kind')
  )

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
              <FormLabel>{t('Resource pool')}</FormLabel>
              <Select value={field.value} onValueChange={field.onChange}>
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
          render={({ field }) => (
            <FormItem>
              <FormLabel required>{t('Type')}</FormLabel>
              <Select
                value={field.value}
                onValueChange={(value) => {
                  field.onChange(value)
                  const allowedModes = getModelCapabilityInputModeOptions(value)
                  const currentModes = props.form.getValues('input_modes')
                  props.form.setValue(
                    'input_modes',
                    currentModes.filter((mode) => allowedModes.includes(mode)),
                    { shouldDirty: true }
                  )
                  if (value === 'image') {
                    props.form.setValue('duration_min', '')
                    props.form.setValue('duration_max', '')
                    props.form.setValue('duration_step', '')
                    props.form.setValue('fixed_durations', [])
                    props.form.setValue('max_reference_videos', '')
                    props.form.setValue('supports_audio', false)
                    props.form.setValue('reference_video_billing', '')
                  }
                }}
              >
                <FormControl>
                  <SelectTrigger className='w-full'>
                    <SelectValue placeholder={t('Select a type')} />
                  </SelectTrigger>
                </FormControl>
                <SelectContent>
                  {MODEL_CAPABILITY_KIND_OPTIONS.map((kind) => (
                    <SelectItem key={kind} value={kind}>
                      {t(MODEL_CAPABILITY_KIND_LABEL_KEYS[kind] ?? kind)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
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
      <div className='grid gap-3 sm:grid-cols-3'>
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
          name='duration_step'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Duration step (seconds)')}</FormLabel>
              <FormControl>
                <Input type='number' min={1} step={1} {...field} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={props.form.control}
          name='fixed_durations'
          render={({ field }) => (
            <FormItem className='sm:col-span-3'>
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
        name='supports_audio'
        render={({ field }) => (
          <FormItem className='flex flex-row items-center justify-between rounded-lg border p-3'>
            <div className='space-y-0.5'>
              <FormLabel>{t('Supports audio')}</FormLabel>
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
  const isVideo = props.form.watch('kind') === 'video'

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
        ) : null}
      </div>
    </FormSection>
  )
}

export function BillingCapabilityFields(props: FormSectionProps) {
  const { t } = useTranslation()
  const isVideo = props.form.watch('kind') === 'video'

  return (
    <FormSection
      title={t('Billing metadata')}
      description={t(
        'Billing basis and an operator note. Billing amounts are configured elsewhere.'
      )}
    >
      {isVideo ? (
        <FormField
          control={props.form.control}
          name='reference_video_billing'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Reference video billing')}</FormLabel>
              <Select value={field.value} onValueChange={field.onChange}>
                <FormControl>
                  <SelectTrigger className='w-full sm:w-72'>
                    <SelectValue
                      placeholder={t('Select a reference-video billing mode')}
                    />
                  </SelectTrigger>
                </FormControl>
                <SelectContent>
                  {MODEL_CAPABILITY_REFERENCE_VIDEO_BILLING_OPTIONS.map(
                    (billing) => (
                      <SelectItem key={billing} value={billing}>
                        {t(
                          MODEL_CAPABILITY_REFERENCE_VIDEO_BILLING_LABEL_KEYS[
                            billing
                          ] ?? billing
                        )}
                      </SelectItem>
                    )
                  )}
                </SelectContent>
              </Select>
              <FormDescription>
                {t(
                  'How reference-video input participates in billing for this model.'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      ) : null}
      <FormField
        control={props.form.control}
        name='billing_basis'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('Billing basis')}</FormLabel>
            <Select value={field.value} onValueChange={field.onChange}>
              <FormControl>
                <SelectTrigger className='w-full sm:w-64'>
                  <SelectValue placeholder={t('Select a billing basis')} />
                </SelectTrigger>
              </FormControl>
              <SelectContent>
                {MODEL_CAPABILITY_BILLING_BASIS_OPTIONS.map((basis) => (
                  <SelectItem key={basis} value={basis}>
                    {t(
                      MODEL_CAPABILITY_BILLING_BASIS_LABEL_KEYS[basis] ?? basis
                    )}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <FormMessage />
          </FormItem>
        )}
      />
      <FormField
        control={props.form.control}
        name='billing_note'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('Billing note')}</FormLabel>
            <FormControl>
              <Textarea
                rows={2}
                placeholder={t('Optional note about how this model is billed')}
                {...field}
              />
            </FormControl>
            <FormMessage />
          </FormItem>
        )}
      />
    </FormSection>
  )
}

export function InternalCapabilityFields(props: FormSectionProps) {
  const { t } = useTranslation()

  return (
    <section className='space-y-3'>
      <Collapsible>
        <CollapsibleTrigger
          type='button'
          className='group/trigger hover:bg-muted/40 flex w-full items-center justify-between gap-3 rounded-lg border px-3 py-2 text-left transition-colors'
        >
          <div className='space-y-0.5'>
            <h3 className='text-sm font-semibold'>{t('Internal fields')}</h3>
            <p className='text-muted-foreground text-xs'>
              {t(
                'These fields are shown only on this management page and are not part of the public capability answer.'
              )}
            </p>
          </div>
          <ChevronDown
            className='text-muted-foreground size-4 shrink-0 -rotate-90 transition-transform group-data-[panel-open]/trigger:rotate-0'
            aria-hidden='true'
          />
        </CollapsibleTrigger>
        <CollapsibleContent className='space-y-3 px-1 pt-3'>
          <div className='grid gap-3 sm:grid-cols-2'>
            <FormField
              control={props.form.control}
              name='internal_vendor'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Internal vendor')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder={t('Supplier or vendor name')}
                      {...field}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={props.form.control}
              name='internal_cost'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Internal cost')}</FormLabel>
                  <FormControl>
                    <Input placeholder={t('Internal cost text')} {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={props.form.control}
              name='source'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Source')}</FormLabel>
                  <FormControl>
                    <Input
                      placeholder={t('Documentation URL or internal reference')}
                      {...field}
                    />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </div>
          <FormField
            control={props.form.control}
            name='internal_note'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Internal note')}</FormLabel>
                <FormControl>
                  <Textarea rows={2} {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        </CollapsibleContent>
      </Collapsible>
    </section>
  )
}
