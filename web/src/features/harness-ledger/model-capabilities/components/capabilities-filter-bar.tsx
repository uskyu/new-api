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

import type { CapabilityListFilters } from '../types'

interface CapabilitiesFilterBarProps {
  filters: CapabilityListFilters
  onApply: (filters: CapabilityListFilters) => void
  onReset: () => void
  total: number
}

const EMPTY_FILTERS: CapabilityListFilters = {
  keyword: '',
  resourcePool: '',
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
      resourcePool: props.filters.resourcePool,
    })
  }

  const reset = () => {
    setDraft(EMPTY_FILTERS)
    props.onReset()
  }

  const hasActiveFilters = Boolean(
    props.filters.keyword || props.filters.resourcePool
  )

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
