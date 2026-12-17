import { GraduationCap, Laptop, MapPin, Star } from 'lucide-react'
import type { ElementType } from 'react'
import type { ConstraintInput, LevelSource, MatchingStudent } from '../interfaces/matching'

export interface StudentCheck {
  label: string
  isPresent: (student: MatchingStudent) => boolean
  missingMessage: string
  problemDescription: string
  details: string
  icon: ElementType
}

const LEVEL_DETAILS: Record<Exclude<LevelSource, 'none'>, string> = {
  assessment:
    'The level comes from the score level of an earlier assessment phase. Export it there.',
  application: 'The level comes from the application score. Score the applications first.',
}

const NATIONALITY_CHECK: StudentCheck = {
  label: 'Nationality',
  isPresent: (s) => !!s.nationality,
  missingMessage: 'a nationality',
  problemDescription: 'All students are missing a nationality.',
  details:
    'A student without a nationality counts as not on a country list and as no match for nationality rules. Students enter it in their profile when they apply.',
  icon: MapPin,
}

const STUDY_PROGRAM_CHECK: StudentCheck = {
  label: 'Study program',
  isPresent: (s) => !!s.studyProgram && s.studyProgram !== 'Other',
  missingMessage: 'a study program from the central list',
  problemDescription: 'No student has a study program from the central list.',
  details:
    'A study program that is not on the list under Admin > Study Programs counts as Other. Add the missing programs there.',
  icon: GraduationCap,
}

// Only the data the matching uses: devices for constraints, the level when it has a source, and
// nationality and study program once an active constraint asks for them
export const getChecks = (
  levelSource: LevelSource,
  constraints: Pick<ConstraintInput, 'attributeKey' | 'active'>[] = [],
): StudentCheck[] => [
  {
    label: 'Devices',
    isPresent: (s) => (s.attributes.device?.length ?? 0) > 0,
    missingMessage: 'devices information',
    problemDescription: 'All students are missing information on which devices they have.',
    details: 'Ask about available devices. Export from the phase where collected.',
    icon: Laptop,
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
          icon: Star,
        },
      ]),
  ...(constraints.some((c) => c.active && c.attributeKey === 'nationality')
    ? [NATIONALITY_CHECK]
    : []),
  ...(constraints.some((c) => c.active && c.attributeKey === 'studyProgram')
    ? [STUDY_PROGRAM_CHECK]
    : []),
]
