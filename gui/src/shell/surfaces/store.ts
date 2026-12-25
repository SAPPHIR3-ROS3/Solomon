export type ConfirmOptions = { title: string; message: string; confirmLabel: string; danger?: boolean };
export type PromptOptions = { title: string; label: string; value?: string; confirmLabel: string };

export type DialogRequest = { id: number } & (
  | ({ kind: "confirm"; resolve: (confirmed: boolean) => void } & ConfirmOptions)
  | ({ kind: "prompt"; resolve: (value: string | null) => void } & PromptOptions)
);

let nextID = 0;
let requests: DialogRequest[] = [];
const listeners = new Set<() => void>();

function update(next: DialogRequest[]) {
  requests = next;
  listeners.forEach((listener) => listener());
}

export function subscribeDialogs(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

export function currentDialog(): DialogRequest | undefined {
  return requests[0];
}

export function settleDialog(request: DialogRequest, value: string | null) {
  if (!requests.includes(request)) return;
  update(requests.filter((entry) => entry !== request));
  if (request.kind === "confirm") request.resolve(value !== null);
  else request.resolve(value);
}

export function confirmDialog(options: ConfirmOptions): Promise<boolean> {
  return new Promise((resolve) => update([...requests, { ...options, id: ++nextID, kind: "confirm", resolve }]));
}

export function promptDialog(options: PromptOptions): Promise<string | null> {
  return new Promise((resolve) => update([...requests, { ...options, id: ++nextID, kind: "prompt", resolve }]));
}
