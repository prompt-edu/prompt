import type { ElementType } from 'react'

export type ValidationResult = {
  label: string
  isValid: boolean
  details?: string
  problemDescription?: string
  completionRate: number
  icon: ElementType
}
