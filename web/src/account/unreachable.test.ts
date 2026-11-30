import { describe, expect, it } from 'vitest'
import { AccountError, unreachableMessage, WRONG_NAME } from './api.ts'

describe('unreachableMessage', () => {
  it('explains that the page needs the mail server’s name when the mail service doesn’t answer here', () => {
    expect(unreachableMessage(new AccountError(404, 'Not found.'))).toBe(WRONG_NAME)
  })

  it('passes other failures on', () => {
    expect(unreachableMessage(new AccountError(500, 'Something went wrong on the server.'))).toBe(
      'Something went wrong on the server.',
    )
    expect(unreachableMessage(new Error('x'))).toBe('Something went wrong. Try again.')
  })
})
