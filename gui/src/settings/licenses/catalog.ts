import { serverEndpoint } from "../../platform";

export type LicenseEntry = { name: string; group: string; license: string; link?: string; text: number };
export type LicenseCatalog = { entries: LicenseEntry[]; texts: string[] };

export const licenseGroups = [
  { id: "component", title: "Bundled components" },
  { id: "go", title: "Go modules" },
  { id: "npm", title: "npm packages" },
  { id: "credit", title: "Architectural credits" },
];

let pending: Promise<LicenseCatalog> | undefined;

export function fetchLicenses(): Promise<LicenseCatalog> {
  pending ??= requestLicenses().catch((error: unknown) => {
    pending = undefined;
    throw error;
  });
  return pending;
}

async function requestLicenses(): Promise<LicenseCatalog> {
  const response = await fetch(await serverEndpoint("/__solomon/licenses"));
  if (!response.ok || !response.headers.get("Content-Type")?.includes("application/json")) {
    throw new Error("Could not load the licenses. Update or restart the Solomon server.");
  }
  const catalog = await response.json();
  if (!Array.isArray(catalog?.entries) || !Array.isArray(catalog?.texts)) throw new Error("The server returned an invalid license list.");
  return catalog;
}

function normalized(value: string) {
  return value.trim().replace(/\s+/g, " ").toLowerCase();
}

export function isNamed(entry: LicenseEntry, query: string) {
  const name = entry.name.toLowerCase();
  const wanted = normalized(query);
  return name === wanted || name.replace(/\/v\d+$/, "").split("/").pop() === wanted;
}

export function filterLicenses(entries: LicenseEntry[], query: string) {
  const wanted = normalized(query);
  if (!wanted) return entries;
  return entries
    .filter((entry) => `${entry.name} ${entry.license}`.toLowerCase().includes(wanted))
    .sort((left, right) => Number(isNamed(right, query)) - Number(isNamed(left, query)));
}
