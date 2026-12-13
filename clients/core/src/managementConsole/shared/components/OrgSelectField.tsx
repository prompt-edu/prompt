import {
  Button,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@tumaet/prompt-ui-components'
import { useEffect } from 'react'
import type { FieldValues, Path, PathValue, UseFormReturn } from 'react-hook-form'
import type { NewCourseOrg } from '../hooks/useNewCourseOrg'

interface OrgFormValues extends FieldValues {
  orgID?: string
}

interface OrgSelectFieldProps<T extends OrgFormValues> extends NewCourseOrg {
  form: UseFormReturn<T>
}

const NO_ORG = 'none'
const ORG_FIELD = 'orgID'

// Submits only once a required org is chosen
export const requireOrg =
  <T extends OrgFormValues>(
    form: UseFormReturn<T>,
    required: boolean,
    onSubmit: (data: T) => void,
  ) =>
  (data: T) => {
    if (required && !data.orgID) {
      form.setError(ORG_FIELD as Path<T>, { message: 'Choose an org for the course' })
      return
    }
    onSubmit(data)
  }

export const OrgSelectField = <T extends OrgFormValues>({
  form,
  orgs,
  required,
  defaultOrgID,
  isLoading,
  isError,
  retry,
}: OrgSelectFieldProps<T>) => {
  // Set as the field's default value, once, so a choice survives going back to the form and a reset
  // returns to it
  useEffect(() => {
    if (defaultOrgID !== undefined && form.formState.defaultValues?.orgID === undefined) {
      form.resetField(ORG_FIELD as Path<T>, {
        defaultValue: defaultOrgID as PathValue<T, Path<T>>,
      })
    }
  }, [form, defaultOrgID])

  // A required org shows while the orgs load or fail, so the form never goes on without one
  if (orgs.length === 0 && !required) {
    return null
  }
  return (
    <FormField
      control={form.control}
      name={ORG_FIELD as Path<T>}
      render={({ field }) => (
        <FormItem>
          <FormLabel>
            Org {!required && <span className='text-muted-foreground font-normal'>(optional)</span>}
          </FormLabel>
          <Select
            disabled={isLoading || isError}
            onValueChange={(value) => field.onChange(value === NO_ORG ? undefined : value)}
            value={field.value ?? (required ? '' : NO_ORG)}
          >
            <FormControl>
              <SelectTrigger aria-required={required}>
                <SelectValue placeholder={isLoading ? 'Loading your orgs...' : 'Choose an org'} />
              </SelectTrigger>
            </FormControl>
            <SelectContent>
              {!required && <SelectItem value={NO_ORG}>No org</SelectItem>}
              {orgs.map((org) => (
                <SelectItem key={org.id} value={org.id}>
                  {org.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {isError ? (
            <div className='flex items-center gap-2 text-sm text-destructive'>
              <span>Could not load your orgs.</span>
              <Button type='button' variant='outline' size='sm' onClick={() => retry()}>
                Retry
              </Button>
            </div>
          ) : (
            <FormDescription>The Admins of the org manage all of its courses.</FormDescription>
          )}
          <FormMessage />
        </FormItem>
      )}
    />
  )
}
