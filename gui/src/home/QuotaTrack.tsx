import type { QuotaBar } from "../projects/projects";
import { quotaPace, type QuotaPace } from "./quotaPace";
import "./quota-track.css";

export function QuotaTrack({ bar, now }: { bar: QuotaBar; now: number }) {
  const pace = quotaPace(bar, now);
  const percent = Math.round(bar.percent);
  const gap = pace.segments.find(({ tone }) => tone !== "used");
  const start = gap && pace.segments.length > 1 ? pace.segments[0].width : 0;
  const middle = start + (gap?.width ?? 0) / 2;
  return <>
    <div aria-label={bar.label} aria-valuemax={100} aria-valuemin={0} aria-valuenow={percent} aria-valuetext={pace.label ? `${percent}%, ${pace.label}` : `${percent}%`} className="quota-track" role="progressbar">
      <span className="quota-track-fill"><QuotaSegments pace={pace} /></span>
      {pace.even === null ? null : <span className="quota-track-even" style={{ left: `clamp(1.5px, ${pace.even}%, calc(100% - 1.5px))` }} title={`Even pace: ${Math.round(pace.even)}%`} />}
      {gap && pace.even !== null ? <>
        <span className="quota-track-gap" style={{ left: `${start}%`, width: `${gap.width}%` }} />
        <span aria-hidden="true" className="quota-track-tip" style={{ left: `${middle}%`, transform: `translateX(-${middle}%)` }}>{percent}% used, {Math.round(pace.even)}% expected by now</span>
      </> : null}
    </div>
    {pace.label ? <span className={`quota-pace is-${pace.tone}`}>{pace.label}</span> : null}
  </>;
}

export function QuotaSegments({ pace }: { pace: QuotaPace }) {
  return pace.segments.map(({ tone, width }) => <span className={`quota-segment is-${tone}`} key={tone} style={{ width: `${width}%` }} />);
}
