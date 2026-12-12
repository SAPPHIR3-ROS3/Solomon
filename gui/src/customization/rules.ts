import { getJSON, postJSON, serverEndpoint } from "../platform";

export type GlobalAgents = { path: string; content: string };

export async function fetchGlobalAgents(signal?: AbortSignal): Promise<GlobalAgents> {
  return globalAgentsFromPayload(await getJSON("/__solomon/globalAgents", "Unable to load global instructions", { cache: "no-store", signal }));
}

export async function updateGlobalAgents(content: string): Promise<GlobalAgents> {
  return globalAgentsFromPayload(await postJSON("/__solomon/globalAgents", { content }, "Unable to save global instructions"));
}

function globalAgentsFromPayload(payload: unknown): GlobalAgents {
  if (payload && typeof payload === "object" && "globalAgents" in payload) {
    const item = payload.globalAgents;
    if (item && typeof item === "object" && "path" in item && typeof item.path === "string" && "content" in item && typeof item.content === "string") {
      return { path: item.path, content: item.content };
    }
  }
  throw new Error("Invalid global instructions response");
}

export type CustomizationRule = {
  enabled?: boolean;
  id: number;
  text: string;
};

export type CustomizationCatalogItem = {
  disabled?: boolean;
  badge?: string;
  detail: string;
  id: string;
  scores?: SubagentScore[];
  title: string;
};

export type SubagentScore = {
  id: string;
  label: string;
  value: number;
};

export type RolesTableCharacteristic = {
  id: string;
  label: string;
};

export type RolesTable = {
  catalog: RolesTableCharacteristic[];
  characteristics: string[];
  max: number;
};

export async function fetchCustomizationRules(signal?: AbortSignal): Promise<CustomizationRule[]> {
  return customizationRulesFromPayload(await getJSON("/__solomon/rules", "Unable to load rules", { cache: "no-store", signal }));
}

export async function reorderCustomizationRules(ruleIds: number[]): Promise<CustomizationRule[]> {
  const payload = await postJSON("/__solomon/rules/reorder", { ruleIds }, "Unable to reorder rules");
  if (!payload || typeof payload !== "object" || !("rules" in payload) || !Array.isArray(payload.rules)) {
    throw new Error("Unable to reorder rules: invalid response");
  }
  return payload.rules.filter(isCustomizationRule);
}

export async function createCustomizationRule(text: string): Promise<CustomizationRule[]> {
  return customizationRulesFromPayload(await postJSON("/__solomon/rules", { text }, "Unable to create rule"));
}

export async function updateCustomizationRule(ruleId: number, text: string): Promise<CustomizationRule[]> {
  return customizationRulesFromPayload(await postJSON("/__solomon/rules/update", { id: ruleId, text }, "Unable to update rule"));
}

export async function deleteCustomizationRule(ruleId: number): Promise<CustomizationRule[]> {
  return customizationRulesFromPayload(await postJSON("/__solomon/rules/delete", { id: ruleId }, "Unable to delete rule"));
}

export function sameCustomizationRules(left: CustomizationRule[], right: CustomizationRule[]): boolean {
  if (left.length !== right.length) return false;
  return left.every((rule, index) => rule.id === right[index]?.id && rule.text === right[index]?.text && (rule.enabled !== false) === (right[index]?.enabled !== false));
}

export async function fetchCustomizationSkills(signal?: AbortSignal): Promise<CustomizationCatalogItem[]> {
  return fetchCatalogItems("skills", signal);
}

export async function fetchCustomizationMcps(signal?: AbortSignal): Promise<CustomizationCatalogItem[]> {
  return fetchCatalogItems("mcps", signal);
}

export async function setCustomizationMcpDisabled(id: string, disabled: boolean): Promise<CustomizationCatalogItem[]> {
  return catalogItemsFromPayload(await postJSON("/__solomon/mcps", { id, disabled }, "Unable to update MCP"), "mcps");
}

export async function fetchCustomizationSubagents(signal?: AbortSignal): Promise<CustomizationCatalogItem[]> {
  return fetchCatalogItems("subagents", signal);
}

export async function createCustomizationSubagent(provider: string, model: string, detail: string, scores: Array<{ id: string; value: number }>): Promise<CustomizationCatalogItem[]> {
  const response = await fetch(await serverEndpoint("/__solomon/subagents"), {
    body: JSON.stringify({ provider, model, detail, scores }),
    headers: { "Content-Type": "application/json" },
    method: "POST",
  });
  if (!response.ok) {
    const payload = await response.json().catch(() => null);
    throw new Error(typeof payload?.error === "string" ? payload.error : "Could not create this subagent.");
  }
  return catalogItemsFromPayload(await response.json(), "subagents");
}

export async function fetchCustomizationPromptTemplates(signal?: AbortSignal): Promise<CustomizationCatalogItem[]> {
  return fetchCatalogItems("promptTemplates", signal);
}

export type PromptTemplate = {
  content: string;
  id: string;
  modified: boolean;
  title: string;
};

export async function fetchCustomizationPromptTemplate(id: string, signal?: AbortSignal): Promise<PromptTemplate> {
  return promptTemplateFromPayload(await getJSON(`/__solomon/promptTemplate?id=${encodeURIComponent(id)}`, "Unable to load prompt template", { cache: "no-store", signal }));
}

export async function updateCustomizationPromptTemplate(id: string, content: string): Promise<PromptTemplate> {
  return promptTemplateFromPayload(await postJSON("/__solomon/promptTemplates/update", { id, content }, "Unable to update prompt template"));
}

export async function resetCustomizationPromptTemplate(id: string): Promise<PromptTemplate> {
  return promptTemplateFromPayload(await postJSON("/__solomon/promptTemplates/reset", { id }, "Unable to reset prompt template"));
}

function promptTemplateFromPayload(payload: unknown): PromptTemplate {
  const value = payload && typeof payload === "object" && "promptTemplate" in payload
    ? (payload as { promptTemplate: unknown }).promptTemplate
    : payload;
  if (!value || typeof value !== "object") throw new Error("Invalid prompt template payload");
  const record = value as Record<string, unknown>;
  if (typeof record.id !== "string" || typeof record.title !== "string" || typeof record.content !== "string") {
    throw new Error("Invalid prompt template payload");
  }
  return {
    content: record.content,
    id: record.id,
    modified: Boolean(record.modified),
    title: record.title,
  };
}

export async function updateCustomizationSubagent(id: string, detail: string, scores: Array<{ id: string; value: number }> = []): Promise<CustomizationCatalogItem[]> {
  return catalogItemsFromPayload(await postJSON("/__solomon/subagents/update", { id, detail, scores }, "Unable to update subagent"), "subagents");
}

export async function deleteCustomizationSubagent(id: string): Promise<CustomizationCatalogItem[]> {
  return catalogItemsFromPayload(await postJSON("/__solomon/subagents/delete", { id }, "Unable to delete subagent"), "subagents");
}

export function sameCustomizationCatalog(left: CustomizationCatalogItem[], right: CustomizationCatalogItem[]): boolean {
  if (left.length !== right.length) return false;
  return left.every((item, index) => {
    const other = right[index];
    if (!other || item.id !== other.id || item.title !== other.title || item.detail !== other.detail || Boolean(item.disabled) !== Boolean(other.disabled) || (item.badge ?? "") !== (other.badge ?? "")) return false;
    const leftScores = item.scores ?? [];
    const rightScores = other.scores ?? [];
    if (leftScores.length !== rightScores.length) return false;
    return leftScores.every((score, scoreIndex) => score.id === rightScores[scoreIndex]?.id && score.value === rightScores[scoreIndex]?.value);
  });
}

export async function fetchRolesTable(signal?: AbortSignal): Promise<RolesTable> {
  return rolesTableFromPayload(await getJSON("/__solomon/roles-table", "Unable to load roles table", { cache: "no-store", signal }));
}

export async function saveRolesTable(characteristics: string[]): Promise<RolesTable> {
  return rolesTableFromPayload(await postJSON("/__solomon/roles-table", { characteristics }, "Unable to save roles table"));
}

async function fetchCatalogItems(
  key: "skills" | "mcps" | "subagents" | "promptTemplates",
  signal?: AbortSignal,
): Promise<CustomizationCatalogItem[]> {
  return catalogItemsFromPayload(await getJSON(`/__solomon/${key}`, `Unable to load ${key}`, { cache: "no-store", signal }), key);
}

function customizationRulesFromPayload(payload: unknown): CustomizationRule[] {
  if (Array.isArray(payload)) return payload.filter(isCustomizationRule);
  if (!payload || typeof payload !== "object" || !("rules" in payload) || !Array.isArray(payload.rules)) return [];
  return payload.rules.filter(isCustomizationRule);
}

function catalogItemsFromPayload(payload: unknown, key: "skills" | "mcps" | "subagents" | "promptTemplates"): CustomizationCatalogItem[] {
  if (Array.isArray(payload)) return payload.filter(isCustomizationCatalogItem);
  if (!payload || typeof payload !== "object" || !(key in payload)) return [];
  const items = (payload as Record<string, unknown>)[key];
  return Array.isArray(items) ? items.filter(isCustomizationCatalogItem) : [];
}

function isCustomizationRule(value: unknown): value is CustomizationRule {
  return Boolean(
    value
      && typeof value === "object"
      && "id" in value && typeof value.id === "number"
      && "text" in value && typeof value.text === "string"
      && (!("enabled" in value) || typeof value.enabled === "boolean"),
  );
}

function isCustomizationCatalogItem(value: unknown): value is CustomizationCatalogItem {
  if (!(
    value
    && typeof value === "object"
    && "id" in value && typeof value.id === "string"
    && "title" in value && typeof value.title === "string"
    && "detail" in value && typeof value.detail === "string"
    && (!("badge" in value) || typeof value.badge === "string")
    && (!("disabled" in value) || typeof value.disabled === "boolean")
  )) return false;
  if (!("scores" in value) || value.scores === undefined) return true;
  return Array.isArray(value.scores) && value.scores.every((score) => Boolean(
    score
    && typeof score === "object"
    && "id" in score && typeof score.id === "string"
    && "label" in score && typeof score.label === "string"
    && "value" in score && typeof score.value === "number",
  ));
}

function rolesTableFromPayload(payload: unknown): RolesTable {
  const value = payload && typeof payload === "object" && "rolesTable" in payload
    ? (payload as { rolesTable: unknown }).rolesTable
    : payload;
  if (!value || typeof value !== "object") return { catalog: [], characteristics: [], max: 5 };
  const record = value as Record<string, unknown>;
  const catalog = Array.isArray(record.catalog)
    ? record.catalog.filter((entry): entry is RolesTableCharacteristic => Boolean(
      entry
        && typeof entry === "object"
        && "id" in entry && typeof entry.id === "string"
        && "label" in entry && typeof entry.label === "string",
    ))
    : [];
  const characteristics = Array.isArray(record.characteristics)
    ? record.characteristics.filter((entry): entry is string => typeof entry === "string")
    : [];
  const max = typeof record.max === "number" && record.max > 0 ? record.max : 5;
  return { catalog, characteristics, max };
}
