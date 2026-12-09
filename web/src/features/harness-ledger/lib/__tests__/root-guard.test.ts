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
import { isRedirect } from '@tanstack/react-router'
import { afterEach, describe, expect, it } from 'vitest'

import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { requireRootAdmin } from '../root-guard'

afterEach(() => {
  useAuthStore.getState().auth.reset()
})

function redirectTarget(run: () => void): string | undefined {
  try {
    run()
  } catch (error) {
    if (isRedirect(error)) return error.options.to
  }
  return undefined
}

describe('harness ledger route guard', () => {
  it('redirects anonymous and regular admin users to 403', () => {
    useAuthStore.getState().auth.reset()
    expect(redirectTarget(requireRootAdmin)).toBe('/403')

    useAuthStore.getState().auth.setUser({
      id: 1,
      username: 'admin',
      role: ROLE.ADMIN,
    })
    expect(redirectTarget(requireRootAdmin)).toBe('/403')
  })

  it('allows the root administrator through', () => {
    useAuthStore.getState().auth.setUser({
      id: 1,
      username: 'root',
      role: ROLE.SUPER_ADMIN,
    })
    expect(redirectTarget(requireRootAdmin)).toBeUndefined()
  })
})
