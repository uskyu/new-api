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
import type { TFunction } from 'i18next'
import { BookOpen, Cpu, Layers, ListOrdered } from 'lucide-react'

import type { NavGroup, SidebarView } from '../types'

/**
 * Sidebar nav groups for the Harness ledger nested view.
 *
 * The ledger list and its routing configuration share one workspace so
 * operators can move between booked traffic and the pool/pricing rules
 * that produced it without leaving the drill-in sidebar.
 */
function getHarnessLedgerNavGroups(t: TFunction): NavGroup[] {
  return [
    {
      id: 'harness-ledger',
      title: t('Ledger & routing'),
      items: [
        {
          title: t('Ledger'),
          url: '/harness-ledger',
          icon: BookOpen,
        },
        {
          title: t('资源池分组'),
          url: '/harness-ledger/resource-pools',
          icon: Layers,
        },
        {
          title: t('Pricing group priority'),
          url: '/harness-ledger/pricing-groups',
          icon: ListOrdered,
        },
        {
          title: t('Model capabilities'),
          url: '/harness-ledger/model-capabilities',
          icon: Cpu,
        },
      ],
    },
  ]
}

/**
 * Nested sidebar view for `/harness-ledger/*`.
 *
 * Shares the same drill-in pattern as System Settings: entering the
 * workspace replaces the root navigation and offers a "Back to
 * Dashboard" affordance. All four entries stay root-administrator only
 * through the route guards; the root navigation entry remains as-is.
 */
export const HARNESS_LEDGER_VIEW: SidebarView = {
  id: 'harness-ledger',
  pathPattern: /^\/harness-ledger(\/|$)/,
  parent: {
    to: '/dashboard/overview',
    label: 'Back to Dashboard',
  },
  getNavGroups: getHarnessLedgerNavGroups,
}
