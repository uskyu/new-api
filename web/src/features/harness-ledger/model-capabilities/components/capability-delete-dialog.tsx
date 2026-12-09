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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { handleServerError } from '@/lib/handle-server-error'
import { createServerError } from '@/lib/server-error-message'

import { deleteModelCapability } from '../api'
import { MODEL_CAPABILITIES_QUERY_KEY } from '../constants'
import type { ModelCapabilityRow } from '../types'

interface CapabilityDeleteDialogProps {
  row: ModelCapabilityRow | null
  onClose: () => void
}

export function CapabilityDeleteDialog(props: CapabilityDeleteDialogProps) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const row = props.row
  const mutation = useMutation({
    meta: { errorToast: false },
    mutationFn: async (target: ModelCapabilityRow) => {
      const response = await deleteModelCapability(target.id)
      if (!response.success) {
        throw createServerError(
          response,
          t('Failed to delete model capability')
        )
      }
      return response
    },
    onSuccess: async (_, target) => {
      await queryClient.invalidateQueries({
        queryKey: MODEL_CAPABILITIES_QUERY_KEY,
      })
      toast.success(
        t('Model capability "{{name}}" deleted', {
          name: target.model_name,
        })
      )
      props.onClose()
    },
    onError: (error) => {
      handleServerError(error, t('Failed to delete model capability'))
    },
  })

  if (!row) return null

  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => {
        if (!open && !mutation.isPending) props.onClose()
      }}
      title={t('Delete model capability?')}
      desc={
        <span>
          {t(
            'This removes the capability record for "{{name}}". Requests no longer validate against its declared input modes and limits.',
            { name: row.model_name }
          )}
        </span>
      }
      confirmText={t('Delete')}
      destructive
      isLoading={mutation.isPending}
      handleConfirm={() => mutation.mutate(row)}
    />
  )
}
