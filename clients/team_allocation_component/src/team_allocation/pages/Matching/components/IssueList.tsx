import { Alert, AlertDescription } from '@tumaet/prompt-ui-components'
import { AlertTriangle, Info } from 'lucide-react'

export interface Issue {
  message: string
  tone: 'info' | 'warning' | 'error'
}

/** Pre-check findings and run diagnoses, one alert each. */
export const IssueList = ({ issues }: { issues: Issue[] }) =>
  issues.length ? (
    <div className='flex flex-col gap-1.5'>
      {issues.map((issue) => (
        <Alert
          key={issue.message}
          variant={issue.tone === 'error' ? 'destructive' : 'default'}
          className={
            issue.tone === 'warning' ? 'border-amber-300 text-amber-800 dark:text-amber-200' : ''
          }
        >
          {issue.tone === 'info' ? (
            <Info className='size-4' />
          ) : (
            <AlertTriangle className='size-4' />
          )}
          <AlertDescription>{issue.message}</AlertDescription>
        </Alert>
      ))}
    </div>
  ) : null
