import { CheckIcon, CopyIcon } from "../chat/ChatIcons";
import { copyText as copyToClipboard } from "../chat/chatClipboard";
import { useEffect, useMemo, useRef, useState } from "react";
import { dismissToast, notifyNotification, groupNotifications, loadOlderNotifications, useNotifications, type Notification, type NotificationGroup, type Toast } from "./store";
import { ProblemDialog } from "./ProblemDialog";
import { resendReports, sendReport } from "./report";
import "./notifications.css";

function BellIcon() {
  return <svg aria-hidden="true" viewBox="0 0 24 24"><path d="M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21h4" /></svg>;
}
function NotificationBody({ entry }: { entry: Notification }) {
  const [copyState, setCopyState] = useState<"idle" | "copied" | "failed">("idle");
  const separator = entry.message.indexOf("|");
  const message = separator < 0 ? entry.message : entry.message.slice(0, separator).trim();
  const rawDetails = separator < 0 ? "" : entry.message.slice(separator + 1).trim();
  const mapDetails = /^map\[([\s\S]*)\]$/.exec(rawDetails);
  const details = mapDetails ? mapDetails[1].trim() : rawDetails;
  const copyText = mapDetails ? [message, details].filter(Boolean).join(" | ") : entry.message;
  useEffect(() => {
    if (copyState === "idle") return;
    const timer = setTimeout(() => setCopyState("idle"), 1400);
    return () => clearTimeout(timer);
  }, [copyState]);
  async function copyNotification() {
    try {
      await copyToClipboard(copyText);
      setCopyState("copied");
    } catch { setCopyState("failed"); }
  }
  const copyLabel = copyState === "copied" ? "Notification copied" : copyState === "failed" ? "Unable to copy notification, try again" : "Copy notification text";
  return <><div className="notification-meta"><strong>{entry.level === "error" ? "Error" : entry.level === "warning" ? "Warning" : "System"}</strong><time dateTime={entry.createdAt}>{new Date(entry.createdAt).toLocaleString()}</time><button aria-label={copyLabel} className="notification-copy" onClick={() => void copyNotification()} title={copyLabel} type="button">{copyState === "copied" ? <CheckIcon /> : <CopyIcon />}</button></div><p>{message}</p>{details ? <p className="notification-details">{details}</p> : null}</>;
}
function RelatedNotifications({ entry }: { entry: NotificationGroup }) {
  if (!entry.children.length) return null;
  const label = entry.level === "warning" ? "warning" : "error";
  return <details className="notification-related"><summary>{entry.children.length} related {label}{entry.children.length === 1 ? "" : "s"}</summary><div>{entry.children.map(child => <article className={`notification-child is-${child.level}`} key={child.id}><NotificationBody entry={child} /></article>)}</div></details>;
}
const pageSize = 50;
function NotificationHistory() {
  const notifications = useNotifications();
  const { history, hasOlder } = notifications;
  const groups = useMemo(() => groupNotifications(history), [history]);
  const [visible, setVisible] = useState(pageSize);
  const list = useRef<HTMLDivElement>(null);
  const end = useRef<HTMLDivElement>(null);
  const hasHidden = groups.length > visible;
  useEffect(() => {
    if (!end.current) return;
    const observer = new IntersectionObserver(([entry]) => {
      if (!entry.isIntersecting) return;
      if (hasHidden) setVisible((count) => count + pageSize);
      else void loadOlderNotifications().then(() => setVisible((count) => count + pageSize), () => { /* The next update tries again. */ });
    }, { root: list.current, rootMargin: "200px" });
    observer.observe(end.current);
    return () => observer.disconnect();
  }, [notifications, visible, hasHidden]);
  return <div className="notification-history" ref={list} tabIndex={0}>
    {groups.length ? groups.slice(0, visible).map((entry) => <article className={`notification-entry is-${entry.level}`} key={entry.id}><NotificationBody entry={entry} /><RelatedNotifications entry={entry} /></article>) : <p className="notification-empty">No notifications yet.</p>}
    {hasHidden || hasOlder ? <div aria-hidden="true" className="notification-history-end" ref={end} /> : null}
  </div>;
}
export function NotificationControl({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const { weekCount, received } = useNotifications();
  const ref = useRef<HTMLDivElement>(null);
  const [readCount, setReadCount] = useState(received);
  useEffect(() => {
    if (!open) return;
    setReadCount(received);
    function outside(event: PointerEvent) { if (!ref.current?.contains(event.target as Node)) onOpenChange(false); }
    function escape(event: KeyboardEvent) { if (event.key === "Escape") { onOpenChange(false); ref.current?.querySelector("button")?.focus(); } }
    document.addEventListener("pointerdown", outside);
    document.addEventListener("keydown", escape);
    return () => { document.removeEventListener("pointerdown", outside); document.removeEventListener("keydown", escape); };
  }, [open, received, onOpenChange]);
  return <div className="notification-control" ref={ref}>
    <button aria-label="Notifications" aria-expanded={open} aria-haspopup="dialog" className="notification-bell" title="Notifications" type="button" onClick={() => onOpenChange(!open)}><BellIcon />{received > readCount ? <span className="notification-unread" /> : null}</button>
    {open ? <section aria-label="Notification history" className="notification-menu" role="dialog"><header><span>Notifications</span><span className="notification-header-actions"><span title="Last 7 days">{weekCount}</span><ReportButton placement="menu" /></span></header><NotificationHistory /></section> : null}
  </div>;
}
function NotificationToast({ entry }: { entry: Toast }) {
  useEffect(() => {
    const timer = setTimeout(() => dismissToast(entry.id), Math.max(0, entry.expiresAt - Date.now()));
    return () => clearTimeout(timer);
  }, [entry.id, entry.expiresAt]);
  return <article className={`notification-toast is-${entry.level}`} role={entry.level === "error" ? "alert" : "status"}><div className="notification-toast-content"><NotificationBody entry={entry} /><RelatedNotifications entry={entry} /></div><button aria-label="Dismiss notification" className="notification-dismiss" onClick={() => dismissToast(entry.id)} type="button">×</button><div aria-hidden="true" className="notification-progress" /></article>;
}
export function ReportButton({ placement }: { placement: "menu" | "settings" }) {
  const [open, setOpen] = useState(false);
  const [note, setNote] = useState("");
  const [sending, setSending] = useState(false);
  const [error, setError] = useState("");
  async function send() {
    setSending(true);
    setError("");
    try {
      const result = await sendReport(note);
      setNote("");
      setOpen(false);
      notifyNotification(result);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason || "Unable to send report"));
    } finally {
      setSending(false);
    }
  }
  const button = <button className={placement === "menu" ? "notification-report" : "settings-dev-apply"} disabled={sending} onClick={() => { setError(""); setOpen(true); }} type="button">Send report</button>;
  return <>
    {placement === "settings" ? <div className="settings-model-row settings-dev-header"><div className="settings-model-row-copy"><strong>Send report</strong><small>Send the latest error, warning, and info logs. A note is optional.</small>{error && !open ? <small className="settings-dev-error" role="alert">{error}</small> : null}</div>{button}</div> : button}
    {open ? <div className="report-backdrop" role="presentation"><section aria-labelledby="report-title" className="report-dialog" role="dialog"><h2 id="report-title">Send report</h2><p>Recent logs, errors shown in this window and daemon status are anonymized and sent. The note is optional and sent as you write it: add a contact if you want a reply.</p><textarea aria-label="Optional note" maxLength={500} onChange={event => setNote(event.target.value)} placeholder="Optional note" rows={4} value={note} /><div className="report-actions">{error ? <span role="alert">{error}</span> : <span />}<button disabled={sending} onClick={() => { if (!sending) setOpen(false); }} type="button">Cancel</button><button disabled={sending} onClick={() => void send()} type="button">{sending ? "Sending…" : "Send"}</button></div></section></div> : null}
  </>;
}
export function NotificationToasts() {
  const notifications = useNotifications();
  const { toasts } = notifications;
  useEffect(() => { void resendReports(); }, [notifications]);
  return <><div className="notification-toasts">{toasts.map((entry) => <NotificationToast entry={entry} key={entry.id} />)}</div><ProblemDialog /></>;
}
