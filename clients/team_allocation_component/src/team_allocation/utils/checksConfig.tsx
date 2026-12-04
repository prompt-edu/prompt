import { Laptop, Star } from 'lucide-react'
import type { LevelSource, MatchingStudent } from '../interfaces/matching'

export interface StudentCheck {
  label: string
  isPresent: (student: MatchingStudent) => boolean
  missingMessage: string
  problemDescription: string
  details: string
  icon: React.ReactNode
}

const LEVEL_DETAILS: Record<Exclude<LevelSource, 'none'>, string> = {
  assessment:
    'The level comes from the score level of an earlier assessment phase. Export it there.',
  application: 'The level comes from the application score. Score the applications first.',
}

// Only the data the matching uses: devices for constraints, and the level when it has a source
export const getChecks = (levelSource: LevelSource): StudentCheck[] => [
  {
    label: 'Devices',
    isPresent: (s) => (s.attributes.device?.length ?? 0) > 0,
    missingMessage: 'devices information',
    problemDescription: 'All students are missing information on which devices they have.',
    details: 'Ask about available devices. Export from the phase where collected.',
    icon: <Laptop className='h-4 w-4' />,
  },
  ...(levelSource === 'none'
    ? []
    : [
        {
          label: 'Level',
          isPresent: (s: MatchingStudent) => s.level > 0,
          missingMessage: 'a level',
          problemDescription: 'All students are missing a level.',
          details: LEVEL_DETAILS[levelSource],
          icon: <Star className='h-4 w-4' />,
        },
      ]),
]
