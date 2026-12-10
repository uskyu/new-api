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
import { useEffect, useState } from 'react'
import type { UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'

import { parseRequestContract, type CapabilityFormValues } from '../lib/form'
import {
  MODEL_CAPABILITY_CUSTOM_TEMPLATE_ID,
  findRequestContractTemplate,
  matchRequestContractTemplate,
  requestContractTemplatesForKind,
} from '../lib/request-contract-templates'

interface RequestContractEditorProps {
  form: UseFormReturn<CapabilityFormValues>
}

export function RequestContractEditor(props: RequestContractEditorProps) {
  const { t } = useTranslation()
  const kind = props.form.watch('kind')
  const selectedTemplateId = props.form.watch('request_contract_template')
  const templates = requestContractTemplatesForKind(kind)
  const selectedTemplate = templates.find(
    (template) => template.id === selectedTemplateId
  )
  const templateValue = selectedTemplate
    ? selectedTemplate.id
    : MODEL_CAPABILITY_CUSTOM_TEMPLATE_ID
  const [advancedOpen, setAdvancedOpen] = useState(false)
  const hasJsonError = Boolean(
    props.form.formState.errors.request_contract_json
  )

  useEffect(() => {
    if (hasJsonError) setAdvancedOpen(true)
  }, [hasJsonError])

  return (
    <section className='space-y-3'>
      <div className='space-y-1'>
        <h3 className='text-sm font-semibold'>{t('Request protocol')}</h3>
        <p className='text-muted-foreground text-xs'>
          {t(
            'Choose a gateway protocol template or use a custom request contract. The JSON is stored exactly as request_contract.'
          )}
        </p>
      </div>

      <FormField
        control={props.form.control}
        name='request_contract_template'
        render={({ field }) => (
          <FormItem>
            <FormLabel>{t('Protocol template')}</FormLabel>
            <Select
              value={templateValue}
              onValueChange={(value) => {
                field.onChange(value)
                if (value === MODEL_CAPABILITY_CUSTOM_TEMPLATE_ID) return
                const template = findRequestContractTemplate(value)
                if (!template) return
                props.form.setValue(
                  'request_contract_json',
                  JSON.stringify(template.build(), null, 2),
                  { shouldDirty: true, shouldValidate: true }
                )
              }}
            >
              <FormControl>
                <SelectTrigger className='w-full sm:w-80'>
                  <SelectValue placeholder={t('Select a protocol template')} />
                </SelectTrigger>
              </FormControl>
              <SelectContent>
                {templates.map((template) => (
                  <SelectItem key={template.id} value={template.id}>
                    {t(template.labelKey)}
                  </SelectItem>
                ))}
                <SelectItem value={MODEL_CAPABILITY_CUSTOM_TEMPLATE_ID}>
                  {t('Custom protocol')}
                </SelectItem>
              </SelectContent>
            </Select>
            <FormDescription>
              {selectedTemplate
                ? t(selectedTemplate.descriptionKey)
                : t(
                    'The advanced JSON is kept as the stored contract. Open it to edit a custom protocol.'
                  )}
            </FormDescription>
            <FormMessage />
          </FormItem>
        )}
      />

      <Collapsible open={advancedOpen} onOpenChange={setAdvancedOpen}>
        <CollapsibleTrigger
          type='button'
          className='group/trigger hover:bg-muted/40 flex w-full items-center justify-between gap-2 rounded-lg border px-3 py-2 text-left transition-colors'
        >
          <span className='text-sm font-medium'>
            {t('Advanced request contract (JSON)')}
          </span>
          <ChevronDown
            className='text-muted-foreground size-4 shrink-0 -rotate-90 transition-transform group-data-[panel-open]/trigger:rotate-0'
            aria-hidden='true'
          />
        </CollapsibleTrigger>
        <CollapsibleContent className='pt-3'>
          <FormField
            control={props.form.control}
            name='request_contract_json'
            render={({ field }) => (
              <FormItem>
                <FormControl>
                  <Textarea
                    rows={10}
                    spellCheck={false}
                    className='font-mono text-xs'
                    placeholder={'{\n  "name": "custom_protocol"\n}'}
                    value={field.value}
                    onChange={(event) => {
                      const value = event.target.value
                      field.onChange(value)
                      const template = matchRequestContractTemplate(
                        parseRequestContract(value),
                        kind
                      )
                      props.form.setValue(
                        'request_contract_template',
                        template?.id ?? MODEL_CAPABILITY_CUSTOM_TEMPLATE_ID,
                        { shouldDirty: true }
                      )
                    }}
                    onBlur={field.onBlur}
                    name={field.name}
                    ref={field.ref}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Publishing this object is intentional; do not include internal cost, vendor, or channel information.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </CollapsibleContent>
      </Collapsible>
    </section>
  )
}
