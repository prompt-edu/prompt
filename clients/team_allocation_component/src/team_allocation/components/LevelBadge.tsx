import { ScoreLevel } from '@tumaet/prompt-shared-state'
import { cn, getLevelConfig } from '@tumaet/prompt-ui-components'
import { isKnownLevel, levelLabel } from '../utils/level'

const SCORE_LEVELS = [
  ScoreLevel.VeryBad,
  ScoreLevel.Bad,
  ScoreLevel.Ok,
  ScoreLevel.Good,
  ScoreLevel.VeryGood,
]

interface LevelBadgeProps {
  // 1..5 from very bad (red) to very good (blue), anything else is unknown
  level: number
  // Cards on the board leave an unknown level out, detail views say so
  showUnknown?: boolean
  className?: string
}

export const LevelBadge = ({ level, showUnknown = false, className }: LevelBadgeProps) => {
  const known = isKnownLevel(level)
  if (!known && !showUnknown) return null
  const config = getLevelConfig(known ? SCORE_LEVELS[level - 1] : ScoreLevel.Ok, !known)
  const label = levelLabel(level)
  return (
    <span
      className={cn(
        'inline-block shrink-0 whitespace-nowrap rounded-full border px-2 text-[11px] font-semibold leading-[18px]',
        config.selectedBg,
        config.textColor,
        config.border,
        className,
      )}
      title={`Level: ${label}`}
    >
      {label}
    </span>
  )
}
