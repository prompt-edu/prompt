import { request } from '@playwright/test'
import { test, expect } from '../../src/fixtures/api'
import { CERTIFICATE_FIXTURE_PHASES, FULL_COURSE_STUDENT2 } from '../../src/data/constants'
import {
  E2E_TEMPLATE,
  certificatePrivacyDeletionUrl,
  certificateUrl,
  putTemplate,
  resetCertificatePhase,
  setReleaseDate,
} from '../certificate/helpers'

// The certificate CPM implements GDPR data deletion: when the core server
// approves a deletion, it POSTs the subject's identifiers to this admin-only
// endpoint and the CPM wipes the subject's certificate_download rows. This spec
// checks the endpoint's guarding and then proves the deletion actually happens,
// observed through the student-visible certificate status.
//
// Selma (student2) is the only participant in this dedicated phase, and deletion
// keys on student_id across all phases, so this never races the Stan journeys.
const PHASE_ID = CERTIFICATE_FIXTURE_PHASES.privacyDeletion

// The payload core sends. The handler scopes deletion by studentID; the other
// fields mirror the real SubjectIdentifiers shape.
const deletionBody = {
  subjectIdentifiers: {
    studentID: FULL_COURSE_STUDENT2.id,
    courseParticipationIDs: [FULL_COURSE_STUDENT2.courseParticipationId],
  },
}

test.describe('certificate privacy: data deletion', () => {
  test.beforeAll(async () => {
    // A configured, already-released certificate so Selma can self-download.
    await putTemplate(PHASE_ID, E2E_TEMPLATE)
    await setReleaseDate(PHASE_ID, new Date(Date.now() - 60_000).toISOString())
  })

  test.afterAll(async () => {
    await resetCertificatePhase(PHASE_ID)
  })

  test('rejects unauthenticated deletion requests', async () => {
    const anon = await request.newContext()
    try {
      const res = await anon.post(certificatePrivacyDeletionUrl(), { data: deletionBody })
      expect(res.status()).toBe(401)
    } finally {
      await anon.dispose()
    }
  })

  test('rejects a student on the deletion endpoint', async ({ apiAs }) => {
    // Deletion is fanned out by core with an admin token; students may not call it.
    const api = await apiAs('student')
    const res = await api.post(certificatePrivacyDeletionUrl(), { data: deletionBody })
    expect(res.status()).toBe(401)
  })

  test('rejects an admin sending a malformed body', async ({ apiAs }) => {
    const api = await apiAs('admin')
    const res = await api.post(certificatePrivacyDeletionUrl(), {
      data: { subjectIdentifiers: 'not-an-object' },
    })
    expect(res.status()).toBe(400)
  })

  test('admin deletion removes the student download record', async ({ apiAs }) => {
    const student = await apiAs('student2')

    // Selma downloads her certificate, which records the download.
    const download = await student.get(certificateUrl(PHASE_ID, 'certificate/download'))
    expect(download.ok()).toBeTruthy()

    // Her status now reflects the recorded download.
    const before = await student.get(certificateUrl(PHASE_ID, 'certificate/status'))
    expect((await before.json()).hasDownloaded).toBe(true)

    // Core approves a deletion and fans it out to the CPM with an admin token.
    const admin = await apiAs('admin')
    const deletion = await admin.post(certificatePrivacyDeletionUrl(), { data: deletionBody })
    expect(deletion.status()).toBe(200)

    // The download record is gone.
    const after = await student.get(certificateUrl(PHASE_ID, 'certificate/status'))
    expect((await after.json()).hasDownloaded).toBe(false)
  })
})
