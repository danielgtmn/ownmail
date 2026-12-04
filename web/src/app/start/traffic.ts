import { request } from '../../shared/api/index.ts'
import { type DateFormatOptions, formatTime, formatWeekday, formatWeekdayTime } from '../../shared/format/index.ts'
import { t } from '../../shared/i18n/index.ts'

// How much mail flowed (GET /api/mail/traffic): counts per hour kept by the mail service. Only numbers, never
// addresses or content.

export type TrafficRange = '24h' | '7d'

export type TrafficCounts = {
  received: number
  sent: number
  rejected: number
  junk: number
  bounced: number
  greylisted: number
  submitted: number
}

export type TrafficPoint = TrafficCounts & { at: string }

export type Traffic = {
  range: TrafficRange
  step: string
  totals: TrafficCounts
  series: TrafficPoint[]
}

export const trafficKey = (range: TrafficRange) => ['mail', 'traffic', range] as const

export async function getTraffic(range: TrafficRange): Promise<Traffic> {
  return request<Traffic>(`/mail/traffic?range=${range}`)
}

// ---- the chart ----

export const CHART_WIDTH = 600
export const CHART_HEIGHT = 120

// The largest count the chart has to fit: received or sent in one hour, at least 1.
export function chartMax(series: TrafficPoint[]): number {
  let max = 1
  for (const point of series) max = Math.max(max, point.received, point.sent)
  return max
}

// An SVG path through the counts of one kind, one point per hour across CHART_WIDTH, 0 at the bottom.
export function linePath(series: TrafficPoint[], kind: 'received' | 'sent', max: number): string {
  if (series.length === 0) return ''
  const step = series.length > 1 ? CHART_WIDTH / (series.length - 1) : 0
  return series
    .map((point, index) => {
      const x = round(index * step)
      const y = round(CHART_HEIGHT - (point[kind] / max) * CHART_HEIGHT)
      return `${index === 0 ? 'M' : 'L'}${x} ${y}`
    })
    .join(' ')
}

// The same line closed along the bottom, to fill the area under it.
export function areaPath(series: TrafficPoint[], kind: 'received' | 'sent', max: number): string {
  const line = linePath(series, kind, max)
  if (!line) return ''
  return `${line} L${CHART_WIDTH} ${CHART_HEIGHT} L0 ${CHART_HEIGHT} Z`
}

function round(value: number): number {
  return Math.round(value * 10) / 10
}

export type AxisLabel = { index: number; label: string }

// Where the time axis gets a label: every 6 hours (at the hour, local time) over 24 hours, every midnight
// (the day's name) over 7 days.
export function axisLabels(series: TrafficPoint[], range: TrafficRange, options?: DateFormatOptions): AxisLabel[] {
  const labels: AxisLabel[] = []
  series.forEach((point, index) => {
    const at = new Date(point.at)
    if (Number.isNaN(at.getTime())) return
    if (range === '24h' ? at.getHours() % 6 === 0 : at.getHours() === 0) {
      labels.push({ index, label: range === '24h' ? formatTime(at, options) : formatWeekday(at, options) })
    }
  })
  return labels
}

// What the chart shows, for people who can't see it.
export function chartSummary(traffic: Traffic, options?: DateFormatOptions): string {
  let busiest: TrafficPoint | null = null
  for (const point of traffic.series) {
    if (point.received > 0 && (!busiest || point.received > busiest.received)) busiest = point
  }
  const parts = [
    t(
      {
        defaultMessage:
          '{range, select, day {Received and sent mail per hour over the last 24 hours} other {Received and sent mail per hour over the last 7 days}}: {received, plural, one {# message} other {# messages}} received, {sent, plural, one {# message} other {# messages}} sent.',
      },
      { range: traffic.range === '24h' ? 'day' : 'week', received: traffic.totals.received, sent: traffic.totals.sent },
    ),
  ]
  if (busiest) {
    const at = traffic.range === '7d' ? formatWeekdayTime(busiest.at, options) : formatTime(busiest.at, options)
    parts.push(t({ defaultMessage: 'Most received in one hour: {count, number}, at {at}.' }, { count: busiest.received, at }))
  }
  return parts.join(' ')
}


// The share of received mail that was junk, as a whole percentage ("" when nothing was received).
export function junkShare(totals: TrafficCounts): string {
  if (totals.received <= 0) return ''
  const pct = Math.round((totals.junk / totals.received) * 100)
  return t({ defaultMessage: '{pct}% of received' }, { pct })
}
