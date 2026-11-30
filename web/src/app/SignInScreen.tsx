import { Button } from '@ui-sdk/react/button'
import { Field, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { useState, type FormEvent } from 'react'
import { usePageTitle } from '../shared/hooks/index.ts'
import { useMutation } from '../shared/query/index.ts'
import { signIn, signInErrorMessage } from '../shared/session/index.ts'
import { PasswordField } from '../shared/ui/index.ts'
import { Brand } from './Brand.tsx'

export function SignInScreen({ notice }: { notice: string | null }) {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [missing, setMissing] = useState<'email' | 'password' | null>(null)
  const [busy, setBusy] = useState(false)
  const signInWithPassword = useMutation({
    mutationFn: (input: { email: string; password: string }) => signIn(input.email, input.password),
  })
  usePageTitle('Sign in')

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const trimmed = email.trim()
    if (!trimmed || !password) {
      setMissing(!trimmed ? 'email' : 'password')
      setError(!trimmed ? 'Enter your e-mail address.' : 'Enter your password.')
      return
    }
    setMissing(null)
    setError(null)
    setBusy(true)
    try {
      await signInWithPassword.mutateAsync({ email: trimmed, password })
    } catch (caught) {
      setError(signInErrorMessage(caught))
      setBusy(false)
    }
  }

  return (
    <div className="gate">
      <form className="gate-card" onSubmit={submit} noValidate>
        <div className="gate-head">
          <Brand />
          <h1>Sign in</h1>
          <p className="muted">Manage the domains, mailboxes and settings of this mail server.</p>
        </div>
        {notice ? (
          <p className="notice" role="status">
            {notice}
          </p>
        ) : null}
        <div className="form">
          <Field name="email" invalid={missing === 'email' ? true : undefined}>
            <FieldLabel>E-mail address</FieldLabel>
            <Input
              type="email"
              value={email}
              autoComplete="username"
              autoCapitalize="none"
              spellCheck={false}
              autoFocus
              onValueChange={(value) => {
                setEmail(value)
                setError(null)
              }}
            />
            {missing === 'email' && error ? <FieldError match>{error}</FieldError> : null}
          </Field>
          <PasswordField
            name="password"
            label="Password"
            autoComplete="current-password"
            value={password}
            error={missing === 'password' && error ? error : undefined}
            onValueChange={(value) => {
              setPassword(value)
              setError(null)
            }}
          />
          {error && missing === null ? (
            <p className="form-error" role="alert">
              {error}
            </p>
          ) : null}
          <Button type="submit" data-variant="solid" disabled={busy}>
            {busy ? 'Signing in…' : 'Sign in'}
          </Button>
        </div>
        <p className="gate-foot muted">
          Forgot your password? Someone with access to the server can set a new one with{' '}
          <code>ownmail admin reset-password</code>.
        </p>
        <p className="gate-foot muted">
          Looking for your own mailbox? <a href="/">Sign in to your mailbox</a>
        </p>
      </form>
    </div>
  )
}
