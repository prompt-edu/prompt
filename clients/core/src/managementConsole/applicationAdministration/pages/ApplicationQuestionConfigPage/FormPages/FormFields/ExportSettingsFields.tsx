import type { QuestionConfigFormData } from '@core/validations/questionConfig'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  Switch,
} from '@tumaet/prompt-ui-components'
import type { UseFormReturn } from 'react-hook-form'

interface ExportSettingsFieldsProps {
  form: UseFormReturn<QuestionConfigFormData>
  csvExportEnabled: boolean
  csvExportDisabled: boolean
  onCsvExportEnabledChange: (checked: boolean) => void
  // File upload answers are not passed to later phases, so their questions have no toggle.
  exportableToOtherPhases: boolean
}

export const ExportSettingsFields = ({
  form,
  csvExportEnabled,
  csvExportDisabled,
  onCsvExportEnabledChange,
  exportableToOtherPhases,
}: ExportSettingsFieldsProps) => {
  return (
    <div className='space-y-2'>
      <label className='text-sm font-medium leading-none'>Export Settings</label>
      <div className='flex flex-row items-center justify-between rounded-lg border p-4 bg-white dark:bg-black'>
        <div className='space-y-0.5'>
          <label className='text-base font-medium leading-none'>Export to CSV</label>
          <p className='text-sm text-muted-foreground'>
            Include this question as a column in application CSV exports
          </p>
          {csvExportDisabled && (
            <p className='text-sm text-muted-foreground'>
              Save this question before changing its CSV export setting
            </p>
          )}
        </div>
        <Switch
          checked={csvExportEnabled}
          disabled={csvExportDisabled}
          onCheckedChange={onCsvExportEnabledChange}
          aria-label='Toggle CSV export for this question'
        />
      </div>
      {exportableToOtherPhases && (
        <FormField
          control={form.control}
          name='accessibleForOtherPhases'
          render={({ field }) => (
            <FormItem className='flex flex-row items-center justify-between rounded-lg border p-4 bg-white dark:bg-black'>
              <div className='space-y-0.5'>
                <FormLabel className='text-base'>Accessible for Other Phases</FormLabel>
                <FormDescription>
                  Make the answers available to later phases of this course
                </FormDescription>
              </div>
              <FormControl>
                <Switch
                  checked={!!field.value}
                  onCheckedChange={field.onChange}
                  aria-label='Toggle accessibility for other phases'
                />
              </FormControl>
            </FormItem>
          )}
        />
      )}
    </div>
  )
}
