export type AnnouncedReset = {
  announcedAt: number;
  at: number;
  sources: { name: string; url: string }[];
  status: "time" | "day" | "reported";
  url: string;
};

export function announcedResetFromPayload(value: unknown): AnnouncedReset | undefined {
  if (!value || typeof value !== "object") return undefined;
  const { announcedAt, at, sources, status, url } = value as Record<string, unknown>;
  if (typeof at !== "number" || !Number.isFinite(at)) return undefined;
  if (status !== "time" && status !== "day" && status !== "reported") return undefined;
  return {
    announcedAt: typeof announcedAt === "number" ? announcedAt : 0,
    at,
    sources: Array.isArray(sources) ? sources.filter((source) => typeof source?.name === "string" && isWebURL(source.url)).map(({ name, url }) => ({ name, url })) : [],
    status,
    url: isWebURL(url) ? url : "",
  };
}

function isWebURL(value: unknown): value is string {
  return typeof value === "string" && value.startsWith("https://");
}
