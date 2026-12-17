import type { CoursePhaseEnrollment } from '@core/managementConsole/shared/interfaces/StudentEnrollment'
import { PassStatus } from '@tumaet/prompt-shared-state'
import { describe, expect, it } from 'vitest'
import { getEarlierPhases } from './phaseStudentDetailsUtils'

const phase = (coursePhaseId: string): CoursePhaseEnrollment => ({
  coursePhaseId,
  name: coursePhaseId,
  isInitialPhase: false,
  coursePhaseType: { id: 't', name: 'Application' },
  passStatus: PassStatus.PASSED,
  lastModified: null,
})

describe('getEarlierPhases', () => {
  it('keeps only the phases before the current one, in order', () => {
    expect(
      getEarlierPhases([phase('a'), phase('b'), phase('c')], 'c').map((p) => p.coursePhaseId),
    ).toEqual(['a', 'b'])
    expect(getEarlierPhases([phase('a'), phase('b')], 'a')).toHaveLength(0)
  })
  it('returns everything when the current phase is not part of the course', () => {
    expect(getEarlierPhases([phase('a')], 'x')).toHaveLength(1)
  })
})
