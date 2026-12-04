import { ScoreLevel } from '@tumaet/prompt-shared-state'
import { Badge, cn, getLevelConfig } from '@tumaet/prompt-ui-components'
import { isKnownLevel, levelLabel } from '../utils/level'

const SCORE_LEVELS = [
  ScoreLevel.VeryBad,
  ScoreLevel.Bad,
  ScoreLevel.Ok,
  ScoreLevel.Good,
  ScoreLevel.VeryGood,
]

interface LevelBadgeProps {
  // 1..5 from very bad to very good, anything else is unknown
  level: number
  className?: string
}

export const LevelBadge = ({ level, className }: LevelBadgeProps) => {
  const known = isKnownLevel(level)
  const config = getLevelConfig(known ? SCORE_LEVELS[level - 1] : ScoreLevel.Ok, !known)
  return (
    <Badge
      variant='outline'
      className={cn(config.textColor, config.selectedBg, config.border, 'font-medium', className)}
    >
      {levelLabel(level)}
    </Badge>
  )
}
