// Pure helpers for the AI action item suggestions: reading the OpenAI chat completion stream,
// splitting the answer into suggestions and measuring how far an applied text is from one.

interface StreamChunk {
  choices?: { delta?: { content?: string | null } }[]
}

export interface StreamProgress {
  content: string
  done: boolean
}

// Reads the complete events of a server-sent event stream received so far. An event still being
// received at the end is left for the next call, which gets the whole text again.
export const readChatStream = (raw: string): StreamProgress => {
  let content = ''
  let done = false
  const completeEvents = raw.split('\n\n').slice(0, -1)
  for (const event of completeEvents) {
    for (const line of event.split('\n')) {
      if (!line.startsWith('data:')) continue
      const data = line.slice('data:'.length).trim()
      if (data === '[DONE]') {
        done = true
        continue
      }
      try {
        const chunk = JSON.parse(data) as StreamChunk
        content += chunk.choices?.[0]?.delta?.content ?? ''
      } catch {
        // A malformed event carries no text the reviewer could use.
      }
    }
  }
  return { content, done }
}

export interface Suggestion {
  text: string
  // The feedback item labels the suggestion is based on, for example ["F2", "F5"].
  citations: string[]
}

const CITATION = /\[(F\d+)\]/g
const BULLET = /^\s*(?:[-*•]|\d+[.)])\s+/

// Splits the model's markdown bullet list into suggestions. The citations are taken out of the
// text, so the reviewer adds a clean action item.
export const parseSuggestions = (markdown: string): Suggestion[] =>
  markdown
    .split('\n')
    .filter((line) => BULLET.test(line))
    .map((line) => {
      const withoutBullet = line.replace(BULLET, '')
      const citations = [...withoutBullet.matchAll(CITATION)].map((match) => match[1])
      // The space before a citation goes with it: "needed [F1]." becomes "needed.".
      const text = withoutBullet
        .replace(/\s*\[F\d+\]/g, '')
        .replace(/\s+/g, ' ')
        .trim()
      return { text, citations: [...new Set(citations)] }
    })
    .filter((suggestion) => suggestion.text !== '')

// Maps the labels [F1] to [Fn] to the feedback item ids the server sent in the same order.
export const citationTargets = (itemIdsHeader: string | undefined): Record<string, string> =>
  Object.fromEntries(
    (itemIdsHeader ?? '')
      .split(',')
      .map((id) => id.trim())
      .filter((id) => id !== '')
      .map((id, index) => [`F${index + 1}`, id]),
  )

// Levenshtein distance in characters, reported with an "edited" event.
export const editDistance = (a: string, b: string): number => {
  const previous = Array.from({ length: b.length + 1 }, (_, i) => i)
  for (let i = 1; i <= a.length; i++) {
    let diagonal = previous[0]
    previous[0] = i
    for (let j = 1; j <= b.length; j++) {
      const above = previous[j]
      previous[j] = Math.min(
        previous[j] + 1,
        previous[j - 1] + 1,
        diagonal + (a[i - 1] === b[j - 1] ? 0 : 1),
      )
      diagonal = above
    }
  }
  return previous[b.length]
}

interface ErrorBody {
  error?: string | { message?: string }
}

// Reads the message of a refusal: the server's own {"error": "..."} or an OpenAI-style
// {"error": {"message": "..."}} passed through from the model gateway.
export const errorBodyMessage = (raw: string): string | undefined => {
  try {
    const body = JSON.parse(raw) as ErrorBody | null
    const error = body?.error
    if (typeof error === 'string') return error || undefined
    if (typeof error?.message === 'string') return error.message || undefined
  } catch {
    // Not JSON: the caller shows its generic message.
  }
  return undefined
}
