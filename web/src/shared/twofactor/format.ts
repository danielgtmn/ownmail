import { t } from '../i18n/index.ts'

// Splits the key for typing it into an app by hand into groups of four.
export function groupSecret(secret: string): string {
  return secret.replace(/\s+/g, '').match(/.{1,4}/g)?.join(' ') ?? ''
}

// Draws the QR code's dark squares as one path: each run of dark squares in a row becomes one rectangle.
export function qrPath(rows: string[]): string {
  const parts: string[] = []
  rows.forEach((row, y) => {
    let x = 0
    while (x < row.length) {
      if (row[x] !== '1') {
        x++
        continue
      }
      const start = x
      while (x < row.length && row[x] === '1') x++
      parts.push(`M${start} ${y}h${x - start}v1h${start - x}z`)
    }
  })
  return parts.join('')
}

// "You have 3 backup codes left."
export function backupCodesLeft(left: number): string {
  if (left === 0) return t({ defaultMessage: 'You have no backup codes left: make new ones, so you can still sign in without your phone.' })
  return t({ defaultMessage: '{count, plural, one {You have # backup code left.} other {You have # backup codes left.}}' }, { count: left })
}
