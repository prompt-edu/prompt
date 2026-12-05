import { Badge, cn } from '@tumaet/prompt-ui-components'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useMatchingData, useMatchingSettings } from '../MatchingContext'
import { studentName } from '../utils/board'
import {
  boundsLabel,
  memberRuleStatus,
  ruleKey,
  ruleLabel,
  ruleShortLabel,
  studentMatches,
  TEAM_SIZE_KEY,
} from '../utils/constraints'
import { useMatchingUiStore } from '../zustand/useMatchingUiStore'
import { CARD_POPOVER_ID } from './StudentCard'

const TONE_CLASS = {
  ok: 'bg-green-100 text-green-700 dark:bg-green-950 dark:text-green-300',
  info: 'bg-blue-100 text-blue-700 dark:bg-blue-950 dark:text-blue-300',
  soft: 'bg-amber-100 text-amber-700 dark:bg-amber-950 dark:text-amber-300',
  hard: 'bg-red-100 text-red-700 dark:bg-red-950 dark:text-red-300',
}

/** One shared popover for every card: which constraints of the project the student counts for. */
export const CardPopover = () => {
  const hover = useMatchingUiStore((s) => s.hoverCard)
  const set = useMatchingUiStore((s) => s.set)
  const { model } = useMatchingData()
  const { attributes } = useMatchingSettings()
  const ref = useRef<HTMLDivElement>(null)
  const [position, setPosition] = useState({ left: -9999, top: 0 })

  useEffect(() => {
    if (!hover) return
    const close = () => set({ hoverCard: null })
    window.addEventListener('scroll', close, true)
    return () => window.removeEventListener('scroll', close, true)
  }, [hover, set])

  useLayoutEffect(() => {
    if (!hover || !ref.current) return
    const { anchor } = hover
    const width = ref.current.offsetWidth
    const height = ref.current.offsetHeight
    const fitsRight = anchor.right + 8 + width <= document.documentElement.clientWidth
    setPosition({
      left: Math.max(8, fitsRight ? anchor.right + 8 : anchor.left - 8 - width),
      top: Math.max(8, Math.min(anchor.top, window.innerHeight - height - 8)),
    })
  }, [hover])

  const student = hover ? model.board.studentById.get(hover.studentId) : undefined
  const state = hover ? model.teams.get(hover.teamId) : undefined
  if (!hover || !student || !state) return null

  const results = state.evaluation.results.filter((r) => r.rule.attributeKey !== TEAM_SIZE_KEY)
  const mine = results.filter((r) => studentMatches(student, r.rule))
  const rest = results.filter((r) => !studentMatches(student, r.rule))

  return (
    <div
      ref={ref}
      id={CARD_POPOVER_ID}
      role='tooltip'
      style={{ left: position.left, top: position.top }}
      className='pointer-events-none fixed z-50 flex w-[300px] max-w-[calc(100%-16px)] flex-col gap-2 rounded-lg border bg-popover px-3 py-2.5 text-[13px] text-popover-foreground shadow-lg'
    >
      <div className='flex items-baseline justify-between gap-2'>
        <b>{studentName(student)}</b>
        <span className='whitespace-nowrap text-xs text-muted-foreground'>
          counts for {mine.length} of {results.length}
        </span>
      </div>
      {mine.length ? (
        <ul className='flex flex-col gap-1.5'>
          {mine.map((result) => {
            const status = memberRuleStatus(student, result)
            return (
              <li key={ruleKey(result.rule)} className='flex items-center gap-2'>
                <div className='min-w-0 flex-1'>
                  {ruleLabel(result.rule, attributes)}
                  <small className='block text-[11px] text-muted-foreground'>
                    {boundsLabel(result.rule)} · {result.rule.hard ? 'hard' : 'soft'}
                  </small>
                </div>
                <Badge className={cn('border-transparent', TONE_CLASS[status.tone])}>
                  {status.text}
                </Badge>
              </li>
            )
          })}
        </ul>
      ) : (
        <div className='text-muted-foreground'>
          {results.length
            ? `Counts for none of the constraints of ${state.team.name}.`
            : `${state.team.name} has no constraints besides team size.`}
        </div>
      )}
      {rest.length > 0 && mine.length > 0 && (
        <div className='border-t pt-1.5 text-xs text-muted-foreground'>
          Does not count for: {rest.map((r) => ruleShortLabel(r.rule, attributes)).join(', ')}
        </div>
      )}
    </div>
  )
}
