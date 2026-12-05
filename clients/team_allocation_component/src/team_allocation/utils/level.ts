import { SKILL_LEVEL_LABELS, SKILL_LEVEL_ORDER } from '../interfaces/skillResponse'

// Matching levels run 1..5 from very bad to very good, 0 is unknown
export const isKnownLevel = (level: number): boolean =>
  Number.isInteger(level) && level >= 1 && level <= 5

export const levelLabel = (level: number): string =>
  isKnownLevel(level) ? SKILL_LEVEL_LABELS[SKILL_LEVEL_ORDER[level - 1]] : 'Unknown'
