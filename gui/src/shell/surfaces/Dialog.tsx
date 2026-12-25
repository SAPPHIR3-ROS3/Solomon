import { useEffect, useRef, useState, useSyncExternalStore, type KeyboardEvent } from "react";
import { createPortal } from "react-dom";
import { currentDialog, settleDialog, subscribeDialogs, type DialogRequest } from "./store";

export function DialogHost() {
  const request = useSyncExternalStore(subscribeDialogs, currentDialog);
  return request ? createPortal(<Dialog key={request.id} request={request} />, document.body) : null;
}

function Dialog({ request }: { request: DialogRequest }) {
  const isPrompt = request.kind === "prompt";
  const danger = request.kind === "confirm" && request.danger;
  const [value, setValue] = useState(isPrompt ? request.value ?? "" : "");
  const input = useRef<HTMLInputElement>(null);
  const cancelButton = useRef<HTMLButtonElement>(null);
  const confirmButton = useRef<HTMLButtonElement>(null);
  const cancel = () => settleDialog(request, null);

  useEffect(() => {
    const previous = document.activeElement;
    if (isPrompt) input.current?.select();
    else (danger ? cancelButton : confirmButton).current?.focus();
    return () => { if (previous instanceof HTMLElement && previous.isConnected) previous.focus({ preventScroll: true }); };
  }, []);

  function onKeyDown(event: KeyboardEvent<HTMLFormElement>) {
    event.stopPropagation();
    if (event.key === "Escape") {
      event.preventDefault();
      cancel();
    } else if (event.target instanceof HTMLButtonElement && (event.key === "ArrowLeft" || event.key === "ArrowRight")) {
      event.preventDefault();
      (event.key === "ArrowLeft" ? cancelButton : confirmButton).current?.focus();
    }
  }

  return (
    <div className="project-removal-dialog-backdrop surface-dialog-backdrop" onPointerDown={(event) => { if (event.target === event.currentTarget) cancel(); }} role="presentation">
      <form
        aria-describedby={isPrompt ? undefined : "surface-dialog-message"}
        aria-labelledby="surface-dialog-title"
        aria-modal="true"
        className="project-removal-dialog file-operation-dialog"
        onKeyDown={onKeyDown}
        onSubmit={(event) => { event.preventDefault(); settleDialog(request, value); }}
        role={isPrompt ? "dialog" : "alertdialog"}
      >
        {danger ? <div aria-hidden="true" className="project-removal-dialog-marker">!</div> : null}
        <h2 id="surface-dialog-title">{request.title}</h2>
        {request.kind === "prompt"
          ? <label className="surface-dialog-field">{request.label}<input onChange={(event) => setValue(event.target.value)} ref={input} type="text" value={value} /></label>
          : <p id="surface-dialog-message">{request.message}</p>}
        <div className="project-removal-dialog-actions">
          <button onClick={cancel} ref={cancelButton} type="button">Cancel</button>
          <button className={danger ? "is-danger" : undefined} disabled={isPrompt && !value.trim()} ref={confirmButton} type="submit">{request.confirmLabel}</button>
        </div>
      </form>
    </div>
  );
}
