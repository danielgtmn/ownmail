import { confirm } from '@ui-sdk/react/alert-dialog'
import { Button } from '@ui-sdk/react/button'
import { DialogClose } from '@ui-sdk/react/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import { Input } from '@ui-sdk/react/input'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { toast } from '@ui-sdk/react/toast'
import { useState, type FormEvent } from 'react'
import { errorMessage, isSavedButNotApplied } from '../../shared/api/index.ts'
import { useMutation, wentThrough } from '../../shared/query/index.ts'
import { FormDialog, Section } from '../../shared/ui/index.ts'
import { setMailDomainClientHost } from './api.ts'
import { clientHostSentence, suggestedClientHost, validateClientHost } from './rules.ts'
import type { ClientHostRecord, MailDomain } from './types.ts'
import { t } from '../../shared/i18n/index.ts'

const description = () =>
  t({ defaultMessage: 'Mail programs and phones can connect to a name of this domain instead of the mail server’s. People see their own domain, and the domain can later move without setting up every device again.' })

function ClientHostForm({
  mail,
  mailHost,
  onSubmit,
}: {
  mail: MailDomain
  mailHost: string
  onSubmit: (name: string, record: ClientHostRecord) => Promise<void>
}) {
  const [name, setName] = useState(mail.client_host?.name ?? suggestedClientHost(mail.domain))
  const [record, setRecord] = useState<ClientHostRecord>(mail.client_host?.record ?? 'cname')
  const [errors, setErrors] = useState<{ name?: string; form?: string }>({})
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found = validateClientHost(name, mail.domain)
    if (found) {
      setErrors({ name: found })
      return
    }
    setErrors({})
    setBusy(true)
    try {
      await onSubmit(name.trim().toLowerCase().replace(/\.$/, ''), record)
    } catch (failure) {
      setErrors({ form: errorMessage(failure) })
      setBusy(false)
    }
  }

  const server = mailHost || t({ defaultMessage: 'the name of the mail server' })
  return (
    <form className="form" onSubmit={submit} noValidate>
      <Field name="client_host" invalid={errors.name ? true : undefined}>
        <FieldLabel>{t({ defaultMessage: 'Name for mail programs' })}</FieldLabel>
        <Input
          value={name}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          onValueChange={(value) => {
            setName(value)
            setErrors({})
          }}
        />
        <FieldDescription>{t({ defaultMessage: 'A name that ends in .{domain}.' }, { domain: mail.domain })}</FieldDescription>
        {errors.name ? <FieldError match>{errors.name}</FieldError> : null}
      </Field>
      <Field>
        <FieldLabel>{t({ defaultMessage: 'How it points to this server' })}</FieldLabel>
        <RadioGroup
          value={record}
          onValueChange={(value) => (value === 'cname' || value === 'address') && setRecord(value)}
        >
          <Field>
            <Radio value="cname">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>{t({ defaultMessage: 'Follow the mail server’s name' })}</FieldLabel>
              <FieldDescription>
                {t({ defaultMessage: 'A CNAME record to {server}. Keeps working when the server’s address changes.' }, { server })}
              </FieldDescription>
            </div>
          </Field>
          <Field>
            <Radio value="address">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>{t({ defaultMessage: 'The server’s addresses' })}</FieldLabel>
              <FieldDescription>
                {t({ defaultMessage: 'A and AAAA records with the server’s addresses, so no other name shows up when it is looked up. Some networks block names they don’t know. These records must be changed when the server’s address changes; the DNS records page shows when they no longer fit.' })}
              </FieldDescription>
            </div>
          </Field>
        </RadioGroup>
      </Field>
      {errors.form ? (
        <p className="form-error" role="alert">
          {errors.form}
        </p>
      ) : null}
      <div className="form-actions">
        <DialogClose disabled={busy}>{t({ defaultMessage: 'Cancel' })}</DialogClose>
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? t({ defaultMessage: 'Saving…' }) : t({ defaultMessage: 'Save' })}
        </Button>
      </div>
    </form>
  )
}

// ClientHostSection sets the domain's own name for mail programs.
export function ClientHostSection({ mail, mailHost }: { mail: MailDomain; mailHost: string }) {
  const [open, setOpen] = useState(false)
  const host = mail.client_host ?? null
  const change = useMutation({
    mutationFn: ({ name, record }: { name: string; record: ClientHostRecord | '' }) =>
      setMailDomainClientHost(mail.domain, name, record),
  })
  const removeName = useMutation({
    mutationFn: () => setMailDomainClientHost(mail.domain, '', ''),
    meta: { errorToast: true },
  })

  async function save(name: string, record: ClientHostRecord) {
    try {
      await change.mutateAsync({ name, record })
      toast.success(t({ defaultMessage: 'Mail programs of {domain} will use {name} once it points here.' }, { domain: mail.domain, name }))
    } catch (error) {
      if (!isSavedButNotApplied(error)) throw error
      toast.warning(errorMessage(error))
    }
    setOpen(false)
  }

  async function remove() {
    if (!host) return
    const yes = await confirm({
      title: t({ defaultMessage: 'Stop using {name}?' }, { name: host.name }),
      description: t(
        { defaultMessage: 'Mail programs set up with {name} keep working only as long as it points to this server. New setups use {host}.' },
        { name: host.name, host: mailHost || t({ defaultMessage: 'the name of the mail server' }) },
      ),
      confirmLabel: t({ defaultMessage: 'Stop using it' }),
      cancelLabel: t({ defaultMessage: 'Cancel' }),
    })
    if (!yes) return
    if (await wentThrough(removeName.mutateAsync())) {
      toast.success(t({ defaultMessage: 'Mail programs of {domain} use {host} again.' }, { domain: mail.domain, host: mailHost || t({ defaultMessage: 'the name of the mail server' }) }))
    }
  }

  return (
    <Section
      title={t({ defaultMessage: 'Name for mail programs' })}
      description={description()}
      actions={
        <>
          <Button onClick={() => setOpen(true)}>
            {host ? t({ defaultMessage: 'Change' }) : t({ defaultMessage: 'Use an own name' })}
            <span className="visually-hidden"> {t({ defaultMessage: 'for mail programs of {domain}' }, { domain: mail.domain })}</span>
          </Button>
          {host ? (
            <Button data-variant="destructive" pendingAnnouncement={t({ defaultMessage: 'Removing' })} onClick={remove}>
              {t({ defaultMessage: 'Stop using it' })}
            </Button>
          ) : null}
        </>
      }
    >
      <p className="mail-client-host">{clientHostSentence(host, mailHost)}</p>
      <FormDialog
        open={open}
        onOpenChange={setOpen}
        title={t({ defaultMessage: 'Name for mail programs of {domain}' }, { domain: mail.domain })}
        description={t({ defaultMessage: 'The name must point to this server before mail programs are told to use it.' })}
      >
        <ClientHostForm mail={mail} mailHost={mailHost} onSubmit={save} />
      </FormDialog>
    </Section>
  )
}
