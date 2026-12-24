import { announcedResetFromPayload, type AnnouncedReset } from "./announcedReset";
import { reportGUIError } from "../diagnostics";
import { normalizeReasoningEffort, reasoningFromPayload, type ReasoningCapability } from "./reasoning";
import { saveSelection, selectionRevision, selectionSince } from "./selection";
import { getJSON, jsonErrorMessage, readJSON, sendJSON } from "../platform";

const CURRENT_MODEL_CACHE_KEY = "solomon:current-model";
const MODEL_CATALOG_CACHE_KEY = "solomon:model-catalog";

let modelCatalogCache: ModelCatalog | null = readModelCatalogCache();
let modelCatalogCacheNeedsRefresh = Boolean(modelCatalogCache);
let modelCatalogRequest: Promise<ModelCatalog> | null = null;
let modelCatalogPrefetchStarted = false;
let modelCatalogController: AbortController | null = null;
let visibilityWriteQueue: Promise<void> = Promise.resolve();
let visibilityRevision = 0;
const visibilityEdits = new Map<string, ModelVisibility & { revision: number }>();

export const MODEL_CATALOG_CHANGED_EVENT = "solomon:model-catalog-changed";

export function invalidateModelCatalogCache(): void {
  modelCatalogCache = null;
  modelCatalogCacheNeedsRefresh = false;
}

export function getCachedCurrentModel(): ModelChoice | null {
  try {
    if (typeof window === "undefined") return null;
    const raw = window.localStorage.getItem(CURRENT_MODEL_CACHE_KEY);
    if (!raw) return null;
    const choice = modelChoiceFromPayload(JSON.parse(raw));
    return choice.provider && choice.model ? choice : null;
  } catch {
    return null;
  }
}

export function cacheCurrentModel(choice: ModelChoice): void {
  try {
    if (typeof window === "undefined" || !choice.provider || !choice.model) return;
    window.localStorage.setItem(CURRENT_MODEL_CACHE_KEY, JSON.stringify({
      model: choice.model,
      provider: choice.provider,
    }));
  } catch {
    // Local storage can be unavailable in private or restricted browser contexts.
  }
}

export function getCachedModelCatalog(): ModelCatalog | null {
  return modelCatalogCache ?? readModelCatalogCache();
}

export function prefetchModelCatalog(): void {
  if (modelCatalogPrefetchStarted) return;
  modelCatalogPrefetchStarted = true;
  void startModelCatalogRequest().catch(() => {
    // The first request is opportunistic; the model selector reports errors if
    // it still has no cached catalog when the user opens it.
  });
}


export type ModelChoice = {
	info?: ModelInfo;
  model: string;
  provider: string;
};

export type ModelInfo = {
  context: number;
  input: string[];
  output: number;
  outputs?: string[];
  name?: string;
};

export type ProviderCatalog = {
 reasoning?: Record<string, ReasoningCapability>;
  complete: boolean;
  disabled: string[];
  fastModels?: string[];
  thinkingModels?: string[];
  thinkingLevelModels?: string[];
  metadata: Record<string, ModelInfo>;
  models: string[];
  provider: string;
  supportsFastMode: boolean;
};

export type ModelCatalog = {
  current: ModelChoice;
  image?: ModelChoice;
  video?: ModelChoice;
  providers: ProviderCatalog[];
  recent: ModelChoice[];
};

export type QuotaBar = {
  availableResets?: number;
  detail?: string;
  expiresAt?: number;
  hidePercent?: boolean;
  label: string;
  percent: number;
  resetsAt?: number;
  windowSeconds?: number;
};

export type ProviderQuota = {
  announcedReset?: AnnouncedReset;
  bars: QuotaBar[];
  canRelogin: boolean;
  error: string;
  provider: string;
};

export async function consumeProviderReset(provider: string, idempotencyKey: string): Promise<string> {
  const response = await sendJSON("/__solomon/provider-quotas/reset", { provider, idempotencyKey }, { signal: AbortSignal.timeout(50000) });
  const payload = await response.json();
  if (!response.ok) throw new Error(payload.error || "Unable to use reset.");
  if (!["reset", "already_redeemed", "nothing_to_reset", "no_credit"].includes(payload.code)) throw new Error("Unexpected reset response.");
  return payload.code;
}

const PROVIDER_QUOTA_CACHE_KEY = "solomon:provider-quotas";
const quotaStampPattern = /(\d{4}-\d{2}-\d{2} \d{2}:\d{2})(?: \([^)]*\))?/g;

let providerQuotaCache: ProviderQuota[] | null | undefined;
let providerQuotaRequest: Promise<ProviderQuota[]> | null = null;

export function getCachedProviderQuotas(): ProviderQuota[] | null {
  if (providerQuotaCache === undefined) providerQuotaCache = readProviderQuotaCache();
  return providerQuotaCache;
}

export function prefetchProviderQuotas(): void {
  void fetchProviderQuotas().catch((error: unknown) => reportGUIError(error, "background-refresh"));
}

export async function fetchProviderQuotas(): Promise<ProviderQuota[]> {
  if (providerQuotaRequest) return providerQuotaRequest;
  providerQuotaRequest = requestProviderQuotas().finally(() => {
    providerQuotaRequest = null;
  });
  return providerQuotaRequest;
}

export function liveQuotaDetail(detail: string, now = Date.now()): string {
  return detail.replace(quotaStampPattern, (_match, stamp: string) => {
    const at = localStampMillis(stamp);
    if (!Number.isFinite(at)) return stamp;
    const seconds = Math.floor((at - now) / 1000);
    if (seconds <= 0) return stamp;
    return `${stamp} (${formatQuotaCountdown(seconds)})`;
  });
}

async function requestProviderQuotas(): Promise<ProviderQuota[]> {
  const quotas = providerQuotasFromPayload(await getJSON("/__solomon/provider-quotas", "Unable to load quotas", { cache: "no-store" }));
  providerQuotaCache = quotas;
  writeProviderQuotaCache(quotas);
  return quotas;
}

function providerQuotasFromPayload(payload: unknown): ProviderQuota[] {
  if (!payload || typeof payload !== "object" || !("providers" in payload) || !Array.isArray(payload.providers)) return [];
  return payload.providers.flatMap((entry: unknown) => {
    if (!entry || typeof entry !== "object" || !("provider" in entry) || typeof entry.provider !== "string") return [];
    const bars = "bars" in entry && Array.isArray(entry.bars)
      ? entry.bars.flatMap((bar: unknown) => {
          if (!bar || typeof bar !== "object" || !("label" in bar) || typeof bar.label !== "string") return [];
          const percent = "percent" in bar && typeof bar.percent === "number" ? Math.max(0, Math.min(100, bar.percent)) : 0;
          const detail = "detail" in bar && typeof bar.detail === "string" ? bar.detail : undefined;
          const hidePercent = "hidePercent" in bar && bar.hidePercent === true;
          const availableResets = "availableResets" in bar && typeof bar.availableResets === "number" ? Math.max(0, Math.floor(bar.availableResets)) : 0;
          const resetsAt = "resetsAt" in bar && typeof bar.resetsAt === "number" ? bar.resetsAt : undefined;
          const expiresAt = "expiresAt" in bar && typeof bar.expiresAt === "number" ? bar.expiresAt : undefined;
          const windowSeconds = "windowSeconds" in bar && typeof bar.windowSeconds === "number" ? bar.windowSeconds : undefined;
          return [{ detail, hidePercent, label: bar.label, percent, availableResets, expiresAt, resetsAt, windowSeconds }];
        })
      : [];
    return [{ announcedReset: "announcedReset" in entry ? announcedResetFromPayload(entry.announcedReset) : undefined, canRelogin: "canRelogin" in entry && entry.canRelogin === true, provider: entry.provider, error: "error" in entry && typeof entry.error === "string" ? entry.error : "", bars }];
  });
}

export function formatQuotaCountdown(seconds: number): string {
  if (seconds < 60) return `in ${seconds}s`;
  const minutesTotal = Math.floor(seconds / 60);
  if (minutesTotal < 60) return `in ${minutesTotal}m`;
  let hours = Math.floor(minutesTotal / 60);
  const minutes = minutesTotal % 60;
  if (hours >= 24) {
    const days = Math.floor(hours / 24);
    hours %= 24;
    if (hours === 0) return `in ${days}d`;
    return `in ${days}d ${hours}h`;
  }
  if (minutes === 0) return `in ${hours}h`;
  return `in ${hours}h ${minutes}m`;
}

function localStampMillis(stamp: string): number {
  const [date, time] = stamp.split(" ");
  const [year, month, day] = date.split("-").map(Number);
  const [hour, minute] = time.split(":").map(Number);
  return new Date(year, month - 1, day, hour, minute, 0, 0).getTime();
}

function readProviderQuotaCache(): ProviderQuota[] | null {
  try {
    if (typeof window === "undefined") return null;
    const raw = window.localStorage.getItem(PROVIDER_QUOTA_CACHE_KEY);
    if (!raw) return null;
    const quotas = providerQuotasFromPayload(JSON.parse(raw));
    return quotas.length ? quotas : null;
  } catch {
    return null;
  }
}

function writeProviderQuotaCache(quotas: ProviderQuota[]): void {
  try {
    if (typeof window !== "undefined") window.localStorage.setItem(PROVIDER_QUOTA_CACHE_KEY, JSON.stringify({ providers: quotas }));
  } catch {
    return;
  }
}

export type ConnectProviderRequest = {
  apiKey: string;
  baseURL: string;
  kind: number;
  name: string;
};

export type ModelVisibility = {
  enabled: boolean;
  model: string;
  provider: string;
};

export async function fetchModelCatalog(forceRefresh = false): Promise<ModelCatalog> {
  if (forceRefresh) {
    return startModelCatalogRequest(true);
  }
  if (modelCatalogRequest) return modelCatalogRequest;
  if (modelCatalogCache && !modelCatalogCacheNeedsRefresh) return modelCatalogCache;
  return startModelCatalogRequest();
}

function startModelCatalogRequest(forceRefresh = false): Promise<ModelCatalog> {
  if (modelCatalogRequest && !forceRefresh) return modelCatalogRequest;
  modelCatalogController?.abort();
  const controller = new AbortController();
  modelCatalogController = controller;
  const timeout = setTimeout(() => controller.abort(new Error("Model refresh timed out. Please try again.")), 75_000);
  const stale = modelCatalogCache;
  const startedAtRevision = visibilityRevision;
  const startedAtSelection = selectionRevision();
  modelCatalogRequest = (async () => {
    await visibilityWriteQueue;
    const endpoint = forceRefresh ? "/__solomon/models?refresh=1" : "/__solomon/models";
    return modelCatalogFromPayload(await getJSON(endpoint, "Unable to load models", { cache: "no-store", signal: controller.signal }));
  })()
    .then((catalog) => {
      if (modelCatalogController !== controller) return catalog;
      for (const edit of visibilityEdits.values()) {
        if (edit.revision > startedAtRevision) {
          catalog = withModelVisibility(catalog, edit.provider, edit.model, edit.enabled);
        }
      }
      catalog = { ...catalog, current: selectionSince(startedAtSelection).current ?? catalog.current };
      modelCatalogCache = catalog;
      modelCatalogCacheNeedsRefresh = false;
      cacheModelCatalog(catalog);
      if (catalog.current.provider && catalog.current.model) cacheCurrentModel(catalog.current);
      if (typeof window !== "undefined") window.dispatchEvent(new CustomEvent<ModelCatalog>(MODEL_CATALOG_CHANGED_EVENT, { detail: catalog }));
      return catalog;
    })
    .catch((reason: unknown) => {
      if (stale && !forceRefresh) return { ...stale, current: getCachedCurrentModel() ?? stale.current };
      throw reason;
    })
    .finally(() => {
      clearTimeout(timeout);
      if (modelCatalogController === controller) {
        modelCatalogRequest = null;
        modelCatalogController = null;
      }
    });
  return modelCatalogRequest;
}

export type SavedCurrentModel = ModelChoice & {
  fastMode?: boolean;
  reasoningEffort?: string;
};

export function saveCurrentModel(provider: string, model: string): Promise<SavedCurrentModel> {
  return saveSelection(() => persistCurrentModel(provider, model), (saved) => ({
    current: { provider: saved.provider, model: saved.model },
    fastMode: saved.fastMode,
    reasoningEffort: saved.reasoningEffort === undefined ? undefined : normalizeReasoningEffort(saved.reasoningEffort),
  }));
}

async function persistCurrentModel(provider: string, model: string): Promise<SavedCurrentModel> {
  const response = await sendJSON("/__solomon/current-model", { provider, model }, { method: "PUT", signal: AbortSignal.timeout(15_000) });
  if (!response.ok) {
    const detail = await response.text().catch(() => "");
    throw new Error(detail || `Unable to save model: ${response.status}`);
  }
  const saved = savedCurrentModelFromPayload(await readJSON(response, "Unable to save model"));
  invalidateModelCatalogCache();
  cacheCurrentModel(saved);
  return saved;
}

export type MediaModelType = "image" | "video";

export async function saveMediaModel(type: MediaModelType, provider: string, model: string): Promise<ModelChoice> {
  const response = await sendJSON(`/__solomon/${type}-model`, { provider, model }, { method: "PUT" });
  if (!response.ok) {
    const detail = await response.text().catch(() => "");
    throw new Error(detail || `Unable to save ${type} model: ${response.status}`);
  }
  const saved = modelChoiceFromPayload(await readJSON(response, `Unable to save ${type} model`));
  invalidateModelCatalogCache();
  return saved;
}

function withModelVisibility(catalog: ModelCatalog, provider: string, model: string, enabled: boolean): ModelCatalog {
  return {
    ...catalog,
    providers: catalog.providers.map((group) => {
      if (group.provider !== provider) return group;
      return { ...group, disabled: enabled
        ? group.disabled.filter((id) => id !== model)
        : group.disabled.includes(model) ? group.disabled : [...group.disabled, model] };
    }),
  };
}

export function cacheModelVisibility(provider: string, model: string, enabled: boolean): void {
  visibilityEdits.set(JSON.stringify([provider, model]), { provider, model, enabled, revision: ++visibilityRevision });
  if (!modelCatalogCache) return;
  modelCatalogCache = withModelVisibility(modelCatalogCache, provider, model, enabled);
  cacheModelCatalog(modelCatalogCache);
}

export function setModelEnabled(provider: string, model: string, enabled: boolean): Promise<ModelVisibility> {
  const result = visibilityWriteQueue.then(() => persistModelVisibility(provider, model, enabled));
  visibilityWriteQueue = result.then(() => undefined, () => undefined);
  return result;
}

async function persistModelVisibility(provider: string, model: string, enabled: boolean): Promise<ModelVisibility> {
  const response = await sendJSON("/__solomon/model-visibility", { enabled, model, provider }, {
    keepalive: true,
    signal: AbortSignal.timeout(15_000),
    method: "PUT",
  });
  if (!response.ok) {
    throw new Error((await jsonErrorMessage(response)) ?? "Unable to save model visibility");
  }
  const result = modelVisibilityFromPayload(await readJSON(response, "Unable to save model visibility"));
  if (result.provider !== provider || result.model !== model || result.enabled !== enabled) {
    throw new Error("Unable to verify model visibility update");
  }
  return result;
}

export async function connectProvider(request: ConnectProviderRequest): Promise<ModelChoice> {
  const response = await sendJSON("/__solomon/connect-provider", request);
  invalidateModelCatalogCache();
  if (!response.ok) {
    throw new Error((await jsonErrorMessage(response)) ?? "Unable to connect provider");
  }
  return modelChoiceFromPayload(await readJSON(response, "Unable to connect provider"));
}

function modelCatalogFromPayload(payload: unknown): ModelCatalog {
  if (!payload || typeof payload !== "object") {
    return { current: { provider: "", model: "" }, providers: [], recent: [] };
  }
  const current = "current" in payload ? modelChoiceFromPayload(payload.current) : { provider: "", model: "" };
  const providers = "providers" in payload && Array.isArray(payload.providers)
    ? payload.providers.flatMap((entry) => {
        if (!entry || typeof entry !== "object" || !("provider" in entry) || typeof entry.provider !== "string") return [];
        const models = "models" in entry && Array.isArray(entry.models)
          ? entry.models.filter((model: unknown): model is string => typeof model === "string" && Boolean(model.trim()))
          : [];
        const metadata = "metadata" in entry && entry.metadata && typeof entry.metadata === "object"
          ? Object.fromEntries(Object.entries(entry.metadata).flatMap(([id, info]) => {
              const parsed = modelInfoFromPayload(info);
              return parsed ? [[id, parsed]] : [];
            }))
          : {};
        const disabled = "disabled" in entry && Array.isArray(entry.disabled)
          ? entry.disabled.filter((model: unknown): model is string => typeof model === "string" && Boolean(model.trim()))
          : [];
        return [{
          provider: entry.provider,
          reasoning: reasoningFromPayload("reasoning" in entry ? entry.reasoning : undefined),
          models,
          metadata,
          complete: "complete" in entry ? Boolean(entry.complete) : false,
          disabled,
          supportsFastMode: "supportsFastMode" in entry && entry.supportsFastMode === true,
          fastModels: "fastModels" in entry && Array.isArray(entry.fastModels)
            ? entry.fastModels.filter((model: unknown): model is string => typeof model === "string" && Boolean(model.trim()))
            : undefined,
          thinkingModels: "thinkingModels" in entry && Array.isArray(entry.thinkingModels)
            ? entry.thinkingModels.filter((model: unknown): model is string => typeof model === "string" && Boolean(model.trim()))
            : undefined,
          thinkingLevelModels: "thinkingLevelModels" in entry && Array.isArray(entry.thinkingLevelModels)
            ? entry.thinkingLevelModels.filter((model: unknown): model is string => typeof model === "string" && Boolean(model.trim()))
            : undefined,
        }];
      })
    : [];
  const recent = "recent" in payload && Array.isArray(payload.recent)
    ? payload.recent.map(modelChoiceFromPayload).filter((entry) => entry.provider && entry.model)
    : [];
  const mediaChoice = (value: unknown): ModelChoice | undefined => {
    const choice = value ? modelChoiceFromPayload(value) : undefined;
    return choice?.provider && choice.model ? choice : undefined;
  };
  const image = "image" in payload ? mediaChoice(payload.image) : undefined;
  const video = "video" in payload ? mediaChoice(payload.video) : undefined;
  return { current, image, video, providers, recent };
}

function modelInfoFromPayload(payload: unknown): ModelInfo | undefined {
  if (!payload || typeof payload !== "object") return undefined;
  const context = "context" in payload && typeof payload.context === "number" ? payload.context : 0;
  const output = "output" in payload && typeof payload.output === "number" ? payload.output : 0;
  const input = "input" in payload && Array.isArray(payload.input)
    ? payload.input.filter((mode): mode is string => typeof mode === "string" && Boolean(mode.trim()))
    : [];
  const outputs = "outputs" in payload && Array.isArray(payload.outputs)
    ? payload.outputs.filter((mode): mode is string => typeof mode === "string" && Boolean(mode.trim()))
    : [];
  if (!context && !output && !input.length && !outputs.length) return undefined;
  const name = "name" in payload && typeof payload.name === "string" ? payload.name.trim() || undefined : undefined;
  return { context, input, output, outputs, name };
}

function savedCurrentModelFromPayload(payload: unknown): SavedCurrentModel {
  const choice = modelChoiceFromPayload(payload);
  if (!payload || typeof payload !== "object") return choice;
  const record = payload as Record<string, unknown>;
  return {
    ...choice,
    fastMode: typeof record.fastMode === "boolean" ? record.fastMode : undefined,
    reasoningEffort: typeof record.reasoningEffort === "string" ? record.reasoningEffort : undefined,
  };
}

function modelChoiceFromPayload(payload: unknown): ModelChoice {
  if (!payload || typeof payload !== "object") return { provider: "", model: "" };
  return {
    provider: "provider" in payload && typeof payload.provider === "string" ? payload.provider.trim() : "",
    model: "model" in payload && typeof payload.model === "string" ? payload.model.trim() : "",
  };
}

function modelVisibilityFromPayload(payload: unknown): ModelVisibility {
  if (!payload || typeof payload !== "object") return { enabled: false, model: "", provider: "" };
  const record = payload as Record<string, unknown>;
  return {
    enabled: typeof record.enabled === "boolean" ? record.enabled : typeof record.Enabled === "boolean" ? record.Enabled : false,
    model: typeof record.model === "string" ? record.model.trim() : typeof record.Model === "string" ? record.Model.trim() : "",
    provider: typeof record.provider === "string" ? record.provider.trim() : typeof record.Provider === "string" ? record.Provider.trim() : "",
  };
}


function cacheModelCatalog(catalog: ModelCatalog): void {
  try {
    if (typeof window !== "undefined") window.localStorage.setItem(MODEL_CATALOG_CACHE_KEY, JSON.stringify(catalog));
  } catch {
    // The cache is only an optimization; storage quotas and restrictions are safe to ignore.
  }
}

function readModelCatalogCache(): ModelCatalog | null {
  try {
    if (typeof window === "undefined") return null;
    const raw = window.localStorage.getItem(MODEL_CATALOG_CACHE_KEY);
    if (!raw) return null;
    const payload: unknown = JSON.parse(raw);
    if (!payload || typeof payload !== "object" || !("providers" in payload) || !Array.isArray(payload.providers)) return null;
    return modelCatalogFromPayload(payload);
  } catch {
    return null;
  }
}
