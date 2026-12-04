export type ValidationResult = {
  label: string
  isValid: boolean
  details?: string
  problemDescription?: string
  completionRate: number
  icon: React.ReactNode
}
