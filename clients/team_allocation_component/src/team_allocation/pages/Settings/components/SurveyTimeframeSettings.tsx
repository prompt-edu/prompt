import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Input, Label } from '@tumaet/prompt-ui-components'
import dayjs from 'dayjs'
import timezone from 'dayjs/plugin/timezone'
import utc from 'dayjs/plugin/utc'
import { AlertCircle, CalendarIcon, Check, Loader2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useParams } from 'react-router-dom'
import { useDebouncedCallback } from 'use-debounce'
import type { SurveyTimeframe } from '../../../interfaces/timeframe'
import { teamAllocationCache } from '../../../network/cache'
import { updateSurveyTimeframe } from '../../../network/mutations/updateSurveyTimeframe'
import { AUTOSAVE_DELAY_MS } from './SaveStatus'

dayjs.extend(utc)
dayjs.extend(timezone)

// datetime-local inputs carry no time zone, so they show and take the browser's local time
const userTimeZone = Intl.DateTimeFormat().resolvedOptions().timeZone
const toInputValue = (date: Date) => dayjs(date).tz(userTimeZone).format('YYYY-MM-DDTHH:mm')
const fromInputValue = (value: string) => dayjs.tz(value, userTimeZone).utc().toDate()

interface SurveyTimeframeSettingsProps {
  surveyTimeframe: SurveyTimeframe
}

export const SurveyTimeframeSettings = ({ surveyTimeframe }: SurveyTimeframeSettingsProps) => {
  const { phaseId = '' } = useParams<{ phaseId: string }>()
  const queryClient = useQueryClient()

  const savedStart = surveyTimeframe.timeframeSet ? toInputValue(surveyTimeframe.surveyStart) : ''
  const savedEnd = surveyTimeframe.timeframeSet ? toInputValue(surveyTimeframe.surveyDeadline) : ''
  const [start, setStart] = useState(savedStart)
  const [end, setEnd] = useState(savedEnd)
  const [problem, setProblem] = useState<string | null>(null)

  const mutation = useMutation({
    mutationFn: (range: { start: Date; end: Date }) =>
      updateSurveyTimeframe(phaseId, range.start, range.end),
    onSuccess: () => teamAllocationCache.surveyTimeframeChanged(queryClient, phaseId),
  })

  const save = useDebouncedCallback((nextStart: string, nextEnd: string) => {
    if (!nextStart || !nextEnd) {
      setProblem('Set a start and an end.')
      return
    }
    const range = { start: fromInputValue(nextStart), end: fromInputValue(nextEnd) }
    if (range.start > range.end) {
      setProblem('The start must be before the end.')
      return
    }
    setProblem(null)
    if (nextStart !== savedStart || nextEnd !== savedEnd) mutation.mutate(range)
  }, AUTOSAVE_DELAY_MS)

  // Leaving the page saves what was typed last
  useEffect(() => () => void save.flush(), [save])

  const change = (nextStart: string, nextEnd: string) => {
    setStart(nextStart)
    setEnd(nextEnd)
    save(nextStart, nextEnd)
  }

  return (
    <div className='space-y-4 rounded-md border p-4'>
      <div>
        <h3 className='font-medium flex items-center gap-2'>
          <CalendarIcon className='h-4 w-4 text-primary' />
          Survey Timeframe
        </h3>
        <p className='text-sm text-muted-foreground mt-0.5'>
          Students can answer the survey between these dates, in your local time zone.
        </p>
      </div>
      <div className='grid sm:grid-cols-2 gap-6'>
        <div className='space-y-2'>
          <Label htmlFor='start-date-time' className='font-medium'>
            Start Date & Time
          </Label>
          <Input
            id='start-date-time'
            type='datetime-local'
            value={start}
            onChange={(e) => change(e.target.value, end)}
          />
        </div>
        <div className='space-y-2'>
          <Label htmlFor='end-date-time' className='font-medium'>
            End Date & Time
          </Label>
          <Input
            id='end-date-time'
            type='datetime-local'
            value={end}
            onChange={(e) => change(start, e.target.value)}
          />
        </div>
      </div>
      <p className='flex items-center gap-1.5 text-sm text-muted-foreground' aria-live='polite'>
        {problem ? (
          <span className='flex items-center gap-1.5 text-destructive'>
            <AlertCircle className='h-4 w-4' />
            {problem}
          </span>
        ) : mutation.isPending ? (
          <>
            <Loader2 className='h-4 w-4 animate-spin' />
            Saving...
          </>
        ) : mutation.isError ? (
          <span className='flex items-center gap-1.5 text-destructive'>
            <AlertCircle className='h-4 w-4' />
            Could not save the timeframe. Change it again to retry.
          </span>
        ) : mutation.isSuccess ? (
          <>
            <Check className='h-4 w-4' />
            Timeframe saved
          </>
        ) : null}
      </p>
    </div>
  )
}
