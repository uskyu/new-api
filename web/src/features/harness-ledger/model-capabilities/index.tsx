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
import { useQuery } from '@tanstack/react-query'
import type { OnChangeFn, PaginationState } from '@tanstack/react-table'
import { Plus, Upload } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DataTablePage, useDataTable } from '@/components/data-table'
import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import {
  createServerError,
  requireServerSuccess,
} from '@/lib/server-error-message'

import { fetchModelCapabilities } from './api'
import { CapabilitiesFilterBar } from './components/capabilities-filter-bar'
import { CapabilityDeleteDialog } from './components/capability-delete-dialog'
import { CapabilityFormDialog } from './components/capability-form-dialog'
import { CapabilityImportDialog } from './components/capability-import-dialog'
import {
  DEFAULT_MODEL_CAPABILITIES_PAGE_SIZE,
  MODEL_CAPABILITIES_QUERY_KEY,
} from './constants'
import {
  useModelCapabilityColumns,
  type ModelCapabilityColumnActions,
} from './lib/columns'
import type { CapabilityListFilters, ModelCapabilityRow } from './types'

const EMPTY_FILTERS: CapabilityListFilters = {
  keyword: '',
  resourcePool: '',
}

export function ModelCapabilitiesPage() {
  const { t } = useTranslation()
  const [filters, setFilters] = useState<CapabilityListFilters>(EMPTY_FILTERS)
  const [pageIndex, setPageIndex] = useState(0)
  const [pageSize, setPageSize] = useState(DEFAULT_MODEL_CAPABILITIES_PAGE_SIZE)
  const [formOpen, setFormOpen] = useState(false)
  const [editingRow, setEditingRow] = useState<ModelCapabilityRow | null>(null)
  const [importOpen, setImportOpen] = useState(false)
  const [deleteRow, setDeleteRow] = useState<ModelCapabilityRow | null>(null)

  const query = useQuery({
    queryKey: [
      ...MODEL_CAPABILITIES_QUERY_KEY,
      pageIndex + 1,
      pageSize,
      filters.keyword,
      filters.resourcePool,
    ],
    meta: { errorToast: false },
    queryFn: async () => {
      const response = requireServerSuccess(
        await fetchModelCapabilities({
          page: pageIndex + 1,
          pageSize,
          ...filters,
        })
      )
      if (!response.data) {
        throw createServerError(
          response,
          t('Failed to load model capabilities')
        )
      }
      return response.data
    },
  })

  const rows = useMemo<ModelCapabilityRow[]>(
    () => query.data?.items ?? [],
    [query.data]
  )
  const total = query.data?.total ?? 0

  const openCreate = useCallback(() => {
    setEditingRow(null)
    setFormOpen(true)
  }, [])
  const openEdit = useCallback((row: ModelCapabilityRow) => {
    setEditingRow(row)
    setFormOpen(true)
  }, [])
  const openDelete = useCallback((row: ModelCapabilityRow) => {
    setDeleteRow(row)
  }, [])

  const columnActions = useMemo<ModelCapabilityColumnActions>(
    () => ({ onEdit: openEdit, onDelete: openDelete }),
    [openEdit, openDelete]
  )
  // The resource-pool header doubles as the quick filter, so the table and the
  // toolbar stay in sync through this one setter.
  const onResourcePoolFilterChange = useCallback(
    (value: string) => {
      setFilters((previous) => ({ ...previous, resourcePool: value }))
      setPageIndex(0)
    },
    []
  )
  const columns = useModelCapabilityColumns(columnActions, {
    value: filters.resourcePool,
    onChange: onResourcePoolFilterChange,
  })

  const pagination = useMemo<PaginationState>(
    () => ({ pageIndex, pageSize }),
    [pageIndex, pageSize]
  )
  const onPaginationChange = useCallback<OnChangeFn<PaginationState>>(
    (updater) => {
      const next = typeof updater === 'function' ? updater(pagination) : updater
      setPageIndex(next.pageSize !== pageSize ? 0 : next.pageIndex)
      setPageSize(next.pageSize)
    },
    [pagination, pageSize]
  )
  const ensurePageInRange = useCallback((pageCount: number) => {
    setPageIndex((current) =>
      pageCount <= 0 ? 0 : Math.min(current, pageCount - 1)
    )
  }, [])

  const applyFilters = useCallback((next: CapabilityListFilters) => {
    setFilters(next)
    setPageIndex(0)
  }, [])
  const resetFilters = useCallback(() => {
    setFilters(EMPTY_FILTERS)
    setPageIndex(0)
  }, [])

  const { table } = useDataTable<ModelCapabilityRow>({
    data: rows,
    columns,
    pagination,
    onPaginationChange,
    manualPagination: true,
    enableRowSelection: false,
    totalCount: total,
    ensurePageInRange,
  })

  return (
    <>
      <SectionPageLayout fixedContent>
        <SectionPageLayout.Title>
          {t('Model capabilities')}
        </SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <Button
            size='sm'
            variant='outline'
            onClick={() => setImportOpen(true)}
          >
            <Upload className='mr-1 size-4' aria-hidden='true' />
            {t('Import')}
          </Button>
          <Button size='sm' onClick={openCreate}>
            <Plus className='mr-1 size-4' aria-hidden='true' />
            {t('Add capability')}
          </Button>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          {query.isError ? (
            <ErrorState
              description={query.error.message}
              onRetry={() => void query.refetch()}
            />
          ) : (
            <DataTablePage
              table={table}
              columns={columns}
              isLoading={query.isLoading || (query.isFetching && !query.data)}
              isFetching={query.isFetching}
              emptyTitle={t('No model capabilities found')}
              emptyDescription={t(
                'Add capability metadata to let the gateway validate model inputs, durations, and reference limits.'
              )}
              emptyAction={
                <Button size='sm' onClick={openCreate}>
                  <Plus className='mr-1 size-4' aria-hidden='true' />
                  {t('Add capability')}
                </Button>
              }
              skeletonKeyPrefix='model-capabilities-skeleton'
              toolbar={
                <CapabilitiesFilterBar
                  filters={filters}
                  onApply={applyFilters}
                  onReset={resetFilters}
                  total={total}
                />
              }
              mobileProps={{ getRowKey: (row) => row.original.id }}
            />
          )}
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <CapabilityFormDialog
        open={formOpen}
        onOpenChange={(open) => {
          setFormOpen(open)
          if (!open) setEditingRow(null)
        }}
        row={editingRow}
      />
      <CapabilityImportDialog open={importOpen} onOpenChange={setImportOpen} />
      <CapabilityDeleteDialog
        row={deleteRow}
        onClose={() => setDeleteRow(null)}
      />
    </>
  )
}
