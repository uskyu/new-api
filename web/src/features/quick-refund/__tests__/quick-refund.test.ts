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
import { describe, expect, it, vi } from 'vitest'

import { resolveRefundIdempotencyState } from '../lib/idempotency'
import { quickRefundSchema } from '../lib/schema'

const validRefund = {
  startTime: '2025-01-01T00:00',
  endTime: '2025-01-08T00:00',
  channelIds: [3],
  modelNames: [],
  ratio: 100,
  reason: 'Billing incident',
}

describe('quick refund request validation', () => {
  it('accepts the maximum seven day window and rejects a longer window', () => {
    expect(quickRefundSchema.safeParse(validRefund).success).toBe(true)
    expect(
      quickRefundSchema.safeParse({
        ...validRefund,
        endTime: '2025-01-08T00:01',
      }).success
    ).toBe(false)
  })

  it('rejects a time range whose end comes before its start', () => {
    expect(
      quickRefundSchema.safeParse({
        ...validRefund,
        endTime: '2024-12-31T23:59',
      }).success
    ).toBe(false)
  })

  it('rejects a refund without any selected channel', () => {
    expect(
      quickRefundSchema.safeParse({ ...validRefund, channelIds: [] }).success
    ).toBe(false)
  })
})

describe('refund submission idempotency', () => {
  it('reuses the key for a retry and creates a new key when the payload changes', () => {
    const createKey = vi
      .fn<() => string>()
      .mockReturnValueOnce('key-1')
      .mockReturnValueOnce('key-2')

    const first = resolveRefundIdempotencyState('payload-a', null, createKey)
    const retry = resolveRefundIdempotencyState('payload-a', first, createKey)
    const next = resolveRefundIdempotencyState('payload-b', retry, createKey)

    expect(retry).toBe(first)
    expect(next.key).toBe('key-2')
    expect(createKey).toHaveBeenCalledTimes(2)
  })
})
