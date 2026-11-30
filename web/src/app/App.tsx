import { OverlayHost } from '@ui-sdk/react/overlays'
import { useEffect, useSyncExternalStore } from 'react'
import { PendingRecoveryKey } from '../shared/backups/index.ts'
import { ErrorState, LoadingState } from '../shared/ui/index.ts'
import { getSessionState, loadSession, SessionProvider, subscribeSession } from '../shared/session/index.ts'
import { SetupScreen } from './SetupScreen.tsx'
import { Shell } from './Shell.tsx'
import { SignInScreen } from './SignInScreen.tsx'

function Screen() {
  const state = useSyncExternalStore(subscribeSession, getSessionState)

  useEffect(() => {
    void loadSession()
  }, [])

  switch (state.status) {
    case 'loading':
      return (
        <div className="gate">
          <LoadingState label="Loading…" />
        </div>
      )
    case 'unreachable':
      return (
        <div className="gate">
          <ErrorState title="Can't open OwnMail" message={state.message} onRetry={() => void loadSession()} />
        </div>
      )
    case 'setup':
      return <SetupScreen />
    case 'signedOut':
      return <SignInScreen notice={state.notice} />
    case 'signedIn':
      return (
        <SessionProvider admin={state.admin}>
          <Shell />
        </SessionProvider>
      )
  }
}

export function App() {
  return (
    <>
      <Screen />
      {/* Above the pages, so going back or being signed out can't lose a new recovery key. */}
      <PendingRecoveryKey serverName={window.location.hostname} />
      <OverlayHost />
    </>
  )
}
