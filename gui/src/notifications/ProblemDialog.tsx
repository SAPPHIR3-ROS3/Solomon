import { useEffect, useRef, useState } from "react";
import { sendReport } from "./report";
import { dismissProblem, notifyNotification, useNotifications, type Notification } from "./store";

function ProblemContent({ problem }: { problem: Notification }) {
  const [sending, setSending] = useState(false);
  const [error, setError] = useState("");
  const cancel = useRef<HTMLButtonElement>(null);
  useEffect(() => { cancel.current?.focus(); }, []);
  useEffect(() => {
    function escape(event: KeyboardEvent) { if (event.key === "Escape" && !sending) dismissProblem(); }
    document.addEventListener("keydown", escape);
    return () => document.removeEventListener("keydown", escape);
  }, [sending]);
  async function send() {
    setSending(true);
    setError("");
    try {
      const result = await sendReport(`Automatic diagnosis: ${problem.message}`.slice(0, 500));
      dismissProblem();
      notifyNotification(result);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason || "Unable to send report"));
      setSending(false);
    }
  }
  return <div className="report-backdrop" role="presentation"><section aria-describedby="problem-message" aria-labelledby="problem-title" aria-modal="true" className="report-dialog" role="alertdialog"><h2 id="problem-title">Something went wrong</h2><p id="problem-message">{problem.message}</p><p>Solomon could not fix this by itself. The report contains this message, anonymized recent logs and the daemon status.</p><div className="report-actions">{error ? <span role="alert">{error}</span> : <span />}<button disabled={sending} onClick={dismissProblem} ref={cancel} type="button">Cancel</button><button disabled={sending} onClick={() => void send()} type="button">{sending ? "Sending…" : "Send report"}</button></div></section></div>;
}

export function ProblemDialog() {
  const { problem } = useNotifications();
  return problem ? <ProblemContent key={problem.id} problem={problem} /> : null;
}
