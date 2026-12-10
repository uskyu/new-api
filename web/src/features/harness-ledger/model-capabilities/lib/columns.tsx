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
import type { ColumnDef } from '@tanstack/react-table'
import { useTranslation } from 'react-i18next'

import { BadgeListCell } from '@/components/data-table'
import { DataTableRowActionMenu } from '@/components/data-table/core/row-action-menu'
import { StatusBadge } from '@/components/status-badge'
import { Badge } from '@/components/ui/badge'
import { DropdownMenuItem } from '@/components/ui/dropdown-menu'
import { toIntlLocale } from '@/i18n/languages'
import {
  formatNumber,
  formatTimestamp,
  formatTimestampToDate,
} from '@/lib/format'

import {
  MODEL_CAPABILITY_INPUT_MODE_LABEL_KEYS,
  MODEL_CAPABILITY_KIND_LABEL_KEYS,
  MODEL_CAPABILITY_VERIFICATION_PRESENTATION,
} from '../constants'
import type { CapabilityVerificationStatus, ModelCapabilityRow } from '../types'

export interface ModelCapabilityColumnActions {
  onEdit: (row: ModelCapabilityRow) => void
  onDelete: (row: ModelCapabilityRow) => void
}

function formatUpdatedAt(value: number | string | null | undefined): string {
  if (value === null || value === undefined || value === '') return '-'
  if (typeof value === 'number') {
    if (value > 1_000_000_000_000) {
      return formatTimestampToDate(value, 'milliseconds')
    }
    return formatTimestamp(value)
  }
  if (/^\d+$/.test(value)) {
    return formatTimestamp(Number(value))
  }
  const parsed = new Date(value)
  if (!Number.isNaN(parsed.getTime())) {
    return formatTimestampToDate(parsed.getTime(), 'milliseconds')
  }
  return value
}

export function useModelCapabilityColumns(
  actions: ModelCapabilityColumnActions
): ColumnDef<ModelCapabilityRow, unknown>[] {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  return [
    {
      accessorKey: 'model_name',
      header: t('Model ID'),
      size: 220,
      cell: ({ row }) => (
        <div className='flex min-w-0 flex-col gap-0.5'>
          <span className='truncate font-mono text-xs'>
            {row.original.model_name}
          </span>
          {row.original.updated_by != null ? (
            <span className='text-muted-foreground truncate text-[11px]'>
              {t('Updated by {{name}}', {
                name: `#${row.original.updated_by}`,
              })}
            </span>
          ) : null}
        </div>
      ),
    },
    {
      accessorKey: 'resource_pool',
      header: t('Resource pool'),
      size: 140,
      cell: ({ row }) =>
        row.original.resource_pool ? (
          <Badge variant='secondary' className='max-w-full truncate'>
            {row.original.resource_pool}
          </Badge>
        ) : (
          <span className='text-muted-foreground text-xs'>-</span>
        ),
    },
    {
      accessorKey: 'kind',
      header: t('Type'),
      size: 120,
      cell: ({ row }) => {
        const kind = row.original.kind
        if (!kind) {
          return <span className='text-muted-foreground text-xs'>-</span>
        }
        return (
          <Badge variant='outline'>
            {t(MODEL_CAPABILITY_KIND_LABEL_KEYS[kind] ?? kind)}
          </Badge>
        )
      },
    },
    {
      id: 'input_modes',
      header: t('Input modes'),
      size: 180,
      cell: ({ row }) => (
        <BadgeListCell
          max={3}
          items={(row.original.input_modes ?? []).map((mode) => (
            <Badge key={mode} variant='secondary'>
              {t(MODEL_CAPABILITY_INPUT_MODE_LABEL_KEYS[mode] ?? mode)}
            </Badge>
          ))}
        />
      ),
    },
    {
      id: 'aspect_ratios',
      header: t('Aspect ratios'),
      size: 170,
      cell: ({ row }) => (
        <BadgeListCell
          max={3}
          items={(row.original.aspect_ratios ?? []).map((ratio) => (
            <Badge key={ratio} variant='outline'>
              {ratio}
            </Badge>
          ))}
        />
      ),
    },
    {
      id: 'resolutions',
      header: t('Resolutions'),
      size: 170,
      cell: ({ row }) => (
        <BadgeListCell
          max={3}
          items={(row.original.resolutions ?? []).map((resolution) => (
            <Badge key={resolution} variant='outline'>
              {resolution}
            </Badge>
          ))}
        />
      ),
    },
    {
      id: 'duration',
      header: t('Generation duration'),
      size: 180,
      cell: ({ row }) => {
        const min = row.original.duration_min
        const max = row.original.duration_max
        const step = row.original.duration_step
        const fixed = row.original.fixed_durations ?? []
        if (fixed.length > 0) {
          return (
            <span className='text-xs tabular-nums'>
              {t('Fixed: {{values}} seconds', {
                values: fixed
                  .map((value) => formatNumber(value, locale))
                  .join(', '),
              })}
            </span>
          )
        }
        // The backend stores unset integer limits as 0, so a zero range means
        // "not applicable" rather than a real 0–0 duration.
        let range: string | null = null
        if (min != null && min > 0 && max != null && max > 0) {
          range = t('{{min}}–{{max}} seconds', {
            min: formatNumber(min, locale),
            max: formatNumber(max, locale),
          })
        } else if (min != null && min > 0) {
          range = t('From {{value}} seconds', {
            value: formatNumber(min, locale),
          })
        } else if (max != null && max > 0) {
          range = t('Up to {{value}} seconds', {
            value: formatNumber(max, locale),
          })
        }
        if (range) {
          return (
            <div className='flex flex-col gap-0.5'>
              <span className='text-xs tabular-nums'>{range}</span>
              {step != null && step > 0 ? (
                <span className='text-muted-foreground text-[11px] tabular-nums'>
                  {t('Step {{value}} seconds', {
                    value: formatNumber(step, locale),
                  })}
                </span>
              ) : null}
            </div>
          )
        }
        return <span className='text-muted-foreground text-xs'>—</span>
      },
    },
    {
      id: 'reference_limits',
      header: t('Reference limits'),
      size: 130,
      cell: ({ row }) => {
        const images = row.original.max_reference_images
        const videos = row.original.max_reference_videos
        const hasImages = images != null && images > 0
        const hasVideos = videos != null && videos > 0
        if (!hasImages && !hasVideos) {
          return <span className='text-muted-foreground text-xs'>—</span>
        }
        return (
          <div className='flex flex-col gap-0.5 text-xs tabular-nums'>
            {hasImages ? (
              <span>
                {t('Images: {{value}}', {
                  value: formatNumber(images, locale),
                })}
              </span>
            ) : null}
            {hasVideos ? (
              <span>
                {t('Videos: {{value}}', {
                  value: formatNumber(videos, locale),
                })}
              </span>
            ) : null}
          </div>
        )
      },
    },
    {
      id: 'verification',
      header: t('Verification'),
      size: 190,
      cell: ({ row }) => {
        const counts: Record<CapabilityVerificationStatus, number> = {
          verified: 0,
          declared: 0,
          unknown: 0,
        }
        for (const entry of row.original.verification ?? []) {
          if (entry.status === 'verified' || entry.status === 'declared') {
            counts[entry.status] += 1
          } else {
            counts.unknown += 1
          }
        }
        const total = counts.verified + counts.declared + counts.unknown
        if (total === 0) {
          return (
            <span className='text-muted-foreground text-xs'>
              {t('Not recorded')}
            </span>
          )
        }
        return (
          <div className='flex flex-wrap items-center gap-1 text-xs tabular-nums'>
            <StatusBadge
              type='text'
              variant={
                MODEL_CAPABILITY_VERIFICATION_PRESENTATION.verified.variant
              }
              label={t('Verified {{count}}', {
                count: formatNumber(counts.verified, locale),
              })}
              copyable={false}
              className='text-xs'
            />
            <span className='text-muted-foreground' aria-hidden='true'>
              /
            </span>
            <StatusBadge
              type='text'
              variant={
                MODEL_CAPABILITY_VERIFICATION_PRESENTATION.declared.variant
              }
              label={t('Declared {{count}}', {
                count: formatNumber(counts.declared, locale),
              })}
              copyable={false}
              className='text-xs'
            />
            <span className='text-muted-foreground' aria-hidden='true'>
              /
            </span>
            <StatusBadge
              type='text'
              variant={
                MODEL_CAPABILITY_VERIFICATION_PRESENTATION.unknown.variant
              }
              label={t('Unknown {{count}}', {
                count: formatNumber(counts.unknown, locale),
              })}
              copyable={false}
              className='text-xs'
            />
          </div>
        )
      },
    },
    {
      accessorKey: 'updated_at',
      header: t('Updated'),
      size: 150,
      cell: ({ row }) => (
        <span className='text-muted-foreground text-xs whitespace-nowrap tabular-nums'>
          {formatUpdatedAt(row.original.updated_at)}
        </span>
      ),
    },
    {
      id: 'actions',
      header: t('Actions'),
      size: 70,
      enableSorting: false,
      cell: ({ row }) => (
        <DataTableRowActionMenu ariaLabel={t('Open menu')}>
          <DropdownMenuItem onClick={() => actions.onEdit(row.original)}>
            {t('Edit')}
          </DropdownMenuItem>
          <DropdownMenuItem
            variant='destructive'
            onClick={() => actions.onDelete(row.original)}
          >
            {t('Delete')}
          </DropdownMenuItem>
        </DataTableRowActionMenu>
      ),
    },
  ]
}
