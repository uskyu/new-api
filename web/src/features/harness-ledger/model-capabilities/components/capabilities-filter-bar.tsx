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
import { Search, X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

import {
  MODEL_CAPABILITY_KIND_LABEL_KEYS,
  MODEL_CAPABILITY_KIND_OPTIONS,
  MODEL_CAPABILITY_RESOURCE_POOL_OPTIONS,
  MODEL_CAPABILITY_VERIFICATION_PRESENTATION,
  MODEL_CAPABILITY_VERIFICATION_STATUS_VALUES,
} from '../constants'
import type { CapabilityListFilters } from '../types'

interface CapabilitiesFilterBarProps {
  filters: CapabilityListFilters
  onApply: (filters: CapabilityListFilters) => void
  onReset: () => void
  total: number
}

const ALL_VALUES = 'all'

const EMPTY_FILTERS: CapabilityListFilters = {
  keyword: '',
  resourcePool: '',
  kind: '',
  status: '',
}

export function CapabilitiesFilterBar(props: CapabilitiesFilterBarProps) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState<CapabilityListFilters>(props.filters)

  // The parent owns the applied filters, so a reset or an external navigation
  // must replace the draft inputs instead of leaving stale text behind.
  useEffect(() => {
    setDraft(props.filters)
  }, [props.filters])

  const submit = () => {
    props.onApply({
      keyword: draft.keyword.trim(),
      resourcePool: draft.resourcePool.trim(),
      kind: draft.kind.trim(),
      status: draft.status,
    })
  }

  const reset = () => {
    setDraft(EMPTY_FILTERS)
    props.onReset()
  }

  const hasActiveFilters = Boolean(
    props.filters.keyword ||
    props.filters.resourcePool ||
    props.filters.kind ||
    props.filters.status
  )

  const kindOptions: string[] = [...MODEL_CAPABILITY_KIND_OPTIONS]
  const resourcePoolOptions: string[] = [
    ...MODEL_CAPABILITY_RESOURCE_POOL_OPTIONS,
  ]
  if (draft.resourcePool && !resourcePoolOptions.includes(draft.resourcePool)) {
    resourcePoolOptions.push(draft.resourcePool)
  }
  const statusOptions = MODEL_CAPABILITY_VERIFICATION_STATUS_VALUES

  return (
    <div className='flex flex-wrap items-end gap-2'>
      <div className='flex min-w-[190px] flex-1 flex-col gap-1'>
        <label
          className='text-muted-foreground text-[11px] font-medium'
          htmlFor='capability-keyword'
        >
          {t('Keyword')}
        </label>
        <Input
          id='capability-keyword'
          value={draft.keyword}
          placeholder={t('Search by model ID')}
          autoComplete='off'
          className='h-8 text-xs'
          onChange={(event) =>
            setDraft((previous) => ({
              ...previous,
              keyword: event.target.value,
            }))
          }
          onKeyDown={(event) => {
            if (event.key === 'Enter') submit()
          }}
        />
      </div>

      <div className='flex min-w-[150px] flex-col gap-1'>
        <span className='text-muted-foreground text-[11px] font-medium'>
          {t('Resource pool')}
        </span>
        <Select
          value={draft.resourcePool || ALL_VALUES}
          onValueChange={(value) =>
            setDraft((previous) => ({
              ...previous,
              resourcePool: !value || value === ALL_VALUES ? '' : value,
            }))
          }
        >
          <SelectTrigger className='h-8 w-[140px] text-xs'>
            <SelectValue>
              {draft.resourcePool || t('All resource pools')}
            </SelectValue>
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={ALL_VALUES}>
              {t('All resource pools')}
            </SelectItem>
            {resourcePoolOptions.map((pool) => (
              <SelectItem key={pool} value={pool}>
                {pool}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      <div className='flex flex-col gap-1'>
        <span className='text-muted-foreground text-[11px] font-medium'>
          {t('Type')}
        </span>
        <Select
          value={draft.kind || ALL_VALUES}
          onValueChange={(value) =>
            setDraft((previous) => ({
              ...previous,
              kind: !value || value === ALL_VALUES ? '' : value,
            }))
          }
        >
          <SelectTrigger className='h-8 w-[140px] text-xs'>
            <SelectValue>
              {draft.kind
                ? t(MODEL_CAPABILITY_KIND_LABEL_KEYS[draft.kind] ?? draft.kind)
                : t('All types')}
            </SelectValue>
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={ALL_VALUES}>{t('All types')}</SelectItem>
            {kindOptions.map((kind) => (
              <SelectItem key={kind} value={kind}>
                {t(MODEL_CAPABILITY_KIND_LABEL_KEYS[kind] ?? kind)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      <div className='flex flex-col gap-1'>
        <span className='text-muted-foreground text-[11px] font-medium'>
          {t('Verification status')}
        </span>
        <Select
          value={draft.status || ALL_VALUES}
          onValueChange={(value) =>
            setDraft((previous) => ({
              ...previous,
              status:
                !value || value === ALL_VALUES
                  ? ''
                  : (value as CapabilityListFilters['status']),
            }))
          }
        >
          <SelectTrigger className='h-8 w-[150px] text-xs'>
            <SelectValue>
              {draft.status
                ? t(
                    MODEL_CAPABILITY_VERIFICATION_PRESENTATION[draft.status]
                      .labelKey
                  )
                : t('All statuses')}
            </SelectValue>
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={ALL_VALUES}>{t('All statuses')}</SelectItem>
            {statusOptions.map((status) => (
              <SelectItem key={status} value={status}>
                {t(MODEL_CAPABILITY_VERIFICATION_PRESENTATION[status].labelKey)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      <Button size='sm' className='h-8' onClick={submit}>
        <Search className='mr-1 size-3.5' aria-hidden='true' />
        {t('Search')}
      </Button>
      <Button
        size='sm'
        variant='ghost'
        className='h-8'
        onClick={reset}
        disabled={!hasActiveFilters}
      >
        <X className='mr-1 size-3.5' aria-hidden='true' />
        {t('Reset')}
      </Button>

      <Badge variant='secondary' className='ml-auto h-8 px-2 text-xs'>
        {t('{{count}} models', { count: props.total })}
      </Badge>
    </div>
  )
}
