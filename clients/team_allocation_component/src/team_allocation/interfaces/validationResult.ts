export type ValidationResult = {
  label: string
  isValid: boolean
  details?: string
  problemDescription?: string
  category: 'previous' | 'devices' | 'comments' | 'score' | 'survey'
  highLevelCategory: 'previous' | 'survey'
  completionRate: number
  icon: React.ReactNode
}
