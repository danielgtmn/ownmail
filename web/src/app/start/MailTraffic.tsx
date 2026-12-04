import { SegmentedControl, SegmentedControlIndicator, SegmentedControlItem } from '@ui-sdk/react/segmented-control'
import { useId, useState, type PointerEvent } from 'react'
import { errorMessage } from '../../shared/api/index.ts'
import { formatWeekdayTime } from '../../shared/format/index.ts'
import { useQuery } from '../../shared/query/index.ts'
import { ErrorState, Section } from '../../shared/ui/index.ts'
import {
  areaPath,
  axisLabels,
  CHART_HEIGHT,
  CHART_WIDTH,
  chartMax,
  chartSummary,
  getTraffic,
  junkShare,
  linePath,
  trafficKey,
  type Traffic,
  type TrafficPoint,
  type TrafficRange,
} from './traffic.ts'
import { currentIntl, t } from '../../shared/i18n/index.ts'

// How much mail came in and went out: totals and one small chart of received and sent mail per hour.
export function MailTraffic() {
  const [range, setRange] = useState<TrafficRange>('24h')
  // The mail service's own counts: changes don't wait for them.
  const traffic = useQuery({ queryKey: trafficKey(range), queryFn: () => getTraffic(range), meta: { slow: true }, refetchInterval: 60_000 })
  return (
    <Section
      title={t({ defaultMessage: 'Mail traffic' })}
      description={range === '24h' ? t({ defaultMessage: 'The last 24 hours.' }) : t({ defaultMessage: 'The last 7 days.' })}
      actions={
        <SegmentedControl
          aria-label={t({ defaultMessage: 'Time span' })}
          value={range}
          onValueChange={(next) => {
            if (next === '24h' || next === '7d') setRange(next)
          }}
        >
          <SegmentedControlIndicator />
          <SegmentedControlItem value="24h">{t({ defaultMessage: '24 hours' })}</SegmentedControlItem>
          <SegmentedControlItem value="7d">{t({ defaultMessage: '7 days' })}</SegmentedControlItem>
        </SegmentedControl>
      }
    >
      {traffic.status === 'error' ? (
        <ErrorState title={t({ defaultMessage: "Couldn't load the mail traffic" })} message={errorMessage(traffic.error)} onRetry={() => traffic.refetch()} />
      ) : (
        <TrafficBody traffic={traffic.data} />
      )}
    </Section>
  )
}

function TrafficBody({ traffic }: { traffic: Traffic | undefined }) {
  const totals = traffic?.totals
  const number = (value: number | undefined) =>
    value === undefined ? <span className="start-tile-value start-tile-pending" aria-hidden="true" /> : <span className="start-traffic-value">{value.toLocaleString(currentIntl().locale)}</span>
  return (
    <div className="start-traffic">
      <dl className="start-traffic-totals" aria-busy={traffic ? undefined : true}>
        <div data-kind="received">
          <dt>
            <span className="start-traffic-swatch" aria-hidden="true" />
            {t({ defaultMessage: 'Received', description: 'Mail received, next to a number' })}
          </dt>
          <dd>{number(totals?.received)}</dd>
        </div>
        <div data-kind="sent">
          <dt>
            <span className="start-traffic-swatch" aria-hidden="true" />
            {t({ defaultMessage: 'Sent', description: 'Mail sent, next to a number' })}
          </dt>
          <dd>
            {number(totals?.sent)}
            {totals && totals.bounced > 0 ? <span className="start-traffic-detail">{t({ defaultMessage: '{count, plural, one {# recipient not reached} other {# recipients not reached}}' }, { count: totals.bounced })}</span> : null}
          </dd>
        </div>
        <div>
          <dt>{t({ defaultMessage: 'Turned away' })}</dt>
          <dd>{number(totals?.rejected)}</dd>
        </div>
        <div>
          <dt>{t({ defaultMessage: 'Junk' })}</dt>
          <dd>
            {number(totals?.junk)}
            {totals && junkShare(totals) ? <span className="start-traffic-detail">{junkShare(totals)}</span> : null}
          </dd>
        </div>
      </dl>
      {traffic ? <Chart traffic={traffic} /> : <div className="start-traffic-chart start-traffic-chart-pending" aria-hidden="true" />}
      {!traffic ? <span className="visually-hidden">{t({ defaultMessage: 'Loading' })}</span> : null}
    </div>
  )
}

function Chart({ traffic }: { traffic: Traffic }) {
  const summaryId = useId()
  const [hover, setHover] = useState<number | null>(null)
  const series = traffic.series
  const max = chartMax(series)
  const labels = axisLabels(series, traffic.range)
  const last = Math.max(1, series.length - 1)
  const point: TrafficPoint | undefined = hover === null ? undefined : series[hover]

  const onMove = (event: PointerEvent<HTMLDivElement>) => {
    const box = event.currentTarget.getBoundingClientRect()
    if (box.width <= 0 || series.length === 0) return
    const share = Math.min(1, Math.max(0, (event.clientX - box.left) / box.width))
    setHover(Math.round(share * last))
  }

  return (
    <figure className="start-traffic-figure">
      <p className="start-traffic-readout muted" aria-hidden="true">
        {point
          ? t({ defaultMessage: '{when}: {received, number} received, {sent, number} sent' }, { when: formatWeekdayTime(point.at), received: point.received, sent: point.sent })
          : t({ defaultMessage: '{count, plural, one {Up to # message an hour} other {Up to # messages an hour}}' }, { count: max })}
      </p>
      <div className="start-traffic-chart" onPointerMove={onMove} onPointerLeave={() => setHover(null)}>
        <svg viewBox={`0 0 ${CHART_WIDTH} ${CHART_HEIGHT}`} preserveAspectRatio="none" role="img" aria-labelledby={summaryId}>
          <line className="start-traffic-base" x1="0" x2={CHART_WIDTH} y1={CHART_HEIGHT} y2={CHART_HEIGHT} />
          <path className="start-traffic-area" data-kind="received" d={areaPath(series, 'received', max)} />
          <path className="start-traffic-line" data-kind="received" d={linePath(series, 'received', max)} />
          <path className="start-traffic-line" data-kind="sent" d={linePath(series, 'sent', max)} />
          {hover !== null ? (
            <line className="start-traffic-cursor" x1={(hover / last) * CHART_WIDTH} x2={(hover / last) * CHART_WIDTH} y1="0" y2={CHART_HEIGHT} />
          ) : null}
        </svg>
      </div>
      <div className="start-traffic-axis" aria-hidden="true">
        {labels.map((label) => {
          const share = label.index / last
          return (
            <span key={label.index} style={{ insetInlineStart: `${share * 100}%` }} data-edge={share < 0.06 ? 'start' : share > 0.94 ? 'end' : undefined}>
              {label.label}
            </span>
          )
        })}
      </div>
      <figcaption id={summaryId} className="visually-hidden">
        {chartSummary(traffic)}
      </figcaption>
    </figure>
  )
}
