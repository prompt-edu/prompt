import { PRIVACY_SUBJECTS } from '../../src/data/constants'
import { expect, test } from '../../src/fixtures/auth'
import { AdminPrivacyPage } from '../../src/pages/AdminPrivacyPage'
import {
  adminDeletion,
  isDeletionTerminal,
  PRIVACY_TEST_TIMEOUT_MS,
  RoleApi,
  waitFor,
} from './helpers'

const SUBJECT = PRIVACY_SUBJECTS.retry
const RETRY_PATH = `/api/privacy/admin/data-deletions/${SUBJECT.deletionRequestID}/retry`

async function studentExists(admin: RoleApi): Promise<boolean> {
  const res = await admin.get('/api/students/')
  if (!res.ok()) throw new Error(`GET /api/students/ failed: ${res.status()}`)
  const students = (await res.json()) as { id: string }[]
  return students.some((student) => student.id === SUBJECT.id)
}

// The seed holds a failed admin-initiated deletion whose core part failed while the
// Interview part succeeded. A retry reruns only the failed part, addressed with the
// subject identifiers stored on the request, so the student goes and the request
// succeeds. State-aware like the other deletion journeys: a retry of this test after
// the destructive step asserts the end state instead.
test.describe('privacy: an admin retries a failed deletion', () => {
  test.use({ role: 'admin' })

  const admin = new RoleApi('admin')

  test.afterAll(async () => {
    await admin.dispose()
  })

  test('only the failed part runs again and the request succeeds', async ({ page }) => {
    test.setTimeout(PRIVACY_TEST_TIMEOUT_MS)

    const before = await adminDeletion(admin, SUBJECT.deletionRequestID)
    if (before.status === 'failed') {
      expect(await studentExists(admin), 'the failed core part left the student').toBe(true)

      const adminConsole = new AdminPrivacyPage(page)
      await adminConsole.goto()
      await adminConsole.expectLoaded()
      await adminConsole.openDeletionTab()

      const failedRow = adminConsole.rowFor(SUBJECT.name, 'Failed')
      await expect(failedRow).toHaveCount(1, { timeout: 15_000 })
      await adminConsole.runRowAction(failedRow, 'Retry')

      // The row leaves "Failed" once the retry is accepted, and loses the name once
      // the student is gone, so either way it stops matching.
      await expect(failedRow).toHaveCount(0, { timeout: 15_000 })
    }

    const finished = await waitFor({
      describe: 'the retried deletion',
      poll: () => adminDeletion(admin, SUBJECT.deletionRequestID),
      done: (value) => isDeletionTerminal(value.status),
      failed: (value) => value.status === 'failed',
    })
    expect(finished.status).toBe('succeeded')
    expect(finished.subrequests).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ source_name: 'Core', status: 'succeeded' }),
        expect.objectContaining({ source_name: 'Interview', status: 'succeeded' }),
      ]),
    )
    expect(await studentExists(admin), 'the retried core part must delete the student').toBe(false)

    const again = await admin.post(RETRY_PATH)
    expect(again.status(), 'a succeeded request cannot be retried').toBe(409)
  })
})
