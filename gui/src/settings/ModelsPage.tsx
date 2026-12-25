import { reportGUIError } from "../diagnostics";
import { PlusIcon, RefreshIcon, CloseIcon } from "./ModelIcons";
import { ProviderRow } from "./ProviderRow";
import { disconnectProvider } from "../projects/disconnect";
import { useEffect, useState } from "react";
import { Select } from "../Select";
import { confirmDialog } from "../shell/surfaces/store";
import {
  cacheModelVisibility,
  connectProvider,
  fetchModelCatalog,
  fetchProviderQuotas,
  getCachedModelCatalog,
  getCachedProviderQuotas,
  saveCurrentModel,
  saveMediaModel,
  setModelEnabled,
  type ModelCatalog,
  type ProviderQuota,
} from "../projects/projects";
import { TaskModels, type SavingModel, type SelectableType } from "./models/TaskModels";

type ProviderKind = 1 | 2 | 3 | 4 | 5 | 6;

type ModelsPageState = {
  catalog: ModelCatalog;
  error: string;
  loading: boolean;
  quotas: ProviderQuota[];
};

const providerKinds: Array<{ kind: ProviderKind; label: string }> = [
  { kind: 1, label: "ChatGPT Sub (browser sign-in)" },
  { kind: 2, label: "OpenAI Compatible API" },
  { kind: 3, label: "Anthropic Compatible API" },
  { kind: 4, label: "Claude Sub (browser sign-in)" },
  { kind: 5, label: "Cursor Sub (browser sign-in)" },
  { kind: 6, label: "Cursor API (API key)" },
];

const emptyCatalog: ModelCatalog = {
  current: { model: "", provider: "" },
  providers: [],
  recent: [],
};

function catalogWithModelVisibility(catalog: ModelCatalog, provider: string, model: string, enabled: boolean): ModelCatalog {
  return {
    ...catalog,
    providers: catalog.providers.map((group) => {
      if (group.provider !== provider) return group;
      const disabled = group.disabled ?? [];
      return {
        ...group,
        disabled: enabled
          ? disabled.filter((id) => id !== model)
          : disabled.includes(model) ? disabled : [...disabled, model],
      };
    }),
  };
}

export function ModelsPage() {
  const [state, setState] = useState<ModelsPageState>(() => ({ catalog: getCachedModelCatalog() ?? emptyCatalog, error: "", loading: true, quotas: getCachedProviderQuotas() ?? [] }));
  const [connectedProvider, setConnectedProvider] = useState("");
  const [isAddingProvider, setIsAddingProvider] = useState(false);
  const [refreshedAt, setRefreshedAt] = useState("");
  const [savingModel, setSavingModel] = useState<SavingModel>();
  const [reloginProvider, setReloginProvider] = useState("");
  const [quotaNow, setQuotaNow] = useState(Date.now);

  useEffect(() => {
    const timer = window.setInterval(() => setQuotaNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, []);

  useEffect(() => {
    let active = true;
    const timer = window.setInterval(() => {
      void fetchProviderQuotas().then((quotas) => {
        if (active) setState((current) => ({ ...current, quotas }));
      }).catch((error: unknown) => reportGUIError(error, "background-refresh"));
    }, 2 * 60 * 1000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, []);

  async function loadCatalog(forceRefresh = false) {
    setState((current) => ({ ...current, error: "", loading: true }));
    void fetchProviderQuotas().then((quotas) => setState((current) => ({ ...current, quotas }))).catch((error: unknown) => reportGUIError(error, "background-refresh"));
    try {
      const catalog = await fetchModelCatalog(forceRefresh);
      const unavailable = forceRefresh ? catalog.providers.filter((provider) => !provider.complete) : [];
      const error = unavailable.length
        ? `Unable to refresh models for: ${unavailable.map((provider) => provider.provider).join(", ")}. Showing saved models for these providers.`
        : "";
      setState((current) => ({ ...current, catalog, error, loading: false }));
      if (forceRefresh) setRefreshedAt(error ? "" : new Date().toLocaleTimeString());
    } catch (error) {
      setState((current) => ({
        ...current,
        error: error instanceof Error ? error.message : "Unable to load models.",
        loading: false,
      }));
    }
  }

  useEffect(() => {
    void loadCatalog();
  }, []);

  async function selectModel(type: SelectableType, provider: string, model: string) {
    const slot = type === "text" ? "current" : type;
    if (type === "text" && state.catalog.current.provider === provider && state.catalog.current.model === model) return;
    setSavingModel({ type, provider, model });
    try {
      const saved = type === "text" ? await saveCurrentModel(provider, model) : await saveMediaModel(type, provider, model);
      setState((previous) => ({ ...previous, error: "", catalog: { ...previous.catalog, [slot]: saved } }));
    } catch (error) {
      setState((previous) => ({ ...previous, error: error instanceof Error ? error.message : "Unable to save model." }));
    } finally {
      setSavingModel(undefined);
    }
  }

  function toggleModel(provider: string, model: string, enabled: boolean) {
    setState((previous) => ({
      ...previous,
      error: "",
      catalog: catalogWithModelVisibility(previous.catalog, provider, model, enabled),
    }));
    cacheModelVisibility(provider, model, enabled);
    void setModelEnabled(provider, model, enabled).catch((error: unknown) => {
      setState((previous) => ({
        ...previous,
        error: error instanceof Error ? error.message : "Unable to save model visibility.",
      }));
    });
  }

  async function reloginProviderAccount(provider: string) {
    const kind = reloginKind(provider);
    if (!kind) return;
    setReloginProvider(provider);
    setState((current) => ({ ...current, error: "" }));
    try {
      await connectProvider({ apiKey: "", baseURL: "", kind, name: provider });
      await loadCatalog(true);
    } catch (error) {
      setState((current) => ({
        ...current,
        error: error instanceof Error ? error.message : "Unable to sign in again.",
        loading: false,
      }));
    } finally {
      setReloginProvider("");
    }
  }

  async function addProvider(request: { apiKey: string; baseURL: string; kind: ProviderKind; name: string }) {
    setState((current) => ({ ...current, error: "", loading: true }));
    try {
      await connectProvider(request);
      setConnectedProvider(request.kind === 6 ? request.name || "Cursor API" : "");
      setIsAddingProvider(false);
      await loadCatalog(true);
    } catch (error) {
      setState((current) => ({
        ...current,
        error: error instanceof Error ? error.message : "Unable to connect provider.",
        loading: false,
      }));
    }
  }

  return (
    <section aria-label="Models" className="settings-models">
      <header className="settings-models-header">
        <h1>Models</h1>
      </header>

      <div className="settings-models-content">
        <section aria-labelledby="settings-add-provider-title" className="settings-models-panel settings-models-add-panel">
          <div className="settings-models-panel-heading">
            <div>
              <h2 id="settings-add-provider-title">Add provider</h2>
              <p>Connect another provider to use its models in Solomon.</p>
              {connectedProvider ? <p role="status">{connectedProvider} added.</p> : null}
            </div>
            <button className="settings-models-add-provider" onClick={() => { setConnectedProvider(""); setIsAddingProvider(true); }} type="button">
              <PlusIcon />
              <span>Add provider</span>
            </button>
          </div>
        </section>

        <section aria-labelledby="settings-providers-title" className="settings-models-panel">
          <div className="settings-models-panel-heading">
            <div>
              <h2 id="settings-providers-title">Providers</h2>
              <p>Manage the providers configured in Solomon.</p>
              <p role="status" aria-live="polite">
                {state.loading ? "Refreshing providers…" : refreshedAt ? `Providers updated at ${refreshedAt}` : ""}
              </p>
            </div>
            <button aria-label="Refresh providers" title="Retry provider connections" className="settings-models-refresh" disabled={state.loading} onClick={() => void loadCatalog(true)} type="button">
              <RefreshIcon />
            </button>
          </div>

          <div className="settings-provider-list">
            {state.catalog.providers.map((provider) => (
              <ProviderRow
                key={provider.provider}
                onRemove={async () => {
                  if (!await confirmDialog({ title: "Remove this provider?", message: `This removes ${provider.provider} and its saved credentials.`, confirmLabel: "Remove", danger: true })) return;
                  void disconnectProvider(provider.provider).then(() => loadCatalog(true)).catch((error) => setState(current => ({ ...current, error: String(error) })));
                }}
                onRelogin={() => void reloginProviderAccount(provider.provider)}
                provider={provider}
                quota={state.quotas.find((entry) => entry.provider === provider.provider)}
                quotaNow={quotaNow}
                onQuotaUpdated={(quotas) => setState(current => ({ ...current, quotas }))}
                reloginBusy={reloginProvider === provider.provider}
              />
            ))}
            {!state.catalog.providers.length && !state.loading ? <p className="settings-models-empty">No providers configured.</p> : null}
          </div>
        </section>

        <TaskModels
          catalog={state.catalog}
          loading={state.loading}
          onRefresh={() => void loadCatalog(true)}
          onSelect={(type, provider, model) => void selectModel(type, provider, model)}
          onToggle={toggleModel}
          refreshedAt={refreshedAt}
          saving={savingModel}
        />

        {state.error ? <p className="settings-models-error" role="alert">{state.error}</p> : null}
      </div>

      {isAddingProvider ? <AddProviderModal error={state.error} onClose={() => setIsAddingProvider(false)} onSubmit={addProvider} /> : null}
    </section>
  );
}

export type AddProviderRequest = { apiKey: string; baseURL: string; kind: ProviderKind; name: string };

export function AddProviderModal({ error, onClose, onSubmit }: { error?: string; onClose: () => void; onSubmit: (request: AddProviderRequest) => void }) {
  useEffect(() => {
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    document.addEventListener("keydown", closeOnEscape);
    return () => document.removeEventListener("keydown", closeOnEscape);
  }, [onClose]);

  return (
    <div className="settings-provider-modal-backdrop is-viewport" onClick={onClose}>
      <section aria-labelledby="settings-provider-modal-title" aria-modal="true" className="settings-provider-modal" onClick={(event) => event.stopPropagation()} role="dialog">
        <header className="settings-provider-modal-header">
          <h2 id="settings-provider-modal-title">Add provider</h2>
          <button aria-label="Close add provider" className="settings-provider-modal-close" onClick={onClose} type="button">
            <CloseIcon />
          </button>
        </header>
        <ProviderForm onCancel={onClose} onSubmit={onSubmit} />
        {error ? <p className="settings-models-error" role="alert">{error}</p> : null}
      </section>
    </div>
  );
}

function ProviderForm({ onCancel, onSubmit }: { onCancel: () => void; onSubmit: (request: AddProviderRequest) => void }) {
  const [step, setStep] = useState<1 | 2>(1);
  const [kind, setKind] = useState<ProviderKind>(2);
  const [name, setName] = useState("");
  const [baseURL, setBaseURL] = useState("");
  const [apiKey, setAPIKey] = useState("");
  const needsName = kind === 2 || kind === 3 || kind === 6;
  const needsAPIFields = kind === 2 || kind === 3;
  const needsAPIKey = needsAPIFields || kind === 6;

  return (
    <form className="settings-provider-form" onSubmit={(event) => {
      event.preventDefault();
      if (step === 1) {
        setStep(2);
        return;
      }
      onSubmit({ apiKey: apiKey.trim(), baseURL: baseURL.trim(), kind, name: name.trim() });
    }}>
      <p className="settings-provider-step">Step {step} of 2</p>
      {step === 1 ? (
        <>
          <label>
            <span>Provider type</span>
            <Select label="Provider type" value={String(kind)} onChange={(value) => setKind(Number(value) as ProviderKind)} options={providerKinds.map((provider) => ({ value: String(provider.kind), label: provider.label }))} />
          </label>
          {needsName ? <label><span>Display name</span><input onChange={(event) => setName(event.target.value)} placeholder={kind === 6 ? "Cursor API" : "My provider"} required={kind !== 6} value={name} /></label> : null}
        </>
      ) : (
        <>
          {needsAPIFields ? <label><span>Base URL or IP:port</span><input onChange={(event) => setBaseURL(event.target.value)} placeholder="https://api.example.com/v1 or 192.168.1.20:1234" required type="text" autoCapitalize="none" spellCheck={false} value={baseURL} /></label> : null}
          {needsAPIFields ? <p className="settings-provider-form-note">IP addresses and host:port use HTTP by default. Include https:// to use HTTPS.</p> : null}
          {needsAPIKey ? <label><span>API key</span><input onChange={(event) => setAPIKey(event.target.value)} placeholder="Enter API key" required type="password" value={apiKey} /></label> : null}
          {(kind === 1 || kind === 4 || kind === 5) ? <p className="settings-provider-form-note">Solomon will open the provider sign-in flow in your browser.</p> : null}
        </>
      )}
      <div className="settings-provider-form-actions">
        {step === 1 ? <button className="settings-provider-cancel" onClick={onCancel} type="button">Cancel</button> : <button className="settings-provider-cancel" onClick={() => setStep(1)} type="button">Back</button>}
        <button className="settings-provider-submit" type="submit">{step === 1 ? "Continue" : "Connect provider"}</button>
      </div>
    </form>
  );
}

export function reloginKind(provider: string): ProviderKind | 0 {
  if (provider === "ChatGPT Sub") return 1;
  if (provider === "Claude Sub") return 4;
	if (provider === "Cursor Sub") return 5;
  return 0;
}
