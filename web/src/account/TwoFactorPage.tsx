import { Button } from '@ui-sdk/react/button'
import { useEffect } from 'react'
import { useQuery } from '../shared/query/index.ts'
import { backupCodesLeft, TwoFactorSettings, type TwoFactorApi } from '../shared/twofactor/index.ts'
import { ArrowLeftIcon, PageHeader, Section, StatusBadge } from '../shared/ui/index.ts'
import {
  accountErrorMessage,
  disableTwoFactor,
  enableTwoFactor,
  newBackupCodes,
  startTwoFactor,
  twoFactorKey,
  twoFactorStatus,
} from './api.ts'
import { leavePage, openPage, SIGN_IN_GROUP, TWO_FACTOR_PATH } from './router.ts'
import { t } from '../shared/i18n/index.ts'

const api: TwoFactorApi = {
  queryKey: twoFactorKey,
  status: twoFactorStatus,
  start: startTwoFactor,
  enable: enableTwoFactor,
  disable: disableTwoFactor,
  newBackupCodes,
  errorMessage: accountErrorMessage,
  // The mail server words wrong and late codes for people already.
  codeErrorMessage: accountErrorMessage,
}

const mailProgramsUnaffected = () =>
  t({ defaultMessage: 'Mail programs and phones are not affected: they keep signing in with your password or app passwords, without a code.' })

// "/two-factor": the person turns two-factor sign-in to their mailbox's page on or off and makes new backup codes.
export function TwoFactorPage() {
  // The page replaces the account page: keyboard and screen reader users continue from its title.
  useEffect(() => {
    const title = document.querySelector<HTMLElement>('.account-main h1')
    if (!title) return
    title.tabIndex = -1
    title.focus({ preventScroll: true })
  }, [])

  return (
    <>
      <PageHeader
        back={
          <a
            className="inline-link"
            href={`/#${SIGN_IN_GROUP}`}
            onClick={(event) => {
              event.preventDefault()
              leavePage(SIGN_IN_GROUP)
            }}
          >
            <ArrowLeftIcon />
            {t({ defaultMessage: 'Sign-in and devices' })}
          </a>
        }
        title={t({ defaultMessage: 'Two-factor sign-in' })}
        description={t({ defaultMessage: "After your password, this page also asks for a code from an app on your phone. Someone who learns your password still can't sign in here. {unaffected}" }, { unaffected: mailProgramsUnaffected() })}
      />
      <TwoFactorSettings api={api} />
    </>
  )
}

// The section on the account page: whether it is on, and the way to the page.
export function TwoFactorSection() {
  const status = useQuery({ queryKey: twoFactorKey, queryFn: twoFactorStatus })
  if (status.status === 'success' && !status.data.available) return null
  const on = status.status === 'success' && status.data.enabled
  let facts = t({ defaultMessage: 'You sign in here with your password alone.' })
  if (status.status === 'pending') facts = t({ defaultMessage: 'Loading…' })
  else if (status.status === 'error') facts = accountErrorMessage(status.error)
  else if (on) facts = backupCodesLeft(status.data.backup_codes_left)
  return (
    <Section
      title={t({ defaultMessage: 'Two-factor sign-in' })}
      description={t({ defaultMessage: 'A code from an app on your phone after your password, to sign in here. {unaffected}' }, { unaffected: mailProgramsUnaffected() })}
    >
      <div className="account-twofactor">
        <p className="account-twofactor-state">
          {status.status === 'success' ? (
            <StatusBadge tone={on ? 'positive' : 'neutral'}>{on ? t({ defaultMessage: 'On', description: 'State of a setting' }) : t({ defaultMessage: 'Off', description: 'State of a setting' })}</StatusBadge>
          ) : null}
          <span className="muted">{facts}</span>
        </p>
        <div className="record-actions">
          <Button
            render={<a href={TWO_FACTOR_PATH} />}
            onClick={(event) => {
              event.preventDefault()
              openPage(TWO_FACTOR_PATH, SIGN_IN_GROUP)
            }}
          >
            {on ? t({ defaultMessage: 'Manage two-factor sign-in' }) : t({ defaultMessage: 'Set up two-factor sign-in' })}
          </Button>
        </div>
      </div>
    </Section>
  )
}
