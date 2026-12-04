import { ScoreLevel } from '@tumaet/prompt-shared-state'
import { cn, getLevelConfig } from '@tumaet/prompt-ui-components'
import { LEVEL_LABELS } from '../utils/statistics'

const SCORE_LEVELS = [
  ScoreLevel.VeryBad,
  ScoreLevel.Bad,
  ScoreLevel.Ok,
  ScoreLevel.Good,
  ScoreLevel.VeryGood,
]

/** The five PROMPT levels, 1 = very bad (red) to 5 = very good (blue). Nothing for unknown. */
export const LevelBadge = ({ level, className }: { level: number; className?: string }) => {
  if (level < 1 || level > 5) return null
  const config = getLevelConfig(SCORE_LEVELS[level - 1])
  return (
    <span
      className={cn(
        'inline-block shrink-0 whitespace-nowrap rounded-full px-2 text-[11px] font-semibold leading-[18px]',
        config.selectedBg,
        config.textColor,
        className,
      )}
      title={`Level: ${LEVEL_LABELS[level - 1]}`}
    >
      {LEVEL_LABELS[level - 1]}
    </span>
  )
}

const GENDER_SYMBOLS: Record<string, string> = { female: '♀', male: '♂', diverse: '⚧' }

export const GenderMark = ({ gender }: { gender: string | null }) =>
  gender && GENDER_SYMBOLS[gender] ? (
    <span className='mr-1 text-muted-foreground' title={gender} role='img' aria-label={gender}>
      {GENDER_SYMBOLS[gender]}
    </span>
  ) : null
