import { describe, expect, it } from 'vitest'
import { areaPath, axisLabels, CHART_HEIGHT, CHART_WIDTH, chartMax, chartSummary, junkShare, linePath, type Traffic, type TrafficPoint } from './traffic.ts'

const zero = { received: 0, sent: 0, rejected: 0, junk: 0, bounced: 0, greylisted: 0, submitted: 0 }

function hours(start: Date, n: number, fill: (index: number) => Partial<TrafficPoint> = () => ({})): TrafficPoint[] {
  return Array.from({ length: n }, (_, index) => ({ ...zero, at: new Date(start.getTime() + index * 3_600_000).toISOString(), ...fill(index) }))
}

describe('chart', () => {
  it('fits the largest hour of received or sent mail, at least 1', () => {
    expect(chartMax([])).toBe(1)
    expect(chartMax(hours(new Date(), 3, (i) => ({ received: i, sent: i === 1 ? 7 : 0 })))).toBe(7)
  })

  it('draws one point per hour across the width, 0 at the bottom', () => {
    const series = hours(new Date(), 3, (i) => ({ received: [0, 4, 2][i] }))
    expect(linePath(series, 'received', 4)).toBe(`M0 ${CHART_HEIGHT} L300 0 L${CHART_WIDTH} 60`)
    expect(areaPath(series, 'received', 4)).toBe(`M0 ${CHART_HEIGHT} L300 0 L${CHART_WIDTH} 60 L${CHART_WIDTH} ${CHART_HEIGHT} L0 ${CHART_HEIGHT} Z`)
    expect(linePath([], 'sent', 1)).toBe('')
  })

  it('labels every 6 hours over a day and every midnight over a week', () => {
    const start = new Date(2026, 10, 30, 1, 0, 0)
    const day = axisLabels(hours(start, 24), '24h', { locale: 'en-US' })
    expect(day.map((label) => label.index)).toEqual([5, 11, 17, 23])
    expect(day.map((label) => label.label)).toEqual(['6:00 AM', '12:00 PM', '6:00 PM', '12:00 AM'])
    const week = axisLabels(hours(start, 168), '7d', { locale: 'en-US' })
    expect(week.map((label) => label.index)).toEqual([23, 47, 71, 95, 119, 143, 167])
    expect(week[0].label).toBe('Tue')
  })

  it('writes the times as the browser does', () => {
    const start = new Date(2026, 10, 30, 1, 0, 0)
    expect(axisLabels(hours(start, 24), '24h', { locale: 'de-DE' }).map((label) => label.label)).toEqual(['06:00', '12:00', '18:00', '00:00'])
    expect(axisLabels(hours(start, 168), '7d', { locale: 'de-DE' })[0].label).toMatch(/^Di/)
  })
})

describe('words', () => {
  it('summarises the chart for people who cannot see it', () => {
    const series = hours(new Date(2026, 10, 30, 10), 24, (i) => ({ received: i === 3 ? 9 : 1 }))
    const traffic: Traffic = { range: '24h', step: '1h', totals: { ...zero, received: 32, sent: 1 }, series }
    expect(chartSummary(traffic, { locale: 'en-US' })).toBe(
      'Received and sent mail per hour over the last 24 hours: 32 messages received, 1 message sent. Most received in one hour: 9, at 1:00 PM.',
    )
    expect(chartSummary(traffic, { locale: 'de-DE' })).toContain('Most received in one hour: 9, at 13:00.')
    expect(chartSummary({ ...traffic, range: '7d' }, { locale: 'en-US' })).toContain('Most received in one hour: 9, at Mon 1:00 PM.')
    expect(chartSummary({ ...traffic, series: hours(new Date(), 24), totals: zero })).toBe(
      'Received and sent mail per hour over the last 24 hours: 0 messages received, 0 messages sent.',
    )
  })

  it('says how much of the received mail was junk', () => {
    expect(junkShare({ ...zero, received: 0, junk: 0 })).toBe('')
    expect(junkShare({ ...zero, received: 8, junk: 1 })).toBe('13% of received')
  })
})
