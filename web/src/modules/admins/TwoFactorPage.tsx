import { errorMessage } from '../../shared/api/index.ts'
import { AREA } from '../../shared/areas/index.ts'
import { usePageTitle } from '../../shared/hooks/index.ts'
import {
  codeErrorMessage,
  disableTwoFactor,
  enableTwoFactor,
  newBackupCodes,
  startTwoFactor,
  twoFactorKey,
  twoFactorStatus,
  useSession,
} from '../../shared/session/index.ts'
import { TwoFactorSettings, type TwoFactorApi } from '../../shared/twofactor/index.ts'
import { ArrowLeftIcon, PageHeader } from '../../shared/ui/index.ts'
import { ADMINS_HREF } from './twoFactor.ts'
import { t } from '../../shared/i18n/index.ts'

const title = () => t({ defaultMessage: 'Two-factor sign-in' })

const api: TwoFactorApi = {
  queryKey: twoFactorKey,
  status: twoFactorStatus,
  start: startTwoFactor,
  enable: enableTwoFactor,
  disable: disableTwoFactor,
  newBackupCodes,
  errorMessage,
  codeErrorMessage,
}

// #/admins/two-factor: the signed-in admin turns two-factor sign-in on or off and makes new backup codes.
export function TwoFactorPage() {
  // An administrator of some domains has no list of administrators to go back to.
  const { admin } = useSession()
  usePageTitle(title())
  return (
    <>
      <PageHeader
        back={
          admin.all_domains ? (
            <a className="inline-link" href={ADMINS_HREF}>
              <ArrowLeftIcon />
              {AREA.admins}
            </a>
          ) : undefined
        }
        title={title()}
        description={t({ defaultMessage: "After your password, OwnMail also asks for a code from an app on your phone. Someone who learns your password still can't sign in." })}
      />
      <TwoFactorSettings api={api} />
    </>
  )
}
