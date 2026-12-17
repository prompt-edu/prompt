import {
  Alert,
  AlertDescription,
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
  Label,
} from '@tumaet/prompt-ui-components'
import { AlertTriangle } from 'lucide-react'
import type { ReactNode } from 'react'
import type { MatchingConfigInput } from '../../../interfaces/matching'

// A function patch reads the latest draft, for editors that keep their first change handler
export type ConfigChange = (
  patch:
    | Partial<MatchingConfigInput>
    | ((current: MatchingConfigInput) => Partial<MatchingConfigInput>),
) => void

interface SettingsSectionProps {
  icon: ReactNode
  title: string
  description: string
  action?: ReactNode
  children: ReactNode
}

export const SettingsSection = ({
  icon,
  title,
  description,
  action,
  children,
}: SettingsSectionProps) => (
  <Card className='w-full'>
    <CardHeader>
      <div className='flex flex-wrap items-start justify-between gap-2'>
        <div>
          <CardTitle className='text-xl flex items-center gap-2'>
            {icon}
            {title}
          </CardTitle>
          <CardDescription className='mt-1.5'>{description}</CardDescription>
        </div>
        {action}
      </div>
    </CardHeader>
    <CardContent className='space-y-5'>{children}</CardContent>
  </Card>
)

interface SettingRowProps {
  id: string
  label: string
  description?: string
  children: ReactNode
}

// One setting: label and explanation on the left, the control on the right
export const SettingRow = ({ id, label, description, children }: SettingRowProps) => (
  <div className='flex flex-wrap items-center justify-between gap-x-6 gap-y-2'>
    <div className='min-w-0 flex-1 basis-64'>
      <Label htmlFor={id} className='font-medium'>
        {label}
      </Label>
      {description && <p className='text-sm text-muted-foreground mt-0.5'>{description}</p>}
    </div>
    <div className='shrink-0'>{children}</div>
  </div>
)

interface UnusableConstraintsProps {
  count: number
  need: string
  fix: string
}

// Shown where a setting stops collecting data that active constraints ask for
export const UnusableConstraints = ({ count, need, fix }: UnusableConstraintsProps) =>
  count > 0 ? (
    <Alert className='border-amber-300 text-amber-800 dark:text-amber-200'>
      <AlertTriangle className='h-4 w-4' />
      <AlertDescription>
        {count === 1 ? '1 constraint needs' : `${count} constraints need`} students with {need}, but
        this phase has none. No matching run can meet {count === 1 ? 'it' : 'them'}: {fix}, or
        remove {count === 1 ? 'it' : 'them'} under Projects or on the Matching page.
      </AlertDescription>
    </Alert>
  ) : null
