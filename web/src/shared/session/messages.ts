import { ApiError, errorMessage } from '../api/index.ts'
import { t } from '../i18n/index.ts'

export function signInErrorMessage(error: unknown): string {
  if (error instanceof ApiError && error.status === 401) {
    return t({ defaultMessage: "That e-mail address and password don't match. Check them and try again." })
  }
  return errorMessage(error)
}

// Messages for the code asked for after the password, and for the changes that need one.
export function codeErrorMessage(error: unknown): string {
  if (error instanceof ApiError && error.code === 'invalid_code') {
    return t({ defaultMessage: "That code didn't work. Codes from the app change every 30 seconds and each one works once; backup codes work once too." })
  }
  if (error instanceof ApiError && error.code === 'sign_in_expired') {
    return t({ defaultMessage: 'This took too long. Sign in again with your password.' })
  }
  return errorMessage(error)
}
