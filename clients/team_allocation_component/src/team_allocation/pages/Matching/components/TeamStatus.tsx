import { cn } from '@tumaet/prompt-ui-components'
import { Check } from 'lucide-react'
import type { MouseEvent } from 'react'
import { useMatchingSettings } from '../MatchingContext'
import type { TeamState } from '../utils/board'
import { boundsLabel, openChipLabel, ruleKey, ruleLabel } from '../utils/constraints'
import { useMatchingUiStore } from '../zustand/useMatchingUiStore'

export const SeverityIcon = ({ state }: { state: TeamState }) => {
  const { severity, hardOpen, softOpen } = state.evaluation
  const label =
    severity === 'ok' ? 'All constraints met' : `${hardOpen} hard and ${softOpen} soft open`
  return (
    <span
      className={cn(
        'grid size-[22px] shrink-0 place-items-center rounded-full text-xs font-bold',
        severity === 'ok' && 'bg-background text-green-600',
        severity === 'soft' && 'bg-amber-500 text-white',
        severity === 'hard' && 'bg-red-600 text-white',
      )}
      title={label}
      role='img'
      aria-label={label}
    >
      {severity === 'ok' ? <Check className='size-3.5' aria-hidden /> : '!'}
    </span>
  )
}

export const sizeText = (state: TeamState): string => {
  const { minSize, maxSize } = state.evaluation
  const n = state.members.length
  if (minSize === null && maxSize === null) return `${n}`
  if (maxSize === null) return `${n} / ${minSize}+`
  return `${n} / ${minSize ?? 0}-${maxSize}`
}

/** Chips of the unmet constraints. Hover or focus highlights the students who count for one. */
export const OpenChips = ({ state }: { state: TeamState }) => {
  const { attributes } = useMatchingSettings()
  const set = useMatchingUiStore((s) => s.set)
  const open = state.evaluation.results.filter((r) => r.state !== 'ok')
  if (!open.length) return null
  const clear = () => set({ highlight: null })
  return (
    <div className='flex flex-wrap gap-1'>
      {open.map((result) => {
        const show = () => set({ highlight: { teamId: state.team.id, rule: result.rule } })
        return (
          <button
            type='button'
            key={ruleKey(result.rule)}
            className={cn(
              'cursor-help whitespace-nowrap rounded px-1.5 text-[11px] tabular-nums',
              result.rule.hard
                ? 'bg-red-100 text-red-700 dark:bg-red-950 dark:text-red-300'
                : 'bg-amber-100 text-amber-700 dark:bg-amber-950 dark:text-amber-300',
            )}
            title={`${ruleLabel(result.rule, attributes)}, ${boundsLabel(result.rule)}, ${
              result.rule.hard ? 'hard' : 'soft'
            }. Hover to highlight the students who count for it.`}
            onMouseEnter={show}
            onFocus={show}
            onMouseLeave={clear}
            onBlur={clear}
            onClick={(event: MouseEvent) => event.stopPropagation()}
          >
            {openChipLabel(result, attributes)}
          </button>
        )
      })}
    </div>
  )
}
