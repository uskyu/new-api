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
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { Checkbox } from '@/components/ui/checkbox'
import { cn } from '@/lib/utils'

interface CheckableBadgeGroupProps {
  options: string[]
  value: string[]
  onChange: (values: string[]) => void
  labelKeys?: Record<string, string>
}

export function CheckableBadgeGroup(props: CheckableBadgeGroupProps) {
  const { t } = useTranslation()
  const baseId = useId()

  return (
    <div className='flex flex-wrap gap-2'>
      {props.options.map((option, index) => {
        const checked = props.value.includes(option)
        const optionId = `${baseId}-${index}`
        const labelKey = props.labelKeys?.[option]
        return (
          <label
            key={option}
            htmlFor={optionId}
            className={cn(
              'border-input flex cursor-pointer items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium transition-colors',
              checked
                ? 'border-primary bg-primary/10 text-primary'
                : 'text-muted-foreground hover:text-foreground'
            )}
          >
            <Checkbox
              id={optionId}
              className='size-3.5'
              checked={checked}
              onCheckedChange={(next) => {
                if (next === true) {
                  props.onChange([...props.value, option])
                  return
                }
                props.onChange(props.value.filter((value) => value !== option))
              }}
            />
            <span>{labelKey ? t(labelKey) : option}</span>
          </label>
        )
      })}
    </div>
  )
}
