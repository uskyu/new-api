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
import type { UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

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
import { Textarea } from '@/components/ui/textarea'

import type { CapabilityFormValues } from '../lib/form'

interface RequestContractEditorProps {
  form: UseFormReturn<CapabilityFormValues>
}

const METHOD_OPTIONS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE'] as const
const CONTENT_TYPE_OPTIONS = [
  'application/json',
  'multipart/form-data',
  'application/x-www-form-urlencoded',
  'text/event-stream',
] as const

export function RequestContractEditor(props: RequestContractEditorProps) {
  const { t } = useTranslation()
  const methodOptions = METHOD_OPTIONS.map((method) => ({
    value: method,
    label: method,
  }))
  const contentTypeOptions = CONTENT_TYPE_OPTIONS.map((contentType) => ({
    value: contentType,
    label: contentType,
  }))

  return (
    <section className='space-y-3'>
      <div className='space-y-1'>
        <h3 className='text-sm font-semibold'>{t('Request contract')}</h3>
        <p className='text-muted-foreground text-xs'>
          {t(
            'Describe how requests for this model are shaped. The common HTTP fields are stored as top-level keys; put any remaining details in the JSON object.'
          )}
        </p>
      </div>

      <div className='grid gap-3 sm:grid-cols-3'>
        <FormField
          control={props.form.control}
          name='request_contract_name'
          render={({ field }) => (
            <FormItem className='sm:col-span-3'>
              <FormLabel>{t('Contract name')}</FormLabel>
              <FormControl>
                <Input
                  placeholder={t('e.g. openai_video_edit_v1')}
                  {...field}
                />
              </FormControl>
              <FormDescription>
                {t(
                  'A stable name for this request shape. Use openai_video_edit_v1 for video edit requests that send a top-level url, resolution, and audio_setting without seconds, aspect_ratio, or size.'
                )}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={props.form.control}
          name='request_contract_path'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Endpoint path')}</FormLabel>
              <FormControl>
                <Input
                  placeholder={t('e.g. /v1/chat/completions')}
                  {...field}
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={props.form.control}
          name='request_contract_method'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('HTTP method')}</FormLabel>
              <FormControl>
                <Combobox
                  options={methodOptions}
                  value={field.value}
                  onValueChange={(value) => field.onChange(value ?? '')}
                  allowCustomValue
                  placeholder={t('Select or type a method')}
                  className='w-full'
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={props.form.control}
          name='request_contract_content_type'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Content type')}</FormLabel>
              <FormControl>
                <Combobox
                  options={contentTypeOptions}
                  value={field.value}
                  onValueChange={(value) => field.onChange(value ?? '')}
                  allowCustomValue
                  placeholder={t('Select or type a content type')}
                  className='w-full'
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
      </div>

      <FormField
        control={props.form.control}
        name='request_contract_json'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('Advanced request contract (JSON)')}</FormLabel>
            <FormControl>
              <Textarea
                rows={7}
                spellCheck={false}
                className='font-mono text-xs'
                placeholder={'{\n  "temperature": 0.7\n}'}
                {...field}
              />
            </FormControl>
            <FormDescription>
              {t(
                'Optional JSON object for the remaining contract fields. Do not repeat the endpoint path, method, or content type here.'
              )}
              <br />
              {t(
                'This object is published to Harness as-is; do not include internal cost, vendor, or channel information.'
              )}
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />
    </section>
  )
}
