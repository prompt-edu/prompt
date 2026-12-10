import { apiContextFor, expect, test } from '../../src/fixtures/api'
import { ASSESSMENT_FIXTURE_PHASES } from '../../src/data/constants'
import { AIMOCK_URL, ASSESSMENT_API, BASE_URL } from '../../src/env'
import { aiUrl } from './helpers'

const PHASE = ASSESSMENT_FIXTURE_PHASES.aiSuggestions
// Seeded in seed/assessment.sql: Stan's assessment is complete, Selma's is not.
const STAN = 'a0000001-0000-0000-0000-000000000001'
const SELMA = 'ca000008-0000-4000-8000-000000000008'
const SELF_ITEM = '6a00001c-0000-0000-0000-000000000002'
const PEER_ITEM = '6a00001c-0000-0000-0000-000000000001'
// Matches the fixture in e2e/fixtures/aimock/chat-completions.json.
const INSTRUCTION = 'Condense the feedback below into action item suggestions.'
const PHASE_KEY = 'logos-e2e-suggestions-key'

interface StreamChunk {
  choices: { delta?: { content?: string } }[]
}

// Joins the content deltas of an OpenAI chat completion stream.
const streamedText = (stream: string) =>
  stream
    .split('\n')
    .filter((line) => line.startsWith('data: {'))
    .map((line) => JSON.parse(line.slice('data: '.length)) as StreamChunk)
    .map((chunk) => chunk.choices[0]?.delta?.content ?? '')
    .join('')

const assessmentUrl = (path: string) =>
  `${BASE_URL}${ASSESSMENT_API}/course_phase/${PHASE}/${path}`
const suggestionUrl = (participationId: string) =>
  assessmentUrl(`ai/action-item-suggestions/course-participation/${participationId}`)

test.describe('AI action item suggestions', () => {
  test.beforeAll(async () => {
    const admin = await apiContextFor('admin')
    try {
      const res = await admin.put(assessmentUrl('ai/provider-key'), { data: { key: PHASE_KEY } })
      expect(res.status()).toBe(200)
    } finally {
      await admin.dispose()
    }
  })

  test.afterAll(async () => {
    const admin = await apiContextFor('admin')
    try {
      expect((await admin.delete(assessmentUrl('ai/provider-key'))).status()).toBe(204)
    } finally {
      await admin.dispose()
    }
  })

  test('the config reports AI as available', async ({ apiAs }) => {
    const lecturer = await apiAs('course-lecturer')
    const config = await (await lecturer.get(assessmentUrl('config'))).json()

    expect(config).toMatchObject({
      aiEnabled: true,
      aiProviderKeyConfigured: true,
      aiAvailable: true,
    })
  })

  test('streams suggestions that cite the feedback items and records the call', async ({
    apiAs,
  }) => {
    const lecturer = await apiAs('course-lecturer')

    const res = await lecturer.post(suggestionUrl(STAN))

    expect(res.status()).toBe(200)
    expect(res.headers()['content-type']).toContain('text/event-stream')
    expect(res.headers()['x-assessment-feedback-item-ids']).toBe(`${SELF_ITEM},${PEER_ITEM}`)
    const callId = res.headers()['x-prompt-ai-call-id']
    expect(callId).toBeTruthy()
    const stream = await res.text()
    expect(stream).toContain('data: [DONE]')
    expect(streamedText(stream)).toBe(
      '- Keep the backlog tidy for the team, as you did this semester [F1]\n' +
        '- Attend every standup and share your own updates [F2]',
    )

    const shown = await lecturer.post(assessmentUrl(`ai/calls/${callId}/events`), {
      data: { type: 'shown' },
    })
    expect(shown.status()).toBe(201)

    const admin = await apiAs('admin')
    const call = await (await admin.get(aiUrl(PHASE, `calls/${callId}`))).json()
    expect(call).toMatchObject({
      outcome: 'success',
      feature: 'assessment.action_item_suggestions',
      template: 'action_item_suggestions',
      templateVersion: '1',
      callerService: 'assessment',
    })
    expect(call.subjects).toEqual([STAN])
    expect((call.events as { type: string }[]).map((event) => event.type)).toContain('shown')
  })

  test('never sends a name or login to the model', async ({ apiAs }) => {
    const lecturer = await apiAs('course-lecturer')
    expect((await lecturer.post(suggestionUrl(STAN))).status()).toBe(200)

    const journal = (await (await lecturer.get(`${AIMOCK_URL}/__aimock/journal`)).json()) as {
      body: unknown
    }[]
    const prompts = journal
      .map((entry) => JSON.stringify(entry.body))
      .filter((body) => body.includes(INSTRUCTION))
    expect(prompts.length).toBeGreaterThan(0)
    for (const prompt of prompts) {
      for (const identifier of ['Stan', 'Selma', 'no42tum', 'pgdp_enjoyer']) {
        expect(prompt).not.toContain(identifier)
      }
      expect(prompt).toContain('[the student] often skipped the standup')
      expect(prompt).toContain('[another person] had to repeat the updates')
    }
  })

  test('waits for the assessment to be complete', async ({ apiAs }) => {
    const lecturer = await apiAs('course-lecturer')

    const res = await lecturer.post(suggestionUrl(SELMA))

    expect(res.status()).toBe(409)
    expect(await res.text()).toContain('once the assessment is complete')
  })

  // Tutors cannot get a complete redaction directory yet (#2510): the config hides the action and
  // the route refuses them before anything reaches the AI server.
  test('is not offered to tutors yet', async ({ apiAs }) => {
    const editor = await apiAs('course-editor')

    const config = await (await editor.get(assessmentUrl('config'))).json()
    expect(config).toMatchObject({ aiProviderKeyConfigured: true, aiAvailable: false })

    const res = await editor.post(suggestionUrl(STAN))
    expect(res.status()).toBe(403)
    expect(await res.json()).toEqual({
      error: 'action item suggestions are not available to tutors yet',
    })
  })

  test('is not offered to students', async ({ apiAs }) => {
    const student = await apiAs('student')

    expect((await student.post(suggestionUrl(STAN))).status()).toBe(403)
    expect((await student.get(assessmentUrl('ai/provider-key'))).status()).toBe(403)
  })
})
