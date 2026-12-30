import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import { serverEndpoint } from "../platform";
import { usePendingRequest } from "./usePendingRequest";
import "./webApproval.css";
import "./secretRequest.css";

const secretRequestPath = "/__solomon/secret-requests";
const localHosts = ["localhost", "127.0.0.1", "[::1]"];

type SecretRequest = { id: string; label: string; reason: string; background?: boolean };
type SecretAnswer = { value: string } | { decline: true };

export function SecretRequestCard({ projectID, chatID, running }: {
  projectID: string;
  chatID: string;
  running: boolean;
}) {
  const { request, answer } = usePendingRequest<SecretRequest>(secretRequestPath, projectID, chatID, running);
  return request ? (
    <SecretPrompt key={request.id} request={request}
      onAnswer={(value) => answer({ id: request.id, ...value }, "Could not send the secret.")} />
  ) : null;
}

function SecretPrompt({ request, onAnswer }: { request: SecretRequest; onAnswer: (answer: SecretAnswer) => Promise<void> }) {
  const inputID = useId();
  const input = useRef<HTMLInputElement>(null);
  const [isEmpty, setIsEmpty] = useState(true);
  const [isSending, setIsSending] = useState(false);
  const [isExposed, setIsExposed] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    let isCurrent = true;
    void serverEndpoint(secretRequestPath).then((path) => {
      const { hostname, protocol } = new URL(path, window.location.href);
      if (isCurrent) setIsExposed(protocol === "http:" && !localHosts.includes(hostname));
    }).catch(() => {});
    return () => { isCurrent = false; };
  }, []);

  async function send(answer: SecretAnswer) {
    setIsSending(true);
    setError("");
    try { await onAnswer(answer); }
    catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
      setIsSending(false);
    }
  }
  function submit(event: FormEvent) {
    event.preventDefault();
    const value = input.current?.value;
    if (!value || isSending) return;
    void send({ value });
  }
  return (
    <section className="chat-rate-limit-resume-card web-approval secret-request" aria-label="Secret request">
      <span className="web-approval-intent">{request.reason}</span>
      <form onSubmit={submit} data-text-history="local">
        <label htmlFor={inputID}>{request.label}</label>
        <input ref={input} id={inputID} type="password" autoComplete="off" autoCapitalize="off" autoCorrect="off" spellCheck={false}
          disabled={isSending} onChange={(event) => setIsEmpty(event.target.value === "")} />
        <span className="secret-request-note">The model never sees it. Solomon keeps it in memory for one hour.</span>
        {isExposed && <span className="secret-request-warning">This connection is not encrypted: others on the network could read it.</span>}
        <div className="web-approval-actions">
          <button type="submit" className="chat-rate-limit-resume-button" disabled={isSending || isEmpty}>Send</button>
          <button type="button" className="chat-rate-limit-resume-button" data-action="deny" disabled={isSending}
            onClick={() => void send({ decline: true })}>Decline</button>
          {request.background && <span className="web-approval-background">In background</span>}
        </div>
      </form>
      {error && <span role="alert">{error}</span>}
    </section>
  );
}
