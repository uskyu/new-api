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
import { Plus, Trash2 } from 'lucide-react'
import { useFieldArray, type UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Combobox } from '@/components/ui/combobox'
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

import {
  MODEL_CAPABILITY_INPUT_MODE_LABEL_KEYS,
  MODEL_CAPABILITY_INPUT_MODE_OPTIONS,
  MODEL_CAPABILITY_VERIFICATION_PRESENTATION,
  MODEL_CAPABILITY_VERIFICATION_STATUS_VALUES,
} from '../constants'
import {
  DEFAULT_VERIFICATION_FORM_ROW,
  type CapabilityFormValues,
} from '../lib/form'

interface VerificationEditorProps {
  form: UseFormReturn<CapabilityFormValues>
}

export function VerificationEditor(props: VerificationEditorProps) {
  const { t } = useTranslation()
  const fieldArray = useFieldArray({
    control: props.form.control,
    name: 'verification',
  })
  const inputModes = props.form.watch('input_modes')
  const aspectRatios = props.form.watch('aspect_ratios')

  const aspectRatioOptions = [...aspectRatios].map((ratio) => ({
    value: ratio,
    label: ratio,
  }))

  return (
    <section className='space-y-3'>
      <div className='flex flex-wrap items-start justify-between gap-2'>
        <div className='space-y-1'>
          <h3 className='text-sm font-semibold'>{t('Verification')}</h3>
          <p className='text-muted-foreground text-xs'>
            {t(
              'Record one row per input mode and aspect ratio. A verified row must reference the request that proved it.'
            )}
          </p>
        </div>
        <Badge variant='secondary'>
          {t('{{count}} entries', { count: fieldArray.fields.length })}
        </Badge>
      </div>

      {fieldArray.fields.length === 0 ? (
        <div className='text-muted-foreground rounded-lg border border-dashed p-4 text-center text-xs'>
          {t('No verification rows yet.')}
        </div>
      ) : (
        <div className='space-y-3'>
          {fieldArray.fields.map((field, index) => (
            <div key={field.id} className='space-y-3 rounded-lg border p-3'>
              <div className='flex items-center justify-between gap-2'>
                <span className='text-muted-foreground text-xs font-medium'>
                  {t('Verification row {{index}}', { index: index + 1 })}
                </span>
                <Button
                  type='button'
                  variant='ghost'
                  size='icon-sm'
                  aria-label={t('Remove verification row')}
                  onClick={() => fieldArray.remove(index)}
                >
                  <Trash2 aria-hidden='true' />
                </Button>
              </div>

              <div className='grid gap-3 sm:grid-cols-2 lg:grid-cols-3'>
                <FormField
                  control={props.form.control}
                  name={`verification.${index}.input_mode`}
                  render={({ field: inputField, fieldState }) => {
                    const inputModeId = `${inputField.name}-select`
                    return (
                      <FormItem>
                        <FormLabel htmlFor={inputModeId}>
                          {t('Input mode')}
                        </FormLabel>
                        <Select
                          value={inputField.value}
                          onValueChange={inputField.onChange}
                        >
                          <FormControl>
                            <SelectTrigger
                              id={inputModeId}
                              aria-invalid={fieldState.invalid}
                              className='w-full'
                            >
                              <SelectValue
                                placeholder={t('Select an input mode')}
                              />
                            </SelectTrigger>
                          </FormControl>
                          <SelectContent>
                            {MODEL_CAPABILITY_INPUT_MODE_OPTIONS.map((mode) => (
                              <SelectItem key={mode} value={mode}>
                                {t(
                                  MODEL_CAPABILITY_INPUT_MODE_LABEL_KEYS[
                                    mode
                                  ] ?? mode
                                )}
                              </SelectItem>
                            ))}
                          </SelectContent>
                        </Select>
                        <FormMessage />
                      </FormItem>
                    )
                  }}
                />

                <FormField
                  control={props.form.control}
                  name={`verification.${index}.aspect_ratio`}
                  render={({ field: ratioField }) => (
                    <FormItem>
                      <FormLabel>{t('Aspect ratio')}</FormLabel>
                      <FormControl>
                        <Combobox
                          options={aspectRatioOptions}
                          value={ratioField.value}
                          onValueChange={(value) =>
                            ratioField.onChange(value ?? '')
                          }
                          allowCustomValue
                          placeholder={t('e.g. 16:9')}
                          className='w-full'
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <FormField
                  control={props.form.control}
                  name={`verification.${index}.resolution`}
                  render={({ field: resolutionField }) => (
                    <FormItem>
                      <FormLabel>{t('Resolution')}</FormLabel>
                      <FormControl>
                        <Input
                          placeholder={t('e.g. 1280x720')}
                          {...resolutionField}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <FormField
                  control={props.form.control}
                  name={`verification.${index}.status`}
                  render={({ field: statusField, fieldState }) => {
                    const statusId = `${statusField.name}-select`
                    return (
                      <FormItem>
                        <FormLabel htmlFor={statusId}>{t('Status')}</FormLabel>
                        <Select
                          value={statusField.value}
                          onValueChange={statusField.onChange}
                        >
                          <SelectTrigger
                            id={statusId}
                            aria-invalid={fieldState.invalid}
                            className='w-full'
                          >
                            <SelectValue>
                              {t(
                                MODEL_CAPABILITY_VERIFICATION_PRESENTATION[
                                  statusField.value
                                ].labelKey
                              )}
                            </SelectValue>
                          </SelectTrigger>
                          <SelectContent>
                            {MODEL_CAPABILITY_VERIFICATION_STATUS_VALUES.map(
                              (status) => (
                                <SelectItem key={status} value={status}>
                                  {t(
                                    MODEL_CAPABILITY_VERIFICATION_PRESENTATION[
                                      status
                                    ].labelKey
                                  )}
                                </SelectItem>
                              )
                            )}
                          </SelectContent>
                        </Select>
                        <FormMessage />
                      </FormItem>
                    )
                  }}
                />

                <FormField
                  control={props.form.control}
                  name={`verification.${index}.evidence_request_id`}
                  render={({ field: evidenceField }) => (
                    <FormItem>
                      <FormLabel>{t('Evidence request ID')}</FormLabel>
                      <FormControl>
                        <Input
                          placeholder={t('Request ID used for verification')}
                          {...evidenceField}
                        />
                      </FormControl>
                      <FormDescription>
                        {t('Required when the status is Verified.')}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <FormField
                  control={props.form.control}
                  name={`verification.${index}.note`}
                  render={({ field: noteField }) => (
                    <FormItem>
                      <FormLabel>{t('Note')}</FormLabel>
                      <FormControl>
                        <Input {...noteField} />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              </div>
            </div>
          ))}
        </div>
      )}

      <Button
        type='button'
        variant='outline'
        size='sm'
        onClick={() =>
          fieldArray.append({
            ...DEFAULT_VERIFICATION_FORM_ROW,
            input_mode: inputModes[0] ?? 'text_to_video',
          })
        }
      >
        <Plus className='mr-1 size-3.5' aria-hidden='true' />
        {t('Add verification row')}
      </Button>
    </section>
  )
}
