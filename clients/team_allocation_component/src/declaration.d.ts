declare module 'core/provide' {
  import type React from 'react'

  export const StudentNotesAndHistory: React.ComponentType<{
    studentId: string
    currentCourseId?: string
  }>
  export const PhaseStudentDetails: React.ComponentType<{
    courseId: string
    coursePhaseId: string
    courseParticipationId: string
    studentId: string
  }>
}
