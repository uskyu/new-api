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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'

import { RefundHistory } from '../refund-history'

it('shows a retry action when refund history fails to load', async () => {
  const user = userEvent.setup()
  const onRefresh = vi.fn()

  render(
    <RefundHistory
      loading={false}
      error
      fetching={false}
      selectedBatch={null}
      selectedLoading={false}
      onSelect={vi.fn()}
      onCloseDetails={vi.fn()}
      onPageChange={vi.fn()}
      onDetailPageChange={vi.fn()}
      onRefresh={onRefresh}
    />
  )

  expect(screen.getByRole('alert')).toHaveTextContent(
    'Failed to load refund history.'
  )
  await user.click(screen.getByRole('button', { name: 'Retry' }))
  expect(onRefresh).toHaveBeenCalledOnce()
})
