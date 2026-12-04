import '@ui-sdk/core/web.css'
import { OverlayHost } from '@ui-sdk/react/overlays'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import '../app/global.css'
import { PageFrame } from '../app/ModulePage.tsx'
import { I18nProvider } from '../shared/i18n/index.ts'
import { QueryClientProvider, queryClient } from '../shared/query/index.ts'
import { AccountScreen } from './AccountScreen.tsx'

// The area for mailbox users at "/": they sign in with their address and password and manage their own mailbox.
// It talks only to the mail service's own API (/account/api/), never to the administration's.
// Going back from a page of its own, the account page brings back the place itself (router.ts).
if ('scrollRestoration' in window.history) window.history.scrollRestoration = 'manual'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <I18nProvider>
        <PageFrame frame="gate">
          <AccountScreen host={window.location.hostname} />
        </PageFrame>
        <OverlayHost />
      </I18nProvider>
    </QueryClientProvider>
  </StrictMode>,
)
