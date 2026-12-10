import { describe, expect, it } from 'vitest'
import { createMailContentMapper } from './mailContent'

describe('createMailContentMapper', () => {
  it('maps the rewritten load output, and the same HTML later, back to the saved template', () => {
    const map = createMailContentMapper('<p>Hi</p>')
    expect(map('<p class="text-node">Hi</p>')).toBe('<p>Hi</p>')
    expect(map('<p class="text-node">Hi you</p>')).toBe('<p class="text-node">Hi you</p>')
    expect(map('<p class="text-node">Hi</p>')).toBe('<p>Hi</p>')
  })

  it('keeps the first edit of an empty template', () => {
    const map = createMailContentMapper('')
    expect(map('<p class="text-node">Hi</p>')).toBe('<p class="text-node">Hi</p>')
  })
})
