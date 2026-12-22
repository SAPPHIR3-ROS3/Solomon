import { useEffect, useId, useState } from "react";
import { InputModeIcons, ProviderIcon } from "../../home/ModelControl";
import { modelLabel } from "../../projects/modelLabels";
import type { ProviderCatalog } from "../../projects/models";
import { CheckIcon, DisclosureIcon } from "../ModelIcons";

type ProviderModelsProps = {
  isBusy: boolean;
  onSelect: (model: string) => void;
  onToggle: (model: string, enabled: boolean) => void;
  provider: ProviderCatalog;
  query: string;
  savingModel?: string;
  selectedModel?: string;
};

export function ProviderModels({ isBusy, onSelect, onToggle, provider, query, savingModel, selectedModel }: ProviderModelsProps) {
  const [isOpen, setIsOpen] = useState(true);
  const listId = useId();
  const hidden = new Set(provider.disabled ?? []);
  const enabledModels = provider.models.filter((model) => !hidden.has(model));
  const disabledModels = provider.models.filter((model) => hidden.has(model));

  useEffect(() => {
    if (query.trim()) setIsOpen(true);
  }, [query]);

  const row = (model: string, enabled: boolean) => (
    <ModelRow
      enabled={enabled}
      inputs={provider.metadata[model]?.input ?? []}
      isBusy={isBusy}
      isSaving={savingModel === model}
      isSelected={selectedModel === model}
      key={model}
      label={modelLabel(model, provider.metadata[model]?.name)}
      onSelect={() => onSelect(model)}
      onToggle={() => onToggle(model, !enabled)}
    />
  );

  return (
    <section aria-label={provider.provider} className="settings-model-provider-group">
      <h3 className="settings-model-provider-heading">
        <button aria-controls={listId} aria-expanded={isOpen} onClick={() => setIsOpen((open) => !open)} type="button">
          <span className="settings-model-provider-heading-main">
            <span className="settings-model-provider-heading-icon"><ProviderIcon provider={provider.provider} /></span>
            <span className="settings-model-provider-heading-name">{provider.provider}</span>
          </span>
          <span className="settings-model-provider-heading-meta">
            <small>{provider.models.length} {provider.models.length === 1 ? "model" : "models"}</small>
            <DisclosureIcon open={isOpen} />
          </span>
        </button>
      </h3>
      <div className="settings-model-provider-list" hidden={!isOpen} id={listId}>
        {enabledModels.map((model) => row(model, true))}
        {disabledModels.length ? (
          <section aria-label={`Disabled ${provider.provider} models`} className="settings-model-disabled-group">
            <h4 className="settings-model-disabled-heading">Disabled</h4>
            {disabledModels.map((model) => row(model, false))}
          </section>
        ) : null}
      </div>
    </section>
  );
}

type ModelRowProps = {
  enabled: boolean;
  inputs: string[];
  isBusy: boolean;
  isSaving: boolean;
  isSelected: boolean;
  label: string;
  onSelect: () => void;
  onToggle: () => void;
};

function ModelRow({ enabled, inputs, isBusy, isSaving, isSelected, label, onSelect, onToggle }: ModelRowProps) {
  return (
    <div className={"settings-model-row" + (isSelected ? " is-current" : "")}>
      <button aria-current={isSelected ? "true" : undefined} className="settings-model-select" disabled={isBusy} onClick={onSelect} type="button">
        <span className="settings-model-row-copy">
          <span className="settings-model-row-title">
            <strong>{label}</strong>
            <InputModeIcons modes={inputs} />
          </span>
        </span>
        {isSaving ? <span className="settings-model-saving">Saving…</span> : isSelected ? <CheckIcon /> : null}
      </button>
      <button
        aria-checked={enabled}
        aria-label={`${enabled ? "Hide" : "Show"} ${label} in the chat model selector`}
        className={`settings-model-toggle${enabled ? " is-enabled" : ""}`}
        onClick={onToggle}
        role="switch"
        type="button"
      >
        <span aria-hidden="true" />
      </button>
    </div>
  );
}
