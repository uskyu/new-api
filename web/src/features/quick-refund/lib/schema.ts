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
import { z } from 'zod'

const MAX_REFUND_RANGE_MS = 7 * 24 * 60 * 60 * 1000

export const quickRefundSchema = z
  .object({
    startTime: z.string().min(1),
    endTime: z.string().min(1),
    channelIds: z.array(z.number()).min(1),
    modelNames: z.array(z.string()),
    ratio: z.coerce.number().int().min(1).max(100),
    reason: z.string().trim().min(1).max(500),
  })
  .refine(
    (value) =>
      Number.isFinite(new Date(value.startTime).getTime()) &&
      Number.isFinite(new Date(value.endTime).getTime()) &&
      new Date(value.startTime) <= new Date(value.endTime),
    {
      path: ['endTime'],
      message: 'End time must be after start time',
    }
  )
  .refine(
    (value) =>
      new Date(value.endTime).getTime() - new Date(value.startTime).getTime() <=
      MAX_REFUND_RANGE_MS,
    {
      path: ['endTime'],
      message: 'Refund time range must not exceed 7 days.',
    }
  )

export type QuickRefundFormValues = z.infer<typeof quickRefundSchema>
