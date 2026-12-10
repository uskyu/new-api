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
import { ChevronDown, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useFieldArray, type UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { Combobox } from '@/components/ui/combobox'
import {
  FormControl,
  FormField,
  FormItem,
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
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

import {
  MODEL_CAPABILITY_INPUT_MODE_LABEL_KEYS,
  MODEL_CAPABILITY_VERIFICATION_PRESENTATION,
  MODEL_CAPABILITY_VERIFICATION_STATUS_VALUES,
  getModelCapabilityInputModeOptions,
} from '../constants'
import {
  DEFAULT_VERIFICATION_FORM_ROW,
  type CapabilityFormValues,
  type CapabilityVerificationFormRow,
} from '../lib/form'

interface VerificationEditorProps {
  form: UseFormReturn<CapabilityFormValues>
}

interface VerificationGroup {
  inputMode: string
  indexes: number[]
}

function groupVerificationRows(
  rows: CapabilityVerificationFormRow[]
): VerificationGroup[] {
  const groups = new Map<string, number[]>()
  rows.forEach((row, index) => {
    const inputMode = row.input_mode || DEFAULT_VERIFICATION_FORM_ROW.input_mode
    const indexes = groups.get(inputMode) ?? []
    indexes.push(index)
    groups.set(inputMode, indexes)
  })
  return [...groups].map(([inputMode, indexes]) => ({ inputMode, indexes }))
}

export function VerificationEditor(props: VerificationEditorProps) {
  const { t } = useTranslation()
  const fieldArray = useFieldArray({
    control: props.form.control,
    name: 'verification',
  })
  const kind = props.form.watch('kind')
  const aspectRatios = props.form.watch('aspect_ratios')
  const rows = props.form.watch('verification') ?? []
  const groups = groupVerificationRows(rows)
  const modeOptions = getModelCapabilityInputModeOptions(kind)
  const [addMode, setAddMode] = useState('')
  const selectedAddMode = modeOptions.includes(addMode)
    ? addMode
    : (modeOptions[0] ?? DEFAULT_VERIFICATION_FORM_ROW.input_mode)
  const aspectRatioOptions = [...aspectRatios].map((ratio) => ({
    value: ratio,
    label: ratio,
  }))

  const appendRow = (inputMode: string) => {
    fieldArray.append({
      ...DEFAULT_VERIFICATION_FORM_ROW,
      input_mode: inputMode,
    })
  }

  return (
    <section className='space-y-3'>
      <div className='flex flex-wrap items-start justify-between gap-2'>
        <div className='space-y-1'>
          <h3 className='text-sm font-semibold'>{t('Verification')}</h3>
          <p className='text-muted-foreground text-xs'>
            {t(
              'Record one row per aspect ratio inside each input mode. A verified row must reference the request that proved it.'
            )}
          </p>
        </div>
        <Badge variant='secondary'>
          {t('{{count}} entries', { count: fieldArray.fields.length })}
        </Badge>
      </div>

      {groups.length === 0 ? (
        <div className='text-muted-foreground rounded-lg border border-dashed p-4 text-center text-xs'>
          {t('No verification rows yet.')}
        </div>
      ) : (
        <div className='space-y-2'>
          {groups.map((group) => (
            <Collapsible key={group.inputMode} defaultOpen>
              <div className='bg-muted/30 flex items-center gap-2 rounded-lg border px-3 py-2'>
                <CollapsibleTrigger
                  type='button'
                  className='group/trigger flex flex-1 items-center gap-2 text-left'
                >
                  <ChevronDown
                    className='text-muted-foreground size-4 shrink-0 -rotate-90 transition-transform group-data-[panel-open]/trigger:rotate-0'
                    aria-hidden='true'
                  />
                  <span className='text-sm font-medium'>
                    {t(
                      MODEL_CAPABILITY_INPUT_MODE_LABEL_KEYS[group.inputMode] ??
                        group.inputMode
                    )}
                  </span>
                  <Badge variant='secondary' className='tabular-nums'>
                    {t('{{count}} aspect ratios', {
                      count: group.indexes.length,
                    })}
                  </Badge>
                </CollapsibleTrigger>
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  className='h-7 text-xs'
                  onClick={() => appendRow(group.inputMode)}
                >
                  <Plus className='size-3.5' aria-hidden='true' />
                  {t('Add aspect ratio')}
                </Button>
              </div>

              <CollapsibleContent className='pt-2'>
                <div className='overflow-hidden rounded-lg border'>
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead className='min-w-32'>
                          {t('Aspect ratio')}
                        </TableHead>
                        <TableHead className='min-w-28'>
                          {t('Resolution')}
                        </TableHead>
                        <TableHead className='min-w-32'>
                          {t('Status')}
                        </TableHead>
                        <TableHead className='min-w-44'>
                          {t('Evidence request ID')}
                        </TableHead>
                        <TableHead className='min-w-36'>{t('Note')}</TableHead>
                        <TableHead className='w-10'>
                          <span className='sr-only'>
                            {t('Remove verification row')}
                          </span>
                        </TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody className='[&>tr]:h-auto'>
                      {group.indexes.map((index) => (
                        <TableRow
                          key={fieldArray.fields[index]?.id ?? index}
                          className='align-top'
                        >
                          <TableCell className='align-top'>
                            <FormField
                              control={props.form.control}
                              name={`verification.${index}.aspect_ratio`}
                              render={({ field: ratioField }) => (
                                <FormItem>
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
                          </TableCell>

                          <TableCell className='align-top'>
                            <FormField
                              control={props.form.control}
                              name={`verification.${index}.resolution`}
                              render={({ field: resolutionField }) => (
                                <FormItem>
                                  <FormControl>
                                    <Input
                                      className='h-9'
                                      placeholder={t('e.g. 1280x720')}
                                      {...resolutionField}
                                    />
                                  </FormControl>
                                  <FormMessage />
                                </FormItem>
                              )}
                            />
                          </TableCell>

                          <TableCell className='align-top'>
                            <FormField
                              control={props.form.control}
                              name={`verification.${index}.status`}
                              render={({ field: statusField }) => (
                                <FormItem>
                                  <Select
                                    value={statusField.value}
                                    onValueChange={statusField.onChange}
                                  >
                                    <SelectTrigger className='h-9 w-full'>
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
                                          <SelectItem
                                            key={status}
                                            value={status}
                                          >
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
                              )}
                            />
                          </TableCell>

                          <TableCell className='align-top'>
                            <FormField
                              control={props.form.control}
                              name={`verification.${index}.evidence_request_id`}
                              render={({ field: evidenceField }) => (
                                <FormItem>
                                  <FormControl>
                                    <Input
                                      className='h-9'
                                      placeholder={t(
                                        'Request ID used for verification'
                                      )}
                                      {...evidenceField}
                                    />
                                  </FormControl>
                                  <FormMessage />
                                </FormItem>
                              )}
                            />
                          </TableCell>

                          <TableCell className='align-top'>
                            <FormField
                              control={props.form.control}
                              name={`verification.${index}.note`}
                              render={({ field: noteField }) => (
                                <FormItem>
                                  <FormControl>
                                    <Input className='h-9' {...noteField} />
                                  </FormControl>
                                  <FormMessage />
                                </FormItem>
                              )}
                            />
                          </TableCell>

                          <TableCell className='align-top'>
                            <Button
                              type='button'
                              variant='ghost'
                              size='icon-sm'
                              aria-label={t('Remove verification row')}
                              onClick={() => fieldArray.remove(index)}
                            >
                              <Trash2 aria-hidden='true' />
                            </Button>
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </div>
              </CollapsibleContent>
            </Collapsible>
          ))}
        </div>
      )}

      <div className='flex flex-wrap items-end gap-2'>
        <Select
          value={selectedAddMode}
          onValueChange={(value) => setAddMode(value ?? '')}
        >
          <SelectTrigger className='h-9 w-52' aria-label={t('Input mode')}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {modeOptions.map((mode) => (
              <SelectItem key={mode} value={mode}>
                {t(MODEL_CAPABILITY_INPUT_MODE_LABEL_KEYS[mode] ?? mode)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Button
          type='button'
          variant='outline'
          size='sm'
          onClick={() => appendRow(selectedAddMode)}
        >
          <Plus className='size-3.5' aria-hidden='true' />
          {t('Add verification row')}
        </Button>
      </div>
    </section>
  )
}
