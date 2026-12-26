import { Fragment } from "react";
import type { QuotaBar } from "../projects/projects";
import { quotaPace, type QuotaPace } from "./quotaPace";
import type { UpcomingReset } from "./quotaReset";
import "./quota-track.css";

export function QuotaTrack({ bar, now, reset }: { bar: QuotaBar; now: number; reset?: UpcomingReset | null }) {
  const pace = quotaPace(bar, now);
  const percent = Math.round(bar.percent);
  const gap = pace.segments.find(({ tone }) => tone !== "used");
  const start = gap && pace.segments.length > 1 ? pace.segments[0].width : 0;
  const middle = start + (gap?.width ?? 0) / 2;
  const pin = reset?.kind === "announced" ? reset.pin : null;
  return <>
    <div className="quota-track-row">
      <div aria-label={bar.label} aria-valuemax={100} aria-valuemin={0} aria-valuenow={percent} aria-valuetext={pace.label ? `${percent}%, ${pace.label}` : `${percent}%`} className="quota-track" role="progressbar">
        <span className="quota-track-fill"><QuotaSegments pace={pace} /></span>
        {pin !== null && reset?.kind === "announced" && reset.wasted ? <span aria-hidden="true" className="quota-reset-wasted" style={{ left: `${pin}%` }} /> : null}
        {pace.even === null ? null : <span className="quota-track-even" style={{ left: `clamp(1.5px, ${pace.even}%, calc(100% - 1.5px))` }} title={`Even pace: ${Math.round(pace.even)}%`} />}
        {pin === null ? null : <span aria-hidden="true" className="quota-reset-pin" style={{ left: `clamp(1.5px, ${pin}%, calc(100% - 1.5px))` }} title={`Expected used quota at reset: ${Math.round(pin)}%`} />}
        {gap && pace.even !== null ? <>
          <span className="quota-track-gap" style={{ left: `${start}%`, width: `${gap.width}%` }} />
          <span aria-hidden="true" className="quota-track-tip" style={{ left: `${middle}%`, transform: `translateX(-${middle}%)` }}>{percent}% used, {Math.round(pace.even)}% expected by now</span>
        </> : null}
      </div>
      {reset?.kind === "banked" ? <span aria-hidden="true" className="quota-reset-cell" title={reset.label}><span style={{ width: `${reset.remaining}%` }} /></span> : null}
    </div>
    {pace.label || reset ? <div className="quota-track-notes">
      {pace.label ? <span className={`quota-pace is-${pace.tone}`}>{pace.label}</span> : null}
      {reset ? <span className={`quota-reset-label is-${reset.kind}`}>{reset.label}</span> : null}
    </div> : null}
    {reset?.kind === "announced" ? <ResetCredit post={reset.post} sources={reset.sources} /> : null}
  </>;
}

function ResetCredit({ post, sources }: { post: string; sources: { name: string; url: string }[] }) {
  if (!sources.length) return null;
  return <small className="quota-reset-credit">Data from {sources.map(({ name, url }, index) => <Fragment key={name}>{index ? " · " : ""}<a href={name === "X" && post ? post : url} rel="noreferrer" target="_blank">{name}</a></Fragment>)}</small>;
}

export function QuotaSegments({ pace }: { pace: QuotaPace }) {
  return pace.segments.map(({ tone, width }) => <span className={`quota-segment is-${tone}`} key={tone} style={{ width: `${width}%` }} />);
}
