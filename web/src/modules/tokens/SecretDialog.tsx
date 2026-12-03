import { Button } from '@ui-sdk/react/button'
import { Dialog, DialogBackdrop, DialogClose, DialogContent, DialogDescription, DialogTitle } from '@ui-sdk/react/dialog'
import { Field, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { toast } from '@ui-sdk/react/toast'
import { guideHref } from '../../shared/routing/index.ts'
import { copyText } from '../../shared/ui/index.ts'
import { aiAddress } from './rules.ts'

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
      toast.success('Token copied.')
    } catch {
      toast.error("Couldn't copy. Select the token and copy it yourself.")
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
          <DialogTitle>Your new token</DialogTitle>
          <DialogDescription>
            Copy the token for "{name}" now and keep it somewhere safe. It will not be shown again. If you lose it,
            delete the token and add a new one.
          </DialogDescription>
        </div>
        <div className="form">
          <Field name="secret">
            <FieldLabel>Access token</FieldLabel>
            <Input readOnly value={secret ?? ''} spellCheck={false} autoComplete="off" onFocus={(event) => event.currentTarget.select()} />
          </Field>
          <div className="token-uses">
            <h3>Where to use it</h3>
            <ul>
              <li>
                <strong>AI assistants:</strong> add this server with this address and the token:{' '}
                <code className="token-address">{address}</code>{' '}
                <Button onClick={() => copyText(address)}>
                  Copy<span className="visually-hidden"> address for AI assistants</span>
                </Button>
              </li>
              <li>
                <strong>Your own scripts:</strong> send it with each request, see{' '}
                <a href={SCRIPTS_GUIDE} target="_blank" rel="noreferrer noopener">
                  the guide<span className="visually-hidden"> (opens in a new tab)</span>
                </a>
                .
              </li>
            </ul>
          </div>
          <div className="form-actions">
            <Button onClick={copy}>Copy token</Button>
            <DialogClose data-variant="solid">I've saved it</DialogClose>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
