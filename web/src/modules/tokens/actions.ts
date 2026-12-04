import { confirm } from '@ui-sdk/react/alert-dialog'
import { toast } from '@ui-sdk/react/toast'
import { wentThrough } from '../../shared/query/index.ts'
import type { CreatedToken, NewToken, Token } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

// The actions of the tokens page. Each takes the page's mutation, which shows a failure itself (a toast, or
// in the form) and refreshes the page when it settles.

// addToken creates the token and hands its secret to show, the one time it is there. The mutation is
// reset at once, so the answer holding the secret is not kept with it. A failure is thrown on, for the
// form to show it.
export async function addToken(
  input: NewToken,
  mutation: { mutateAsync: (input: NewToken) => Promise<CreatedToken>; reset: () => void },
  show: (name: string, secret: string) => void,
): Promise<void> {
  const created = await mutation.mutateAsync(input)
  show(created.name, created.token)
  mutation.reset()
}

// removeToken asks first, then deletes the token and says so; true when it was deleted.
export async function removeToken(token: Pick<Token, 'id' | 'name'>, save: (id: string) => Promise<unknown>): Promise<boolean> {
  const yes = await confirm({
    title: t({ defaultMessage: 'Delete {name}?' }, { name: token.name }),
    description: t({ defaultMessage: "Programs that use this token are turned away right away. This can't be undone." }),
    confirmLabel: t({ defaultMessage: 'Delete token' }),
    cancelLabel: t({ defaultMessage: 'Cancel' }),
  })
  if (!yes) return false
  if (!(await wentThrough(save(token.id)))) return false
  toast.success(t({ defaultMessage: '{name} was deleted.' }, { name: token.name }))
  return true
}

// disconnect asks first, then turns the program away and says so; true when it was disconnected.
export async function disconnect(program: { id: string; name: string }, save: (id: string) => Promise<unknown>): Promise<boolean> {
  const yes = await confirm({
    title: t({ defaultMessage: 'Disconnect {name}?' }, { name: program.name }),
    description: t({ defaultMessage: 'The program is turned away right away. To use it again, connect it again from the program.' }),
    confirmLabel: t({ defaultMessage: 'Disconnect' }),
    cancelLabel: t({ defaultMessage: 'Cancel' }),
  })
  if (!yes) return false
  if (!(await wentThrough(save(program.id)))) return false
  toast.success(t({ defaultMessage: '{name} was disconnected.' }, { name: program.name }))
  return true
}
