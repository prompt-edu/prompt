import { QueryClient, QueryObserver } from '@tanstack/react-query'
import { beforeEach, describe, expect, it } from 'vitest'

import { coreCache } from './events'
import { coreKeys } from './keys'

const COURSE = 'course-1'
const OTHER_COURSE = 'course-2'
const PHASE = 'phase-1'
const OTHER_PHASE = 'phase-2'
const PARTICIPATION = 'participation-1'
const CAMPAIGN = 'campaign-1'
const STUDENT = 'student-1'
const ORG = 'org-1'
const OTHER_ORG = 'org-2'
const OWN_ORG_ROLES = ['org-ase-Admin']
const OTHER_OWN_ORG_ROLES = ['org-ase-Member']

let queryClient: QueryClient

const seed = (...keys: readonly (readonly unknown[])[]): void => {
  for (const key of keys) {
    queryClient.setQueryData(key, 'seeded')
  }
}

const isInvalidated = (key: readonly unknown[]): boolean =>
  queryClient.getQueryState(key)?.isInvalidated === true

beforeEach(() => {
  queryClient = new QueryClient()
})

describe('coursesChanged', () => {
  it('invalidates the course list', () => {
    seed(coreKeys.courses.all())

    coreCache.coursesChanged(queryClient)

    expect(isInvalidated(coreKeys.courses.all())).toBe(true)
  })

  it('leaves the own-course list alone, which is a separate cache', () => {
    seed(coreKeys.courses.own())

    coreCache.coursesChanged(queryClient)

    expect(isInvalidated(coreKeys.courses.own())).toBe(false)
  })
})

describe('courseCreated', () => {
  it('resolves only once the course list has been fetched again', async () => {
    let fetches = 0
    await queryClient.fetchQuery({
      queryKey: coreKeys.courses.all(),
      queryFn: () => {
        fetches += 1
        return 'courses'
      },
    })

    await coreCache.courseCreated(queryClient)

    expect(fetches).toBe(2)
  })
})

describe('courseOrgChanged', () => {
  it('resolves only once the course list has been fetched again', async () => {
    let fetches = 0
    await queryClient.fetchQuery({
      queryKey: coreKeys.courses.all(),
      queryFn: () => {
        fetches += 1
        return 'courses'
      },
    })

    await coreCache.courseOrgChanged(queryClient)

    expect(fetches).toBe(2)
  })
})

describe('courseStaffChanged', () => {
  it('invalidates this course staff and every cached user search', () => {
    seed(
      coreKeys.courses.staff(COURSE),
      coreKeys.keycloak.userSearch.all(),
      coreKeys.keycloak.userSearch.forQuery('ab'),
    )

    coreCache.courseStaffChanged(queryClient, COURSE)

    expect(isInvalidated(coreKeys.courses.staff(COURSE))).toBe(true)
    expect(isInvalidated(coreKeys.keycloak.userSearch.all())).toBe(true)
    expect(isInvalidated(coreKeys.keycloak.userSearch.forQuery('ab'))).toBe(true)
  })

  it('leaves another course staff alone', () => {
    seed(coreKeys.courses.staff(OTHER_COURSE))

    coreCache.courseStaffChanged(queryClient, COURSE)

    expect(isInvalidated(coreKeys.courses.staff(OTHER_COURSE))).toBe(false)
  })
})

describe('coursePhaseChanged', () => {
  it('invalidates the shared course phase entry', () => {
    seed(coreKeys.coursePhases.byId(PHASE))

    coreCache.coursePhaseChanged(queryClient, PHASE)

    expect(isInvalidated(coreKeys.coursePhases.byId(PHASE))).toBe(true)
  })

  it('does not reach the archive dialog copy, which caches under its own literal', () => {
    seed(coreKeys.coursePhases.byIdInArchiveDialog(PHASE))

    coreCache.coursePhaseChanged(queryClient, PHASE)

    expect(isInvalidated(coreKeys.coursePhases.byIdInArchiveDialog(PHASE))).toBe(false)
  })
})

describe('applicationsImported', () => {
  it('invalidates the score names and the participations of this phase', () => {
    seed(
      coreKeys.applications.additionalScores(PHASE),
      coreKeys.applications.participations.inPhase(PHASE),
    )

    coreCache.applicationsImported(queryClient, PHASE)

    expect(isInvalidated(coreKeys.applications.additionalScores(PHASE))).toBe(true)
    expect(isInvalidated(coreKeys.applications.participations.inPhase(PHASE))).toBe(true)
  })

  it('leaves another phase alone', () => {
    seed(coreKeys.applications.participations.inPhase(OTHER_PHASE))

    coreCache.applicationsImported(queryClient, PHASE)

    expect(isInvalidated(coreKeys.applications.participations.inPhase(OTHER_PHASE))).toBe(false)
  })
})

describe('applicationParticipantsChanged', () => {
  it('invalidates only the participations of this phase, not the score names', () => {
    seed(
      coreKeys.applications.participations.inPhase(PHASE),
      coreKeys.applications.additionalScores(PHASE),
    )

    coreCache.applicationParticipantsChanged(queryClient, PHASE)

    expect(isInvalidated(coreKeys.applications.participations.inPhase(PHASE))).toBe(true)
    expect(isInvalidated(coreKeys.applications.additionalScores(PHASE))).toBe(false)
  })
})

describe('applicationAssessmentSaved', () => {
  it('invalidates the participations of the assessed phase', () => {
    seed(coreKeys.applications.participations.inPhase(PHASE))

    coreCache.applicationAssessmentSaved(queryClient, PHASE)

    expect(isInvalidated(coreKeys.applications.participations.inPhase(PHASE))).toBe(true)
  })

  it('leaves the participations of another phase alone', () => {
    seed(coreKeys.applications.participations.inPhase(OTHER_PHASE))

    coreCache.applicationAssessmentSaved(queryClient, PHASE)

    expect(isInvalidated(coreKeys.applications.participations.inPhase(OTHER_PHASE))).toBe(false)
  })

  it('leaves the applications themselves alone', () => {
    seed(coreKeys.applications.ofParticipation(PARTICIPATION))

    coreCache.applicationAssessmentSaved(queryClient, PHASE)

    expect(isInvalidated(coreKeys.applications.ofParticipation(PARTICIPATION))).toBe(false)
  })

  // The phase id comes from `useParams`, so a route that stops providing it must not turn the
  // invalidation into a no-op
  it('falls back to every phase when the phase id is missing', () => {
    seed(
      coreKeys.applications.participations.inPhase(PHASE),
      coreKeys.applications.participations.inPhase(OTHER_PHASE),
    )

    coreCache.applicationAssessmentSaved(queryClient, undefined)

    expect(isInvalidated(coreKeys.applications.participations.inPhase(PHASE))).toBe(true)
    expect(isInvalidated(coreKeys.applications.participations.inPhase(OTHER_PHASE))).toBe(true)
  })

  it('still leaves the applications alone when the phase id is missing', () => {
    seed(coreKeys.applications.ofParticipation(PARTICIPATION))

    coreCache.applicationAssessmentSaved(queryClient, undefined)

    expect(isInvalidated(coreKeys.applications.ofParticipation(PARTICIPATION))).toBe(false)
  })
})

describe('studentUniversityDataChanged', () => {
  it('invalidates every application and every participation row', () => {
    seed(
      coreKeys.applications.ofParticipation(PARTICIPATION),
      coreKeys.applications.inPhase(PHASE),
      coreKeys.applications.participations.inPhase(OTHER_PHASE),
    )

    coreCache.studentUniversityDataChanged(queryClient, STUDENT)

    expect(isInvalidated(coreKeys.applications.ofParticipation(PARTICIPATION))).toBe(true)
    expect(isInvalidated(coreKeys.applications.inPhase(PHASE))).toBe(true)
    expect(isInvalidated(coreKeys.applications.participations.inPhase(OTHER_PHASE))).toBe(true)
  })

  it('invalidates the detail cache of the edited student only', () => {
    seed(coreKeys.students.byId(STUDENT), coreKeys.students.byId('other'))

    coreCache.studentUniversityDataChanged(queryClient, STUDENT)

    expect(isInvalidated(coreKeys.students.byId(STUDENT))).toBe(true)
    expect(isInvalidated(coreKeys.students.byId('other'))).toBe(false)
  })

  it('invalidates every cached university user search, whatever it searched for', () => {
    const search = coreKeys.applications.universityUsers.forSearch('ab', PHASE)
    const otherSearch = coreKeys.applications.universityUsers.forSearch('cd', OTHER_PHASE)
    seed(search, otherSearch)

    coreCache.studentUniversityDataChanged(queryClient, STUDENT)

    expect(isInvalidated(search)).toBe(true)
    expect(isInvalidated(otherSearch)).toBe(true)
  })

  it('leaves the application form alone, which is a separate cache', () => {
    seed(coreKeys.applications.form(PHASE))

    coreCache.studentUniversityDataChanged(queryClient, STUDENT)

    expect(isInvalidated(coreKeys.applications.form(PHASE))).toBe(false)
  })
})

describe('myApplicationSubmitted', () => {
  it('invalidates the application of this phase only', () => {
    seed(coreKeys.applications.inPhase(PHASE), coreKeys.applications.inPhase(OTHER_PHASE))

    coreCache.myApplicationSubmitted(queryClient, PHASE)

    expect(isInvalidated(coreKeys.applications.inPhase(PHASE))).toBe(true)
    expect(isInvalidated(coreKeys.applications.inPhase(OTHER_PHASE))).toBe(false)
  })
})

describe('mail campaign events', () => {
  it('invalidates the preview on an edit, since targeting may have changed', () => {
    seed(
      coreKeys.mailCampaigns.inCourse(COURSE),
      coreKeys.mailCampaigns.byId(COURSE, CAMPAIGN),
      coreKeys.mailCampaigns.recipientPreview(COURSE, CAMPAIGN),
    )

    coreCache.mailCampaignChanged(queryClient, COURSE, CAMPAIGN)

    expect(isInvalidated(coreKeys.mailCampaigns.inCourse(COURSE))).toBe(true)
    expect(isInvalidated(coreKeys.mailCampaigns.byId(COURSE, CAMPAIGN))).toBe(true)
    expect(isInvalidated(coreKeys.mailCampaigns.recipientPreview(COURSE, CAMPAIGN))).toBe(true)
  })

  it('leaves the preview alone on a send, which cannot change targeting', () => {
    seed(
      coreKeys.mailCampaigns.byId(COURSE, CAMPAIGN),
      coreKeys.mailCampaigns.recipientPreview(COURSE, CAMPAIGN),
    )

    coreCache.mailCampaignSent(queryClient, COURSE, CAMPAIGN)

    expect(isInvalidated(coreKeys.mailCampaigns.byId(COURSE, CAMPAIGN))).toBe(true)
    expect(isInvalidated(coreKeys.mailCampaigns.recipientPreview(COURSE, CAMPAIGN))).toBe(false)
  })

  it('touches only the list when a campaign is added or removed', () => {
    seed(coreKeys.mailCampaigns.inCourse(COURSE), coreKeys.mailCampaigns.byId(COURSE, CAMPAIGN))

    coreCache.mailCampaignListChanged(queryClient, COURSE)

    expect(isInvalidated(coreKeys.mailCampaigns.inCourse(COURSE))).toBe(true)
    expect(isInvalidated(coreKeys.mailCampaigns.byId(COURSE, CAMPAIGN))).toBe(false)
  })
})

describe('instructor note events', () => {
  it('invalidates the tag list without touching the notes', () => {
    seed(coreKeys.instructorNotes.tags(), coreKeys.instructorNotes.ofStudent(STUDENT))

    coreCache.noteTagsChanged(queryClient)

    expect(isInvalidated(coreKeys.instructorNotes.tags())).toBe(true)
    expect(isInvalidated(coreKeys.instructorNotes.ofStudent(STUDENT))).toBe(false)
  })

  it('invalidates the notes of one student only', () => {
    seed(coreKeys.instructorNotes.ofStudent(STUDENT), coreKeys.instructorNotes.ofStudent('other'))

    coreCache.instructorNotesChanged(queryClient, STUDENT)

    expect(isInvalidated(coreKeys.instructorNotes.ofStudent(STUDENT))).toBe(true)
    expect(isInvalidated(coreKeys.instructorNotes.ofStudent('other'))).toBe(false)
  })
})

describe('study program events', () => {
  it('invalidates the list and the student counts when a program is added, edited or removed', () => {
    seed(coreKeys.studyPrograms.all(), coreKeys.studyPrograms.studentCounts())

    coreCache.studyProgramsChanged(queryClient)

    expect(isInvalidated(coreKeys.studyPrograms.all())).toBe(true)
    expect(isInvalidated(coreKeys.studyPrograms.studentCounts())).toBe(true)
  })

  it('leaves student data alone when no student was rewritten', () => {
    seed(coreKeys.students.byId(STUDENT), coreKeys.applications.participations.inPhase(PHASE))

    coreCache.studyProgramsChanged(queryClient)

    expect(isInvalidated(coreKeys.students.byId(STUDENT))).toBe(false)
    expect(isInvalidated(coreKeys.applications.participations.inPhase(PHASE))).toBe(false)
  })

  it('invalidates every student and application row after a rename rewrote them', () => {
    seed(
      coreKeys.studyPrograms.all(),
      coreKeys.studyPrograms.studentCounts(),
      coreKeys.students.byId(STUDENT),
      coreKeys.applications.ofParticipation(PARTICIPATION),
      coreKeys.applications.participations.inPhase(PHASE),
    )

    coreCache.studyProgramRenamed(queryClient)

    expect(isInvalidated(coreKeys.studyPrograms.all())).toBe(true)
    expect(isInvalidated(coreKeys.studyPrograms.studentCounts())).toBe(true)
    expect(isInvalidated(coreKeys.students.byId(STUDENT))).toBe(true)
    expect(isInvalidated(coreKeys.applications.ofParticipation(PARTICIPATION))).toBe(true)
    expect(isInvalidated(coreKeys.applications.participations.inPhase(PHASE))).toBe(true)
  })
})

describe('org events', () => {
  it('invalidates the org list and every org on a change', () => {
    seed(
      coreKeys.orgs.all(),
      coreKeys.orgs.own(OWN_ORG_ROLES),
      coreKeys.orgs.byId(ORG),
      coreKeys.orgs.byId(OTHER_ORG),
      coreKeys.orgs.members(ORG),
    )

    coreCache.orgsChanged(queryClient)

    expect(isInvalidated(coreKeys.orgs.all())).toBe(true)
    expect(isInvalidated(coreKeys.orgs.own(OWN_ORG_ROLES))).toBe(true)
    expect(isInvalidated(coreKeys.orgs.byId(ORG))).toBe(true)
    expect(isInvalidated(coreKeys.orgs.byId(OTHER_ORG))).toBe(true)
    expect(isInvalidated(coreKeys.orgs.members(ORG))).toBe(true)
  })

  it('invalidates the org lists and drops the deleted org on a delete, so it is never refetched into a 404', () => {
    seed(
      coreKeys.orgs.all(),
      coreKeys.orgs.own(OWN_ORG_ROLES),
      coreKeys.orgs.own(OTHER_OWN_ORG_ROLES),
      coreKeys.orgs.byId(ORG),
      coreKeys.orgs.byId(OTHER_ORG),
      coreKeys.orgs.members(ORG),
      coreKeys.orgs.members(OTHER_ORG),
    )

    coreCache.orgDeleted(queryClient, ORG)

    expect(isInvalidated(coreKeys.orgs.all())).toBe(true)
    expect(isInvalidated(coreKeys.orgs.own(OWN_ORG_ROLES))).toBe(true)
    expect(isInvalidated(coreKeys.orgs.own(OTHER_OWN_ORG_ROLES))).toBe(true)
    expect(queryClient.getQueryState(coreKeys.orgs.byId(ORG))).toBeUndefined()
    expect(queryClient.getQueryState(coreKeys.orgs.members(ORG))).toBeUndefined()
    expect(isInvalidated(coreKeys.orgs.byId(OTHER_ORG))).toBe(false)
    expect(isInvalidated(coreKeys.orgs.members(OTHER_ORG))).toBe(false)
  })

  it('invalidates only the members of the changed org on a membership change', () => {
    seed(
      coreKeys.orgs.all(),
      coreKeys.orgs.own(OWN_ORG_ROLES),
      coreKeys.orgs.byId(ORG),
      coreKeys.orgs.members(ORG),
      coreKeys.orgs.members(OTHER_ORG),
    )

    coreCache.orgMembersChanged(queryClient, ORG)

    expect(isInvalidated(coreKeys.orgs.members(ORG))).toBe(true)
    expect(isInvalidated(coreKeys.orgs.members(OTHER_ORG))).toBe(false)
    expect(isInvalidated(coreKeys.orgs.byId(ORG))).toBe(false)
    expect(isInvalidated(coreKeys.orgs.own(OWN_ORG_ROLES))).toBe(false)
    expect(isInvalidated(coreKeys.orgs.all())).toBe(false)
  })

  it('keeps the deleted org while its page still observes it, so a re-render cannot refetch it', () => {
    seed(coreKeys.orgs.byId(ORG))
    const page = new QueryObserver(queryClient, {
      queryKey: coreKeys.orgs.byId(ORG),
      enabled: false,
    })
    const unmountPage = page.subscribe(() => {})

    coreCache.orgDeleted(queryClient, ORG)

    expect(queryClient.getQueryData(coreKeys.orgs.byId(ORG))).toBe('seeded')
    expect(isInvalidated(coreKeys.orgs.byId(ORG))).toBe(false)

    unmountPage()

    expect(queryClient.getQueryState(coreKeys.orgs.byId(ORG))).toBeUndefined()
  })
})

describe('privacy events', () => {
  it('keeps the admin deletion and export lists apart', () => {
    seed(coreKeys.privacy.admin.deletions(), coreKeys.privacy.admin.exports())

    coreCache.privacyDeletionsChanged(queryClient)

    expect(isInvalidated(coreKeys.privacy.admin.deletions())).toBe(true)
    expect(isInvalidated(coreKeys.privacy.admin.exports())).toBe(false)

    coreCache.privacyExportsChanged(queryClient)

    expect(isInvalidated(coreKeys.privacy.admin.exports())).toBe(true)
  })
})

// Every id-scoped event routes through the same `invalidate` helper, so this covers the class
describe('a key whose scoping id is missing', () => {
  it('is truncated at the missing segment rather than matching nothing', () => {
    seed(
      coreKeys.mailCampaigns.byId(COURSE, CAMPAIGN),
      coreKeys.mailCampaigns.byId(COURSE, 'campaign-2'),
    )

    coreCache.mailCampaignChanged(queryClient, COURSE, undefined)

    expect(isInvalidated(coreKeys.mailCampaigns.byId(COURSE, CAMPAIGN))).toBe(true)
    expect(isInvalidated(coreKeys.mailCampaigns.byId(COURSE, 'campaign-2'))).toBe(true)
  })

  it('keeps the segments before the missing one, so other ids stay untouched', () => {
    seed(
      coreKeys.mailCampaigns.byId(COURSE, CAMPAIGN),
      coreKeys.mailCampaigns.byId(OTHER_COURSE, CAMPAIGN),
    )

    coreCache.mailCampaignChanged(queryClient, COURSE, undefined)

    expect(isInvalidated(coreKeys.mailCampaigns.byId(COURSE, CAMPAIGN))).toBe(true)
    expect(isInvalidated(coreKeys.mailCampaigns.byId(OTHER_COURSE, CAMPAIGN))).toBe(false)
  })
})
