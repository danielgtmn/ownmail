import { Button } from '@ui-sdk/react/button'
import { Field, FieldDescription, FieldError, FieldLabel } from '@ui-sdk/react/field'
import {
  NumberInput,
  NumberInputControl,
  NumberInputDecrement,
  NumberInputGroup,
  NumberInputIncrement,
} from '@ui-sdk/react/number-input'
import { TimeInput } from '@ui-sdk/react/time-input'
import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import type { BackupTarget, Retention, Schedule } from './api.ts'
import { DEFAULT_TIME, MAX_ALERT_DAYS, MAX_KEEP, retentionProblem, retentionText, scheduleProblem } from './rules.ts'
import { inSentence, t } from '../../shared/i18n/index.ts'

type CountProps = {
  label: string
  before?: string
  unit: (count: number) => string
  value: number
  max: number
  visibleLabel?: boolean
  description?: string
  onChange: (value: number) => void
}

function Count({ label, before, unit, value, max, visibleLabel, description, onChange }: CountProps) {
  return (
    <Field>
      <FieldLabel className={visibleLabel ? undefined : 'visually-hidden'}>{label}</FieldLabel>
      <div className="backup-count">
        {before ? <span aria-hidden="true">{before}</span> : null}
        <NumberInput
          value={value}
          min={0}
          max={max}
          step={1}
          format={{ useGrouping: false, maximumFractionDigits: 0 }}
          onValueChange={(next) => onChange(next ?? 0)}
        >
          <NumberInputGroup>
            <NumberInputDecrement aria-label={t({ defaultMessage: 'Fewer {field}', description: 'Button that lowers a number' }, { field: inSentence(label) })} />
            <NumberInputControl />
            <NumberInputIncrement aria-label={t({ defaultMessage: 'More {field}', description: 'Button that raises a number' }, { field: inSentence(label) })} />
          </NumberInputGroup>
        </NumberInput>
        <span aria-hidden={visibleLabel ? undefined : true}>{unit(value)}</span>
      </div>
      {description ? <FieldDescription>{description}</FieldDescription> : null}
    </Field>
  )
}

type Times = { id: number; value: string | null }[]

export type ScheduleChange = { schedule: Schedule | null; retention: Retention | null }

// When a place gets a backup and which ones stay there: a section of the place's page.
export function ScheduleForm({ target, onSubmit }: { target: BackupTarget; onSubmit: (change: ScheduleChange) => Promise<void> }) {
  const [times, setTimes] = useState<Times>(() => target.schedule.times.map((value, id) => ({ id, value })))
  const [nextId, setNextId] = useState(target.schedule.times.length)
  const [alertDays, setAlertDays] = useState(target.schedule.alert_after_days)
  const [keep, setKeep] = useState<Retention>(target.retention)
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  function setKept(patch: Partial<Retention>) {
    setKeep((current) => ({ ...current, ...patch }))
    setError(null)
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const values = times.map((t) => t.value)
    const problem = scheduleProblem(values, alertDays) ?? retentionProblem(keep)
    if (problem) {
      setError(problem)
      return
    }
    const schedule: Schedule = { times: (values as string[]).sort(), alert_after_days: alertDays }
    const scheduleChanged = JSON.stringify(schedule) !== JSON.stringify({ ...target.schedule, times: [...target.schedule.times].sort() })
    const retentionChanged = JSON.stringify(keep) !== JSON.stringify(target.retention)
    setBusy(true)
    try {
      await onSubmit({ schedule: scheduleChanged ? schedule : null, retention: retentionChanged ? keep : null })
    } catch (caught) {
      setError(errorMessage(caught))
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="form" onSubmit={submit} noValidate>
      <fieldset className="backup-fieldset">
        <legend>{t({ defaultMessage: 'When' })}</legend>
        {times.length === 0 ? (
          <p className="muted">{t({ defaultMessage: 'Add at least one time.' })}</p>
        ) : (
          <ul className="backup-times">
            {times.map((time, index) => (
              <li key={time.id}>
                <Field>
                  <FieldLabel className="visually-hidden">{t({ defaultMessage: 'Time {number}' }, { number: index + 1 })}</FieldLabel>
                  <TimeInput
                    hourCycle={24}
                    value={time.value}
                    onValueChange={(value) => {
                      setTimes((current) => current.map((t) => (t.id === time.id ? { ...t, value } : t)))
                      setError(null)
                    }}
                  />
                </Field>
                <Button
                  data-variant="ghost"
                  disabled={times.length === 1}
                  onClick={() => {
                    setTimes((current) => current.filter((t) => t.id !== time.id))
                    setError(null)
                  }}
                >
                  {t({ defaultMessage: 'Remove' })}<span className="visually-hidden"> {t({ defaultMessage: 'time {number}', description: 'Hidden words after a button label, for screen readers' }, { number: index + 1 })}</span>
                </Button>
              </li>
            ))}
          </ul>
        )}
        <div>
          <Button
            onClick={() => {
              setTimes((current) => [...current, { id: nextId, value: current.length === 0 ? DEFAULT_TIME : null }])
              setNextId((id) => id + 1)
            }}
          >
            {t({ defaultMessage: 'Add a time' })}
          </Button>
        </div>
        <p className="muted backup-fine">{t({ defaultMessage: "Every day, in the server's time zone. A backup starts within a few minutes after its time." })}</p>
      </fieldset>

      <fieldset className="backup-fieldset">
        <legend>{t({ defaultMessage: 'How long backups are kept' })}</legend>
        <Count label={t({ defaultMessage: 'Days with one backup each' })} before={t({ defaultMessage: 'One backup a day for' })} unit={(count) => t({ defaultMessage: '{count, plural, one {day} other {days}}', description: 'After a number field' }, { count })} value={keep.daily} max={MAX_KEEP} onChange={(daily) => setKept({ daily })} />
        <Count label={t({ defaultMessage: 'Weeks with one backup each' })} before={t({ defaultMessage: 'One backup a week for' })} unit={(count) => t({ defaultMessage: '{count, plural, one {week} other {weeks}}', description: 'After a number field' }, { count })} value={keep.weekly} max={MAX_KEEP} onChange={(weekly) => setKept({ weekly })} />
        <Count label={t({ defaultMessage: 'Months with one backup each' })} before={t({ defaultMessage: 'One backup a month for' })} unit={(count) => t({ defaultMessage: '{count, plural, one {month} other {months}}', description: 'After a number field' }, { count })} value={keep.monthly} max={MAX_KEEP} onChange={(monthly) => setKept({ monthly })} />
        <Count label={t({ defaultMessage: 'Newest backups to keep as well' })} before={t({ defaultMessage: 'And always the newest' })} unit={(count) => t({ defaultMessage: '{count, plural, one {backup} other {backups}}', description: 'After a number field' }, { count })} value={keep.last} max={MAX_KEEP} onChange={(last) => setKept({ last })} />
        <p className="muted backup-fine">
          {retentionProblem(keep) ? null : `${retentionText(keep)} `}
          {t({ defaultMessage: 'Older backups are removed after each backup, which frees space at the storage.' })}
        </p>
      </fieldset>

      <Count
        label={t({ defaultMessage: 'Show a warning on this page after this many days without a backup' })}
        visibleLabel
        unit={(count) => t({ defaultMessage: '{count, plural, one {day} other {days}}', description: 'After a number field' }, { count })}
        value={alertDays}
        max={MAX_ALERT_DAYS}
        description={t({ defaultMessage: '0 turns the warning off. A failed backup is always shown.' })}
        onChange={(days) => {
          setAlertDays(days)
          setError(null)
        }}
      />

      {error ? (
        <Field invalid>
          <FieldError match>{error}</FieldError>
        </Field>
      ) : null}
      <div className="form-actions">
        <Button type="submit" data-variant="solid" disabled={busy}>
          {busy ? t({ defaultMessage: 'Saving…' }) : t({ defaultMessage: 'Save' })}
        </Button>
      </div>
    </form>
  )
}
