import { Input } from '@tumaet/prompt-ui-components'
import type { ComponentProps } from 'react'

interface NumberInputProps
  extends Omit<ComponentProps<typeof Input>, 'value' | 'onChange' | 'type'> {
  value: number | null
  // null when the field is empty
  onValueChange: (value: number | null) => void
}

export const NumberInput = ({ value, onValueChange, ...props }: NumberInputProps) => (
  <Input
    {...props}
    type='number'
    value={value === null || Number.isNaN(value) ? '' : value}
    onChange={(e) => onValueChange(e.target.value === '' ? null : e.target.valueAsNumber)}
  />
)
