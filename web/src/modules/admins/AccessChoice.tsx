import { Checkbox, CheckboxIndicator } from '@ui-sdk/react/checkbox'
import { Field, FieldDescription, FieldLabel } from '@ui-sdk/react/field'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { errorMessage } from '../../shared/api/index.ts'
import { useQuery } from '../../shared/query/index.ts'
import { ErrorState, LoadingState } from '../../shared/ui/index.ts'
import { toggleDomain } from './access.ts'
import { domainChoicesKey, listDomainNames, type AdminAccess } from './api.ts'
import { t } from '../../shared/i18n/index.ts'
import './admins.css'

const WHOLE = 'whole'
const SOME = 'some'

// What an administrator manages: the whole server, or the domains ticked.
export function AccessChoice({
  value,
  error,
  disabled,
  onChange,
}: {
  value: AdminAccess
  error?: string
  disabled?: boolean
  onChange: (access: AdminAccess) => void
}) {
  const domains = useQuery({ queryKey: domainChoicesKey, queryFn: listDomainNames })
  // A domain deleted meanwhile still shows while it is ticked, so it can be unticked.
  const names = [...new Set([...(domains.data ?? []), ...value.domains])].sort()
  return (
    <Field>
      <FieldLabel>{t({ defaultMessage: 'What they manage' })}</FieldLabel>
      <RadioGroup
        value={value.all_domains ? WHOLE : SOME}
        disabled={disabled}
        onValueChange={(next) => next && onChange({ ...value, all_domains: next === WHOLE })}
      >
        <Field>
          <Radio value={WHOLE}>
            <RadioIndicator />
          </Radio>
          <div className="choice-text">
            <FieldLabel>{t({ defaultMessage: 'The whole server' })}</FieldLabel>
            <FieldDescription>{t({ defaultMessage: 'Every domain and mailbox, the settings, backups, updates and the other administrators.' })}</FieldDescription>
          </div>
        </Field>
        <Field>
          <Radio value={SOME}>
            <RadioIndicator />
          </Radio>
          <div className="choice-text">
            <FieldLabel>{t({ defaultMessage: 'Only some domains' })}</FieldLabel>
            <FieldDescription>{t({ defaultMessage: 'Their mailboxes, forwarding and records. Nothing else on this server shows to them.' })}</FieldDescription>
          </div>
        </Field>
      </RadioGroup>
      {value.all_domains ? null : (
        <fieldset className="access-domains" aria-invalid={error ? true : undefined}>
          <legend>{t({ defaultMessage: 'Domains' })}</legend>
          {domains.status === 'pending' ? <LoadingState label={t({ defaultMessage: 'Loading domains…' })} /> : null}
          {domains.status === 'error' ? (
            <ErrorState title={t({ defaultMessage: "Couldn't load the domains" })} message={errorMessage(domains.error)} onRetry={() => domains.refetch()} />
          ) : null}
          {domains.status === 'success' && names.length === 0 ? <p className="muted">{t({ defaultMessage: 'There are no domains yet. Add one first.' })}</p> : null}
          {names.map((name) => (
            <Field key={name} className="access-domain">
              <Checkbox
                checked={value.domains.includes(name)}
                disabled={disabled}
                onCheckedChange={(next) => onChange({ ...value, domains: toggleDomain(value.domains, name, next === true) })}
              >
                <CheckboxIndicator />
              </Checkbox>
              <FieldLabel>{name}</FieldLabel>
            </Field>
          ))}
          {error ? (
            <p className="form-error" role="alert">
              {error}
            </p>
          ) : null}
        </fieldset>
      )}
    </Field>
  )
}
