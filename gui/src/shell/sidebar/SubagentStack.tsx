import { ProviderIcon } from "../../home/ProviderIcon";

const MAX_ICONS = 4;

export function SubagentStack({ providers }: { providers: string[] }) {
  if (!providers.length) return null;
  const isCounted = providers.length > MAX_ICONS;
  const label = `${providers.length} active subagent${providers.length === 1 ? "" : "s"}`;
  return (
    <span aria-label={label} className="side-panel-chat-subagents" role="img" title={label}>
      {(isCounted ? providers.slice(0, 1) : providers).map((provider, index) => <i key={index}><ProviderIcon provider={provider} /></i>)}
      {isCounted ? <b>{providers.length}</b> : null}
    </span>
  );
}
