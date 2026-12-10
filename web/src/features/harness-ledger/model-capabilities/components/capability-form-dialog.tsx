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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Form } from '@/components/ui/form'
import { Spinner } from '@/components/ui/spinner'
import {
  createServerError,
  getServerErrorMessage,
} from '@/lib/server-error-message'

import { createModelCapability, updateModelCapability } from '../api'
import {
  MODEL_CAPABILITIES_QUERY_KEY,
  getModelCapabilityKindForResourcePool,
} from '../constants'
import {
  capabilityFormSchema,
  DEFAULT_CAPABILITY_FORM_VALUES,
  formValuesToModelCapabilityInput,
  modelCapabilityToFormValues,
  type CapabilityFormValues,
} from '../lib/form'
import { matchNewRequestContract } from '../lib/request-contract-templates'
import type { ModelCapabilityRow } from '../types'
import {
  BasicCapabilityFields,
  GenerationCapabilityFields,
  ReferenceLimitsCapabilityFields,
} from './capability-fields'

interface CapabilityFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  row: ModelCapabilityRow | null
}

const FORM_ID = 'model-capability-form'

export function CapabilityFormDialog(props: CapabilityFormDialogProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [serverError, setServerError] = useState('')
  const form = useForm<CapabilityFormValues>({
    resolver: zodResolver(capabilityFormSchema),
    defaultValues: DEFAULT_CAPABILITY_FORM_VALUES,
  })

  useEffect(() => {
    if (!props.open) return
    setServerError('')
    form.reset(
      props.row
        ? modelCapabilityToFormValues(props.row)
        : DEFAULT_CAPABILITY_FORM_VALUES
    )
  }, [props.open, props.row, form])

  const save = useMutation({
    meta: { errorToast: false },
    mutationFn: async (values: CapabilityFormValues) => {
      const payload = formValuesToModelCapabilityInput(values, {
        isNew: !props.row,
      })
      const response = props.row
        ? await updateModelCapability(props.row.id, payload)
        : await createModelCapability(payload)
      if (!response.success) {
        throw createServerError(response, t('Failed to save model capability'))
      }
      return response
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: MODEL_CAPABILITIES_QUERY_KEY,
      })
      toast.success(
        props.row
          ? t('Model capability updated')
          : t('Model capability created')
      )
      props.onOpenChange(false)
    },
    onError: (error) => {
      setServerError(
        getServerErrorMessage(error, t('Failed to save model capability'))
      )
    },
  })

  const submit = form.handleSubmit((values) => {
    setServerError('')
    save.mutate(values)
  })

  const title = props.row
    ? t('Edit model capability')
    : t('New model capability')

  const isNewRow = !props.row
  const modelName = isNewRow ? form.watch('model_name') : ''
  const derivedKind = getModelCapabilityKindForResourcePool(
    form.watch('resource_pool'),
    form.watch('kind')
  )
  const unmatchedRequestContract =
    isNewRow &&
    modelName.trim().length > 0 &&
    !matchNewRequestContract(modelName, derivedKind)

  return (
    <Dialog
      open={props.open}
      onOpenChange={(open) => {
        if (!open && save.isPending) return
        props.onOpenChange(open)
      }}
      title={title}
      description={t(
        'Capability metadata controls how the gateway validates and describes this model.'
      )}
      contentClassName='sm:max-w-3xl'
      contentHeight='min(72vh, 820px)'
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            disabled={save.isPending}
            onClick={() => props.onOpenChange(false)}
          >
            {t('Cancel')}
          </Button>
          <Button type='submit' form={FORM_ID} disabled={save.isPending}>
            {save.isPending ? <Spinner aria-hidden='true' /> : null}
            {save.isPending ? t('Saving...') : t('Save')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <form id={FORM_ID} onSubmit={submit} className='space-y-6'>
          {serverError ? (
            <Alert variant='destructive'>
              <AlertDescription>{serverError}</AlertDescription>
            </Alert>
          ) : null}
          <BasicCapabilityFields
            form={form}
            unmatchedRequestContract={unmatchedRequestContract}
          />
          {derivedKind === 'video' ? (
            <GenerationCapabilityFields form={form} />
          ) : null}
          <ReferenceLimitsCapabilityFields form={form} />
        </form>
      </Form>
    </Dialog>
  )
}
