import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
  Label,
} from '@tumaet/prompt-ui-components'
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
