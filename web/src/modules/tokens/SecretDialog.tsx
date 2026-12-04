import { Button } from '@ui-sdk/react/button'
import { Dialog, DialogBackdrop, DialogClose, DialogContent, DialogDescription, DialogTitle } from '@ui-sdk/react/dialog'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { toast } from '@ui-sdk/react/toast'
import { guideHref } from '../../shared/routing/index.ts'
import { copyText } from '../../shared/ui/index.ts'
import { aiAddress } from './rules.ts'
import { FormattedMessage, t } from '../../shared/i18n/index.ts'

const SCRIPTS_GUIDE = guideHref('MCP')

type SecretDialogProps = {
  name: string
  secret: string | null
  onClose: () => void
}

export function SecretDialog({ name, secret, onClose }: SecretDialogProps) {
  const address = aiAddress(window.location.origin)
  async function copy() {
    if (!secret) return
    try {
      await navigator.clipboard.writeText(secret)
      toast.success(t({ defaultMessage: 'Token copied.' }))
    } catch {
      toast.error(t({ defaultMessage: "Couldn't copy. Select the token and copy it yourself." }))
    }
  }

  return (
    <Dialog
      open={secret !== null}
      onOpenChange={(next, details) => {
        if (next) return
        if (details.reason === 'outside-press') {
          details.cancel()
          return
        }
        onClose()
      }}
    >
      <DialogBackdrop />
      <DialogContent>
        <div className="dialog-head">
          <DialogTitle>{t({ defaultMessage: 'Your new token' })}</DialogTitle>
          <DialogDescription>
            {t(
              { defaultMessage: 'Copy the token for “{name}” now and keep it somewhere safe. It will not be shown again. If you lose it, delete the token and add a new one.' },
              { name },
            )}
          </DialogDescription>
        </div>
        <div className="form">
          <Field name="secret">
            <FieldLabel>{t({ defaultMessage: 'Access token' })}</FieldLabel>
            <Input readOnly value={secret ?? ''} spellCheck={false} autoComplete="off" onFocus={(event) => event.currentTarget.select()} />
          </Field>
          <div className="token-uses">
            <h3>{t({ defaultMessage: 'Where to use it' })}</h3>
            <ul>
              <li>
                <FormattedMessage
                  defaultMessage="<b>AI assistants:</b> add this server with this address and the token: <code>{address}</code>"
                  values={{ address, b: (c) => <strong>{c}</strong>, code: (c) => <code className="token-address">{c}</code> }}
                />{' '}
                <Button onClick={() => copyText(address)}>
                  {t({ defaultMessage: 'Copy' })}<span className="visually-hidden"> {t({ defaultMessage: 'address for AI assistants' })}</span>
                </Button>
              </li>
              <li>
                <FormattedMessage
                  defaultMessage="<b>Your own scripts:</b> send it with each request, see <a>the guide<hidden> (opens in a new tab)</hidden></a>."
                  values={{
                    b: (c) => <strong>{c}</strong>,
                    a: (c) => (
                      <a href={SCRIPTS_GUIDE} target="_blank" rel="noreferrer noopener">
                        {c}
                      </a>
                    ),
                    hidden: (c) => <span className="visually-hidden">{c}</span>,
                  }}
                />
              </li>
            </ul>
          </div>
          <div className="form-actions">
            <Button onClick={copy}>{t({ defaultMessage: 'Copy token' })}</Button>
            <DialogClose data-variant="solid">{t({ defaultMessage: "I've saved it" })}</DialogClose>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
