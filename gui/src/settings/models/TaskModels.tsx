import { useMemo, useState } from "react";
import { modelOutputTypes, modelTypes, upcomingNotice, type ModelType } from "../../home/modelTypes";
import { modelLabel } from "../../projects/modelLabels";
import type { MediaModelType, ModelCatalog } from "../../projects/models";
import { RefreshIcon, SearchIcon } from "../ModelIcons";
import { ProviderModels } from "./ProviderModels";
import "./types.css";

export type SelectableType = "text" | MediaModelType;

export type SavingModel = { type: SelectableType; provider: string; model: string };

type TaskModelsProps = {
  catalog: ModelCatalog;
  loading: boolean;
  onRefresh: () => void;
  onSelect: (type: SelectableType, provider: string, model: string) => void;
  onToggle: (provider: string, model: string, enabled: boolean) => void;
  refreshedAt: string;
  saving?: SavingModel;
};

export function TaskModels({ catalog, loading, onRefresh, onSelect, onToggle, refreshedAt, saving }: TaskModelsProps) {
  const [query, setQuery] = useState("");
  const [activeType, setActiveType] = useState<ModelType>("text");
  const [upcomingType, setUpcomingType] = useState<ModelType>();
  const needle = query.trim().toLocaleLowerCase();

  const sections = useMemo(() => modelTypes.filter((type) => !type.upcoming).map((type) => ({
    type,
    total: catalog.providers.reduce((sum, provider) => sum + provider.models.filter((model) => modelOutputTypes(provider.metadata[model]).includes(type.id)).length, 0),
    providers: catalog.providers.map((provider) => ({
      ...provider,
      models: provider.models.filter((model) => modelOutputTypes(provider.metadata[model]).includes(type.id)
        && (!needle || modelMatchesQuery(provider.provider, model, needle, provider.metadata[model]?.name))),
    })).filter((provider) => provider.models.length > 0),
  })).filter((section) => section.total > 0), [catalog.providers, needle]);

  const chosen = sections.find((section) => section.type.id === activeType);
  const shown = chosen?.providers.length ? chosen : sections.find((section) => section.providers.length > 0) ?? chosen ?? sections[0];
  const shownType = shown?.type.id;
  const selectable: SelectableType = shownType === "image" || shownType === "video" ? shownType : "text";
  const selected = selectable === "text" ? catalog.current : catalog[selectable];

  return (
    <section aria-labelledby="settings-task-models-title" className="settings-models-panel settings-task-models-panel">
      <div className="settings-models-panel-heading">
        <div>
          <h2 id="settings-task-models-title">Task models</h2>
          <p>Choose the model Solomon uses for each type of output.</p>
          <p role="status" aria-live="polite">
            {loading ? "Refreshing models…" : refreshedAt ? `Models updated at ${refreshedAt}` : ""}
          </p>
        </div>
        <button aria-label="Refresh models" className="settings-models-refresh" disabled={loading} onClick={onRefresh} type="button">
          <RefreshIcon />
        </button>
      </div>

      <label className="settings-models-search">
        <SearchIcon />
        <input aria-label="Search models" onChange={(event) => { setUpcomingType(undefined); setQuery(event.target.value); }} placeholder="Add or search model" type="search" value={query} />
      </label>

      {sections.length ? (
        <div aria-label="Model output types" className="settings-model-types" role="group">
          {sections.map(({ providers, type }) => {
            const count = providers.reduce((sum, provider) => sum + provider.models.length, 0);
            return (
              <button aria-pressed={type.id === shownType} disabled={!count} key={type.id} onClick={() => { setUpcomingType(undefined); setActiveType(type.id); }} type="button">
                <svg aria-hidden="true" viewBox="0 0 24 24">{type.icon}</svg>
                <span>{type.label}</span>
                <small>{count}</small>
              </button>
            );
          })}
          {modelTypes.filter((type) => type.upcoming).map((type) => (
            <button aria-disabled="true" aria-label={`${type.label}, coming soon`} key={type.id} onClick={() => setUpcomingType(type.id)} title={upcomingNotice(type.id)} type="button">
              <svg aria-hidden="true" viewBox="0 0 24 24">{type.icon}</svg>
              <span>{type.label}</span>
            </button>
          ))}
        </div>
      ) : null}
      {upcomingType ? <p className="settings-model-types-notice" role="status">{upcomingNotice(upcomingType)}</p> : null}

      <div className="settings-model-list">
        {shown?.providers.map((provider) => (
          <ProviderModels
            isBusy={Boolean(saving)}
            key={`${shownType}:${provider.provider}`}
            onSelect={(model) => onSelect(selectable, provider.provider, model)}
            onToggle={(model, enabled) => onToggle(provider.provider, model, enabled)}
            provider={provider}
            query={query}
            savingModel={saving?.type === selectable && saving?.provider === provider.provider ? saving.model : undefined}
            selectedModel={selected?.provider === provider.provider ? selected.model : undefined}
          />
        ))}
        {!shown?.providers.length && !loading ? <p className="settings-models-empty">No models match your search.</p> : null}
        {loading ? <p className="settings-models-empty">Loading models…</p> : null}
      </div>
    </section>
  );
}

function modelMatchesQuery(provider: string, model: string, needle: string, name?: string): boolean {
  const haystack = (provider + " " + model + " " + modelLabel(model, name)).toLocaleLowerCase();
  if (haystack.includes(needle)) return true;
  const compactNeedle = needle.replace(/[.-]/g, "");
  const compactHaystack = haystack.replace(/[.-]/g, "");
  return compactNeedle.length > 0 && compactHaystack.includes(compactNeedle);
}
