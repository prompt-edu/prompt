import type { MatchingStudent, MatchingTeam, Workspace } from '../../../interfaces/matching'
import { rankOf } from './board'

export const LEVEL_LABELS = ['Very bad', 'Bad', 'Ok', 'Good', 'Very good']
// Tailwind 500 shades of the getLevelConfig colors, for chart fills
export const LEVEL_FILLS = ['#ef4444', '#f97316', '#eab308', '#22c55e', '#3b82f6']
const UNKNOWN_FILL = '#a1a1aa'
const PALETTE = ['#3b82f6', '#14b8a6', '#f97316', '#a855f7', '#ec4899', '#eab308', '#0ea5e9']
const MAX_CATEGORY_SEGMENTS = PALETTE.length

export interface MetricSegment {
  label: string
  color: string
}

export interface Metric {
  key: string
  label: string
  segments: MetricSegment[]
  /** Index into segments. */
  segmentOf: (student: MatchingStudent, teamId: string) => number
}

const preferenceMetric: Metric = {
  key: 'preference',
  label: 'Priority distribution',
  segments: [
    { label: '1st choice', color: LEVEL_FILLS[3] },
    { label: '2nd or 3rd', color: LEVEL_FILLS[2] },
    { label: 'Lower', color: LEVEL_FILLS[0] },
    { label: 'No ranking', color: UNKNOWN_FILL },
  ],
  segmentOf: (student, teamId) => {
    const rank = rankOf(student, teamId)
    return rank === null ? 3 : rank === 1 ? 0 : rank <= 3 ? 1 : 2
  },
}

const levelMetric: Metric = {
  key: 'level',
  label: 'Level',
  segments: [
    ...LEVEL_LABELS.map((label, i) => ({ label, color: LEVEL_FILLS[i] })).reverse(),
    { label: 'Unknown', color: UNKNOWN_FILL },
  ],
  segmentOf: (student) => (student.level >= 1 && student.level <= 5 ? 5 - student.level : 5),
}

/** Metrics the statistics panel offers for this workspace. */
export const metricOptions = (workspace: Pick<Workspace, 'config' | 'attributes'>): Metric[] => {
  const metrics: Metric[] = []
  if (workspace.config.surveyEnabled) metrics.push(preferenceMetric)
  if (workspace.config.levelSource !== 'none') metrics.push(levelMetric)
  for (const attribute of workspace.attributes) {
    if (attribute.type !== 'category' || !attribute.values.length) continue
    const top = [...attribute.values]
      .sort((a, b) => b.count - a.count)
      .slice(0, MAX_CATEGORY_SEGMENTS)
    const other = attribute.values.length > top.length
    const index = new Map(top.map((v, i) => [v.value, i]))
    const segments = top.map((v, i) => ({ label: v.label, color: PALETTE[i] }))
    if (other) segments.push({ label: 'Other', color: '#71717a' })
    segments.push({ label: 'Unknown', color: UNKNOWN_FILL })
    metrics.push({
      key: attribute.key,
      label: attribute.label,
      segments,
      segmentOf: (student) => {
        const value = student.attributes[attribute.key]?.[0]
        if (value === undefined) return segments.length - 1
        return index.get(value) ?? (other ? top.length : segments.length - 1)
      },
    })
  }
  return metrics
}

export interface TeamFigures {
  team: MatchingTeam
  /** Segment index of every member, sorted, for the figure row. */
  memberSegments: number[]
}

export interface MetricAggregate {
  totals: number[]
  total: number
  teams: TeamFigures[]
}

export const aggregate = (
  metric: Metric,
  teams: { team: MatchingTeam; members: MatchingStudent[] }[],
): MetricAggregate => {
  const totals = metric.segments.map(() => 0)
  let total = 0
  const figures = teams.map(({ team, members }) => {
    const memberSegments = members.map((m) => metric.segmentOf(m, team.id)).sort((a, b) => a - b)
    for (const segment of memberSegments) totals[segment] += 1
    total += memberSegments.length
    return { team, memberSegments }
  })
  return { totals, total, teams: figures }
}
