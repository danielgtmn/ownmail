import { parse, TYPE, type MessageFormatElement } from '@formatjs/icu-messageformat-parser'
import type { MessageDescriptor } from 'react-intl'
import { afterEach, describe, expect, it } from 'vitest'
import de from '../i18n/lang/de.json'
import { setCurrentIntl, toMessages, type Catalog } from '../i18n/messages.ts'
import accountTexts from './account.json'
import apiTexts from './api.json'
import { ACCOUNT_ERRORS, API_ERRORS, paramsOf, serverText } from './index.ts'

function args(message: string): string[] {
  const out = new Set<string>()
  const walk = (els: MessageFormatElement[]) => {
    for (const el of els) {
      if (el.type === TYPE.literal || el.type === TYPE.pound) continue
      out.add(el.value)
      if (el.type === TYPE.plural || el.type === TYPE.select) for (const o of Object.values(el.options)) walk(o.value)
    }
  }
  walk(parse(message, { ignoreTag: true }))
  return [...out].sort()
}

// The lists the Go tests write (TestServerTexts) hold every code the server sends, with its English text.
describe.each([
  ['the administration API', apiTexts as Record<string, string>, API_ERRORS],
  ["the mailbox area's API", accountTexts as Record<string, string>, ACCOUNT_ERRORS],
])('the error codes of %s', (_, texts, messages: Record<string, MessageDescriptor>) => {
  it('are all worded, and only those', () => {
    expect(Object.keys(messages).sort()).toEqual(Object.keys(texts).sort())
  })

  it('keep the values of the server text', () => {
    const wrong = Object.entries(texts).filter(
      ([code, text]) => code in messages && JSON.stringify(args(String(messages[code].defaultMessage))) !== JSON.stringify(args(text)),
    )
    expect(wrong).toEqual([])
  })
})

describe('serverText', () => {
  afterEach(() => setCurrentIntl('en', {}))

  it('words a known code in the chosen language, with its values', () => {
    setCurrentIntl('de', toMessages(de as Catalog))
    expect(serverText(API_ERRORS, 'domain_invalid', { domain: 'x y' }, 'English')).toBe(
      '„x y“ ist kein gültiger Domainname; gib einen wie example.com ein.',
    )
    expect(serverText(API_ERRORS, 'backup_target', { problem: 'full' }, 'English')).toBe('Am Sicherungsort ist kein Platz mehr frei.')
  })

  it("keeps the server's text for a code it doesn't know", () => {
    setCurrentIntl('de', toMessages(de as Catalog))
    expect(serverText(API_ERRORS, 'something_new', {}, 'Something new')).toBe('Something new')
    expect(serverText(API_ERRORS, 'backup_target', { problem: 'new_problem' }, 'A new problem')).toBe('A new problem')
    expect(serverText(API_ERRORS, '', {}, 'No code')).toBe('No code')
  })

  it('takes only string values from the answer', () => {
    expect(paramsOf({ a: 'b', c: 1, d: null })).toEqual({ a: 'b' })
    expect(paramsOf(['a'])).toEqual({})
    expect(paramsOf('x')).toEqual({})
  })
})
