import { describe, expect, it } from 'vitest'
import { backupCodesLeft, groupSecret, qrPath } from './twoFactor.ts'

describe('two-factor sign-in', () => {
  it('groups the key in fours', () => {
    expect(groupSecret('ABCDEFGHIJ')).toBe('ABCD EFGH IJ')
    expect(groupSecret('')).toBe('')
  })

  it('draws runs of dark squares as rectangles', () => {
    expect(qrPath(['0110', '1001'])).toBe('M1 0h2v1h-2zM0 1h1v1h-1zM3 1h1v1h-1z')
  })

  it('counts the backup codes left', () => {
    expect(backupCodesLeft(1)).toBe('You have 1 backup code left.')
    expect(backupCodesLeft(7)).toBe('You have 7 backup codes left.')
    expect(backupCodesLeft(0)).toMatch(/make new ones/)
  })
})
