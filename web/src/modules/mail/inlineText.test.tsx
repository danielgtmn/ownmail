import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { InlineText, InlineTextForm } from './InlineText.tsx'

const later = async () => {}
const noop = () => {}

describe('changing one value in place', () => {
  it('shows the value with a button that names what it changes', () => {
    const html = renderToStaticMarkup(
      <InlineText
        label="Display name"
        value="Anna Berg"
        empty="None"
        subject="the display name of anna@example.com"
        editing={false}
        onEditingChange={noop}
        onSave={later}
      />,
    )
    expect(html).toContain('Anna Berg')
    expect(html).toContain('Change<span class="visually-hidden"> the display name of anna@example.com</span>')
    expect(html).not.toContain('<form')
  })

  it('says so when there is no value', () => {
    const html = renderToStaticMarkup(
      <InlineText label="Display name" value="" empty="None yet" subject="x" editing={false} onEditingChange={noop} onSave={later} />,
    )
    expect(html).toContain('None yet')
  })

  it('turns into one field with Save and Cancel, without a dialog', () => {
    const html = renderToStaticMarkup(
      <InlineTextForm label="Name of the organisation" current="Example Ltd" saveLabel="Rename" onSave={later} onCancel={noop} />,
    )
    expect(html).toContain('<form')
    expect(html).toContain('value="Example Ltd"')
    expect(html).toContain('Rename')
    expect(html).toContain('Cancel')
    expect(html).not.toContain('role="dialog"')
  })
})
