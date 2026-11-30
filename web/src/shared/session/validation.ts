export const PASSWORD_MIN = 10
export const PASSWORD_MAX = 200

export function validatePassword(value: string): string | null {
  if (!value) return 'Enter a password.'
  const length = [...value].length
  if (length < PASSWORD_MIN) return `Use at least ${PASSWORD_MIN} characters.`
  if (length > PASSWORD_MAX) return `Use at most ${PASSWORD_MAX} characters.`
  return null
}

export type PasswordPairErrors = { password?: string; repeat?: string }

export function validatePasswordPair(password: string, repeat: string): PasswordPairErrors {
  const errors: PasswordPairErrors = {}
  const passwordError = validatePassword(password)
  if (passwordError) errors.password = passwordError
  if (!repeat) errors.repeat = 'Enter the password again.'
  else if (repeat !== password) errors.repeat = "The two passwords don't match."
  return errors
}

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@.]+$/

// A plausible address; the server has the final say.
export function validateEmail(value: string): string | null {
  const email = value.trim()
  if (!email) return 'Enter an e-mail address.'
  if (!EMAIL.test(email)) return 'Enter a valid e-mail address, like name@example.com.'
  return null
}
