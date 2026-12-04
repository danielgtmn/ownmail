import { Button } from '@ui-sdk/react/button'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import {
  NumberInput,
  NumberInputControl,
  NumberInputDecrement,
  NumberInputGroup,
  NumberInputIncrement,
} from '@ui-sdk/react/number-input'
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/react/radio'
import { Textarea } from '@ui-sdk/react/textarea'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { useMutation } from '../../shared/query/index.ts'
import { Section } from '../../shared/ui/index.ts'
import { setResourceBooking } from './api.ts'
import { saved } from './mailboxActions.tsx'
import { BOOKERS_MAX, parseBookers, validateBookingNumbers, type BookingErrors } from './rules.ts'
import type { BookingChange, Mailbox } from './types.ts'
import { t, inSentence } from '../../shared/i18n/index.ts'

// The booking rules of a room or equipment, changed right on its page.

type Errors = BookingErrors & { bookers?: string; form?: string }

function NumberField({
  label,
  name,
  value,
  min,
  error,
  description,
  placeholder,
  onValueChange,
}: {
  label: string
  name: string
  value: number | null
  min: number
  error?: string
  description: string
  placeholder?: string
  onValueChange: (value: number | null) => void
}) {
  return (
    <Field invalid={error ? true : undefined}>
      <FieldLabel>{label}</FieldLabel>
      <NumberInput name={name} value={value} min={min} format={{ useGrouping: false }} onValueChange={onValueChange}>
        <NumberInputGroup>
          <NumberInputDecrement
            aria-label={t(
              {
                defaultMessage: 'Fewer {field}',
                description: 'Button that lowers a number',
              },
              { field: inSentence(label) },
            )}
          />
          <NumberInputControl placeholder={placeholder} />
          <NumberInputIncrement
            aria-label={t(
              {
                defaultMessage: 'More {field}',
                description: 'Button that raises a number',
              },
              { field: inSentence(label) },
            )}
          />
        </NumberInputGroup>
      </NumberInput>
      <FieldDescription>{description}</FieldDescription>
      {error ? <FieldError match>{error}</FieldError> : null}
    </Field>
  )
}

function BookingForm({ mailbox, onSubmit }: { mailbox: Mailbox; onSubmit: (change: BookingChange) => Promise<void> }) {
  const b = mailbox.booking
  const [type, setType] = useState<BookingChange['type']>(b?.type ?? 'room')
  const [auto, setAuto] = useState<BookingChange['auto']>(b?.auto ?? 'accept')
  const [bookersText, setBookersText] = useState((b?.bookers ?? []).map((x) => x.address).join('\n'))
  const [windowDays, setWindowDays] = useState<number | null>(b?.window_days ?? 365)
  const [maxMinutes, setMaxMinutes] = useState<number | null>(b?.max_minutes ?? 480)
  const [maxBookedMinutes, setMaxBookedMinutes] = useState<number | null>(b?.max_booked_minutes ?? 2400)
  const [capacity, setCapacity] = useState<number | null>(b && b.capacity > 0 ? b.capacity : null)
  const [errors, setErrors] = useState<Errors>({})
  const [busy, setBusy] = useState(false)
  const clear = (key: keyof Errors) => setErrors((current) => ({ ...current, [key]: undefined, form: undefined }))

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const found: Errors = validateBookingNumbers({
      windowDays,
      maxMinutes,
      maxBookedMinutes,
      capacity,
    })
    const { bookers, error } = parseBookers(bookersText)
    if (error) found.bookers = error
    if (Object.values(found).some(Boolean)) {
      setErrors(found)
      return
    }
    setErrors({})
    setBusy(true)
    try {
      await onSubmit({
        type,
        auto,
        bookers,
        window_days: windowDays ?? 365,
        max_minutes: maxMinutes ?? 480,
        max_booked_minutes: maxBookedMinutes ?? 2400,
        capacity: capacity ?? 0,
      })
    } catch (failure) {
      setErrors({ form: errorMessage(failure) })
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="form mail-booking-form" onSubmit={submit} noValidate>
      <Field>
        <FieldLabel>{t({ defaultMessage: 'What it is' })}</FieldLabel>
        <RadioGroup
          value={type}
          onValueChange={(value) => {
            if (value === 'room' || value === 'equipment') setType(value)
          }}
        >
          <Field>
            <Radio value="room">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>{t({ defaultMessage: 'A room' })}</FieldLabel>
              <FieldDescription>{t({ defaultMessage: 'Calendar programs show it as a room, for example a meeting room.' })}</FieldDescription>
            </div>
          </Field>
          <Field>
            <Radio value="equipment">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>{t({ defaultMessage: 'Equipment' })}</FieldLabel>
              <FieldDescription>{t({ defaultMessage: 'For example a projector or a car that people take turns with.' })}</FieldDescription>
            </div>
          </Field>
        </RadioGroup>
      </Field>
      <Field>
        <FieldLabel>{t({ defaultMessage: 'When someone books it' })}</FieldLabel>
        <RadioGroup
          value={auto}
          onValueChange={(value) => {
            if (value === 'accept' || value === 'manual') setAuto(value)
          }}
        >
          <Field>
            <Radio value="accept">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>{t({ defaultMessage: 'Book free times at once' })}</FieldLabel>
              <FieldDescription>
                {t({ defaultMessage: 'The invitation is accepted right away when the time is free and the rules allow it.' })}
              </FieldDescription>
            </div>
          </Field>
          <Field>
            <Radio value="manual">
              <RadioIndicator />
            </Radio>
            <div className="choice-text">
              <FieldLabel>{t({ defaultMessage: 'Wait for approval' })}</FieldLabel>
              <FieldDescription>
                {t({ defaultMessage: 'People with write access get a mail and accept or decline the booking in its calendar.' })}
              </FieldDescription>
            </div>
          </Field>
        </RadioGroup>
      </Field>
      <Field name="bookers" invalid={errors.bookers ? true : undefined}>
        <FieldLabel>{t({ defaultMessage: 'Who may book it' })}</FieldLabel>
        <Textarea
          value={bookersText}
          rows={3}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          placeholder={t({ defaultMessage: 'Everyone of the organisation' })}
          onValueChange={(value) => {
            setBookersText(value)
            clear('bookers')
          }}
        />
        <FieldDescription>
          {t(
            {
              defaultMessage:
                'Leave empty for everyone of the organisation, or list mailboxes of the organisation, one per line (up to {max}). A shared mailbox listed lets the people who use it book from its calendar.',
            },
            { max: BOOKERS_MAX },
          )}
        </FieldDescription>
        {errors.bookers ? <FieldError match>{errors.bookers}</FieldError> : null}
      </Field>
      <NumberField
        label={t({ defaultMessage: 'Days ahead' })}
        name="window_days"
        value={windowDays}
        min={1}
        error={errors.windowDays}
        description={t({ defaultMessage: 'How far ahead it can be booked. A series that runs longer is accepted when its dates up to then are free.' })}
        onValueChange={(value) => {
          setWindowDays(value)
          clear('windowDays')
        }}
      />
      <NumberField
        label={t({ defaultMessage: 'Longest booking (minutes)' })}
        name="max_minutes"
        value={maxMinutes}
        min={1}
        error={errors.maxMinutes}
        description={t({ defaultMessage: 'Longer bookings are declined.' })}
        onValueChange={(value) => {
          setMaxMinutes(value)
          clear('maxMinutes')
        }}
      />
      <NumberField
        label={t({ defaultMessage: 'Minutes per organiser' })}
        name="max_booked_minutes"
        value={maxBookedMinutes}
        min={1}
        error={errors.maxBookedMinutes}
        description={t({ defaultMessage: 'How much one organiser may have booked in the days ahead, all bookings together.' })}
        onValueChange={(value) => {
          setMaxBookedMinutes(value)
          clear('maxBookedMinutes')
        }}
      />
      {type === 'room' ? (
        <NumberField
          label={t({ defaultMessage: 'People it holds' })}
          name="capacity"
          value={capacity}
          min={0}
          error={errors.capacity}
          placeholder={t({ defaultMessage: 'Not given' })}
          description={t({ defaultMessage: 'Optional, for information. Bookings are not checked against it.' })}
          onValueChange={(value) => {
            setCapacity(value)
            clear('capacity')
          }}
        />
      ) : null}
      {errors.form ? (
        <p className="form-error" role="alert">
          {errors.form}
        </p>
      ) : null}
      <div className="form-actions">
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? t({ defaultMessage: 'Saving…' }) : t({ defaultMessage: 'Save booking rules' })}
        </Button>
      </div>
    </form>
  )
}

export function BookingSection({ mailbox }: { mailbox: Mailbox }) {
  const changeBooking = useMutation({ mutationFn: (change: BookingChange) => setResourceBooking(mailbox.id, change) })
  return (
    <Section
      title={t({ defaultMessage: 'Booking rules' })}
      description={t({ defaultMessage: 'People of the organisation book {address} by inviting it to an event. An invitation that collides with another booking or breaks a rule is declined as a whole.' }, { address: mailbox.address })}
    >
      <BookingForm
        // The saved rules come back with the mailbox; the form starts again from them.
        key={JSON.stringify(mailbox.booking)}
        mailbox={mailbox}
        onSubmit={(change) => saved(() => changeBooking.mutateAsync(change), t({ defaultMessage: 'The booking rules of {address} were saved.' }, { address: mailbox.address }))}
      />
    </Section>
  )
}
