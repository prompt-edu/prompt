import { describe, expect, it } from 'vitest'

import {
  citationTargets,
  editDistance,
  errorBodyMessage,
  parseSuggestions,
  readChatStream,
} from './utils'

const event = (content: string) =>
  `data: ${JSON.stringify({ choices: [{ delta: { content } }] })}\n\n`

describe('readChatStream', () => {
  it('joins the content of complete events and notices the end', () => {
    const raw = `${event('- Keep the backlog t')}${event('idy [F1]')}data: [DONE]\n\n`

    expect(readChatStream(raw)).toEqual({ content: '- Keep the backlog tidy [F1]', done: true })
  })

  it('leaves an event that is still arriving for later', () => {
    const raw = `${event('- First')}data: {"choices":[{"delta":{"content":" sec`

    expect(readChatStream(raw)).toEqual({ content: '- First', done: false })
  })

  it('skips the usage chunk, empty deltas and malformed events', () => {
    const raw = `${event('')}data: {"choices":[],"usage":{"total_tokens":3}}\n\ndata: {oops\n\n${event('ok')}`

    expect(readChatStream(raw).content).toBe('ok')
  })
})

describe('parseSuggestions', () => {
  it('splits bullets and takes the citations out of the text', () => {
    const markdown = [
      'Here are the suggestions:',
      '- Keep the backlog tidy for the team [F1]',
      '* Attend every standup [F2][F5] and share updates [F2]',
      '1. Ask for reviews earlier [F3]',
      '- [F4]',
    ].join('\n')

    expect(parseSuggestions(markdown)).toEqual([
      { text: 'Keep the backlog tidy for the team', citations: ['F1'] },
      { text: 'Attend every standup and share updates', citations: ['F2', 'F5'] },
      { text: 'Ask for reviews earlier', citations: ['F3'] },
    ])
  })

  // Qwen tends to end a bullet with the citation and then a period.
  it('leaves no space before punctuation after a citation', () => {
    expect(parseSuggestions('*   Delegate tasks more effectively [F2].')).toEqual([
      { text: 'Delegate tasks more effectively.', citations: ['F2'] },
    ])
  })

  it('returns nothing for text without bullets', () => {
    expect(parseSuggestions('The model is still thinking')).toEqual([])
  })
})

describe('citationTargets', () => {
  it('maps the labels to the item ids in order', () => {
    expect(citationTargets('id-1, id-2,id-3')).toEqual({ F1: 'id-1', F2: 'id-2', F3: 'id-3' })
  })

  it('is empty without the header', () => {
    expect(citationTargets(undefined)).toEqual({})
  })
})

describe('editDistance', () => {
  it('counts insertions, deletions and substitutions', () => {
    expect(editDistance('kitten', 'sitting')).toBe(3)
    expect(editDistance('same', 'same')).toBe(0)
    expect(editDistance('', 'abc')).toBe(3)
    expect(editDistance('abc', '')).toBe(3)
  })
})

describe('errorBodyMessage', () => {
  it('reads the server error string', () => {
    expect(errorBodyMessage('{"error":"The assessment is not complete"}')).toBe(
      'The assessment is not complete',
    )
  })

  it('reads the message of an OpenAI-style error object', () => {
    expect(errorBodyMessage('{"error":{"message":"Rate limit reached","type":"rate_limit"}}')).toBe(
      'Rate limit reached',
    )
  })

  it('returns nothing for bodies without a readable message', () => {
    expect(errorBodyMessage('Bad Gateway')).toBeUndefined()
    expect(errorBodyMessage('{"error":{"code":500}}')).toBeUndefined()
    expect(errorBodyMessage('{"error":""}')).toBeUndefined()
    expect(errorBodyMessage('null')).toBeUndefined()
  })
})
