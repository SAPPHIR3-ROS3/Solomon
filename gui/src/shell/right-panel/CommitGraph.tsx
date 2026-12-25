import { type CSSProperties, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { ProjectGitHistory } from "../../projects/projects";
import { gitCommitDate, gitHistoryConnectionPath, gitHistoryLaneColors, gitHistoryLanes, gitHistoryReference } from "./graph";
import { CloudIcon } from "./icons";

const LANE_STEP = 12;
const GRAPH_INSET = 7;
const CONTENT_INSET = 6;
const ROW_HEIGHT = 22;
const OVERSCAN_ROWS = 30;
const RANGE_STEP = 10;

type Props = {
  branchesDisabled: boolean;
  commits: ProjectGitHistory["commits"];
  onSelectBranch: (branch: string) => void;
};

export function visibleCommitRange(scrollTop: number, height: number, count: number) {
  const first = Math.floor(scrollTop / ROW_HEIGHT / RANGE_STEP) * RANGE_STEP - OVERSCAN_ROWS;
  const last = Math.ceil((scrollTop + height) / ROW_HEIGHT / RANGE_STEP) * RANGE_STEP + OVERSCAN_ROWS;
  const end = Math.min(count, last);
  return { start: Math.min(Math.max(0, first), Math.max(0, end - 1)), end };
}

// Rows have a fixed height, so only the ones around the visible part are rendered.
export function CommitGraph({ branchesDisabled, commits: history, onSelectBranch }: Props) {
  const listRef = useRef<HTMLOListElement>(null);
  const commits = useMemo(() => gitHistoryLanes(history), [history]);
  const [range, setRange] = useState(() => visibleCommitRange(0, 0, commits.length));
  const laneCount = commits.reduce((most, commit) => Math.max(most, commit.laneCount, commit.lane + 1), 1);
  const width = Math.max(64, 10 + laneCount * LANE_STEP);
  const height = Math.max(ROW_HEIGHT, commits.length * ROW_HEIGHT);

  useLayoutEffect(() => {
    const scroller = listRef.current?.parentElement;
    if (!scroller) return;
    const update = () => {
      const next = visibleCommitRange(scroller.scrollTop, scroller.clientHeight, commits.length);
      setRange((current) => current.start === next.start && current.end === next.end ? current : next);
    };
    update();
    scroller.addEventListener("scroll", update, { passive: true });
    const observer = new ResizeObserver(update);
    observer.observe(scroller);
    return () => {
      scroller.removeEventListener("scroll", update);
      observer.disconnect();
    };
  }, [commits.length]);

  const rows = commits.slice(range.start, range.end);
  return (
    <ol ref={listRef} style={{ "--right-side-panel-history-graph-width": `${width}px`, height, paddingTop: range.start * ROW_HEIGHT } as CSSProperties}>
      <svg aria-hidden="true" className="right-side-panel-history-graph-canvas" viewBox={`0 0 ${width} ${height}`}>
        {rows.flatMap(({ hash, connections }, index) => connections.map(({ sourceLane, targetLane, colorLane, sourceRowOffset, targetRowOffset }, connectionIndex) => {
          const sourceX = GRAPH_INSET + sourceLane * LANE_STEP;
          const targetX = GRAPH_INSET + targetLane * LANE_STEP;
          const startY = (range.start + index + sourceRowOffset + .5) * ROW_HEIGHT;
          const endY = (range.start + index + targetRowOffset + .5) * ROW_HEIGHT;
          return <path d={gitHistoryConnectionPath(sourceX, targetX, startY, endY)} key={`${hash}-${connectionIndex}`} stroke={gitHistoryLaneColors[colorLane % gitHistoryLaneColors.length]} />;
        }))}
        {rows.map(({ hash, lane, colorLane, parents, refs }, index) => {
          const laneColor = gitHistoryLaneColors[colorLane % gitHistoryLaneColors.length];
          const isCurrent = refs.some((reference) => reference.includes("HEAD ->"));
          const x = GRAPH_INSET + lane * LANE_STEP;
          const y = (range.start + index + .5) * ROW_HEIGHT;
          if (parents.length > 1) return <g key={hash}>
            <circle cx={x} cy={y} r="5" fill="var(--right-side-panel-history-panel)" stroke={laneColor} strokeWidth="2" />
            <circle cx={x} cy={y} r="2" fill={laneColor} />
          </g>;
          return <circle cx={x} cy={y} r="4" fill={isCurrent ? "var(--right-side-panel-history-panel)" : laneColor} key={hash} stroke={laneColor} strokeWidth="2" />;
        })}
      </svg>
      {rows.map((commit) => {
        const parsedReferences = commit.refs.map(gitHistoryReference).filter((reference) => !reference.hidden);
        const localBranchNames = new Set(parsedReferences.filter((reference) => reference.kind === "branch").map((reference) => reference.label));
        const references = parsedReferences.map((reference) => ({
          ...reference,
          isAligned: reference.kind === "remote" && localBranchNames.has(reference.label.replace(/^[^/]+\//, "")),
        }));
        return <li key={commit.hash} style={{ "--right-side-panel-history-content-offset": `${CONTENT_INSET + commit.laneCount * LANE_STEP}px` } as CSSProperties} title={`${commit.shortHash} · ${commit.author || "Unknown author"} · ${gitCommitDate(commit.authoredAt)}`}>
          <span className="right-side-panel-history-commit">
            <span className="right-side-panel-history-subject" title={commit.subject}>{commit.subject}</span>
            <small className="right-side-panel-history-author" title={commit.author || "Unknown author"}>{commit.author || "Unknown author"}</small>
          </span>
          {references.length ? <small aria-label={`References: ${references.map((reference) => reference.label).join(", ")}`} className="right-side-panel-history-refs" title={references.map((reference) => reference.label).join(" · ")}>
            {references.map((ref, refIndex) => {
              const className = `right-side-panel-history-ref is-${ref.kind}${ref.isAligned ? " is-aligned" : ""}${ref.isCurrent ? " is-current" : ""}`;
              if (ref.checkoutBranch && !ref.isCurrent) {
                return <button aria-label={`Checkout ${ref.label}`} className={className} disabled={branchesDisabled} key={`${ref.label}-${refIndex}`} onClick={() => onSelectBranch(ref.checkoutBranch!)} title={`Checkout ${ref.label}`} type="button">{ref.label}</button>;
              }
              return <span aria-label={ref.isAligned ? `${ref.label}, aligned with ${ref.label.replace(/^[^/]+\//, "")}` : undefined} className={className} key={`${ref.label}-${refIndex}`} title={ref.isCurrent ? `Current branch: ${ref.label}` : ref.isAligned ? `${ref.label} · aligned` : ref.label}>{ref.isAligned ? <CloudIcon /> : ref.label}</span>;
            })}
          </small> : null}
        </li>;
      })}
    </ol>
  );
}
