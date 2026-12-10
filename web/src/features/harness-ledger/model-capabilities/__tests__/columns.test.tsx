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
import type { CellContext } from '@tanstack/react-table'
import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { useModelCapabilityColumns } from '../lib/columns'
import type { ModelCapabilityRow } from '../types'

function capabilityRow(
  overrides: Partial<ModelCapabilityRow> = {}
): ModelCapabilityRow {
  return {
    id: 1,
    model_name: 'seedance-1.0',
    kind: 'video',
    duration_min: 0,
    duration_max: 0,
    duration_step: 0,
    fixed_durations: [],
    max_reference_images: 0,
    max_reference_videos: 0,
    ...overrides,
  }
}

function CellPreview(props: { row: ModelCapabilityRow; ids: string[] }) {
  const columns = useModelCapabilityColumns({
    onEdit: () => undefined,
    onDelete: () => undefined,
  })

  return (
    <table>
      <tbody>
        <tr>
          {props.ids.map((id) => {
            const column = columns.find(
              (candidate) =>
                candidate.id === id ||
                ('accessorKey' in candidate && candidate.accessorKey === id)
            )
            const context = {
              row: { original: props.row },
            } as unknown as CellContext<ModelCapabilityRow, unknown>
            return (
              <td key={id} data-testid={`cell-${id}`}>
                {column && typeof column.cell === 'function'
                  ? column.cell(context)
                  : null}
              </td>
            )
          })}
        </tr>
      </tbody>
    </table>
  )
}

describe('model capability table cells', () => {
  it('renders an em dash instead of a zero duration range and zero reference limits', () => {
    render(
      <CellPreview
        row={capabilityRow()}
        ids={['duration', 'reference_limits']}
      />
    )

    expect(screen.getByTestId('cell-duration')).toHaveTextContent('—')
    expect(screen.getByTestId('cell-reference_limits')).toHaveTextContent('—')
    expect(screen.queryByText('0–0 seconds')).not.toBeInTheDocument()
  })

  it('shows fixed durations before any range value', () => {
    render(
      <CellPreview
        row={capabilityRow({
          duration_min: 0,
          duration_max: 0,
          fixed_durations: [4, 8],
        })}
        ids={['duration']}
      />
    )

    expect(screen.getByTestId('cell-duration')).toHaveTextContent(
      'Fixed: 4, 8 seconds'
    )
  })

  it('renders only positive reference limits', () => {
    render(
      <CellPreview
        row={capabilityRow({
          max_reference_images: 3,
          max_reference_videos: 0,
        })}
        ids={['reference_limits']}
      />
    )

    const cell = screen.getByTestId('cell-reference_limits')
    expect(cell).toHaveTextContent('Images: 3')
    expect(cell).not.toHaveTextContent('Videos: 0')
  })

  it('renders the update author as a user id', () => {
    render(
      <CellPreview
        row={capabilityRow({ updated_by: 42 })}
        ids={['model_name']}
      />
    )

    expect(screen.getByTestId('cell-model_name')).toHaveTextContent(
      'Updated by #42'
    )
  })

  it('summarizes every verification status instead of only declared entries', () => {
    render(
      <CellPreview
        row={capabilityRow({
          verification: [
            {
              input_mode: 'text_to_video',
              aspect_ratio: '16:9',
              resolution: '',
              status: 'verified',
              evidence_request_id: 'req_1',
              note: '',
            },
            {
              input_mode: 'text_to_video',
              aspect_ratio: '9:16',
              resolution: '',
              status: 'declared',
              evidence_request_id: '',
              note: '',
            },
            {
              input_mode: 'reference_image',
              aspect_ratio: '1:1',
              resolution: '',
              status: 'unknown',
              evidence_request_id: '',
              note: '',
            },
          ],
        })}
        ids={['verification']}
      />
    )

    const cell = screen.getByTestId('cell-verification')
    expect(cell).toHaveTextContent('Verified 1')
    expect(cell).toHaveTextContent('Declared 1')
    expect(cell).toHaveTextContent('Unknown 1')
    expect(cell.textContent).toMatch(
      /Verified 1\s*\/\s*Declared 1\s*\/\s*Unknown 1/
    )
  })
})
