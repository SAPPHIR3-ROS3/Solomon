import type { ReactNode } from "react";
import type { ModelInfo } from "../projects/models";

export type ModelType = "text" | "image" | "video" | "audio" | "3d" | "decision";

type ModelTypeDefinition = {
  icon: ReactNode;
  id: ModelType;
  label: string;
  outputs: string[];
  upcoming?: boolean;
};

export const modelTypes: ModelTypeDefinition[] = [
  {
    id: "text",
    label: "Text",
    outputs: ["text"],
    icon: <><path d="M12 4v16" /><path d="M4 7V5a1 1 0 0 1 1-1h14a1 1 0 0 1 1 1v2" /><path d="M9 20h6" /></>,
  },
  {
    id: "image",
    label: "Image",
    outputs: ["image"],
    icon: <><rect height="18" rx="2" ry="2" width="18" x="3" y="3" /><circle cx="9" cy="9" r="2" /><path d="m21 15-3.086-3.086a2 2 0 0 0-2.828 0L6 21" /></>,
  },
  {
    id: "video",
    label: "Video",
    outputs: ["video"],
    icon: <><path d="m16 13 5.223 3.482a.5.5 0 0 0 .777-.416V7.87a.5.5 0 0 0-.752-.432L16 10.5" /><rect height="12" rx="2" width="14" x="2" y="6" /></>,
  },
  {
    id: "audio",
    label: "Audio",
    outputs: ["audio", "speech"],
    upcoming: true,
    icon: <><path d="M2 10v3" /><path d="M6 6v11" /><path d="M10 3v18" /><path d="M14 8v7" /><path d="M18 5v13" /><path d="M22 10v3" /></>,
  },
  {
    id: "3d",
    label: "3D",
    outputs: ["3d"],
    upcoming: true,
    icon: <><path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z" /><path d="m3.3 7 8.7 5 8.7-5" /><path d="M12 22V12" /></>,
  },
  {
    id: "decision",
    label: "Decision",
    outputs: ["decision", "decisions"],
    upcoming: true,
    icon: <><circle cx="5" cy="12" r="1.7" /><circle cx="10.5" cy="12" r="1.7" /><circle cx="19" cy="5" r="1.7" /><circle cx="19" cy="12" r="1.7" /><circle cx="19" cy="19" r="1.7" /><path d="M6.7 12h2.1" /><path d="M12.2 12h5.1" /><path d="M11.7 10.8 14 5h3.3" /><path d="M11.7 13.2 14 19h3.3" /></>,
  },
];

const typePriority: ModelType[] = ["video", "image", "text", "audio", "3d", "decision"];

export function upcomingNotice(id: ModelType): string {
  return `${modelTypes.find((type) => type.id === id)?.label} models are not available yet. They will arrive in a future update.`;
}

export function modelType(info: ModelInfo | undefined): ModelType {
  const outputs = new Set((info?.outputs ?? []).map((mode) => mode.trim().toLowerCase()));
  for (const id of typePriority) {
    const definition = modelTypes.find((type) => type.id === id);
    if (definition?.outputs.some((mode) => outputs.has(mode))) return id;
  }
  return "text";
}

export function modelOutputTypes(info: ModelInfo | undefined): ModelType[] {
  const outputs = new Set((info?.outputs ?? []).map((mode) => mode.trim().toLowerCase()));
  const found = modelTypes.filter((type) => type.outputs.some((mode) => outputs.has(mode))).map((type) => type.id);
  return found.length ? found : ["text"];
}

type ModelTypeRailProps = {
  active: ModelType;
  available: Set<ModelType>;
  onSelect: (type: ModelType) => void;
};

export function ModelTypeRail({ active, available, onSelect }: ModelTypeRailProps) {
  return (
    <nav aria-label="Model types" className="welcome-type-rail">
      {modelTypes.map((type) => (
        <button
          aria-disabled={type.upcoming || undefined}
          aria-label={type.upcoming ? `${type.label}, coming soon` : type.label}
          aria-pressed={active === type.id}
          className={active === type.id ? "is-active" : undefined}
          disabled={!type.upcoming && !available.has(type.id)}
          key={type.id}
          onClick={type.upcoming ? undefined : () => onSelect(type.id)}
          title={type.upcoming ? upcomingNotice(type.id) : type.label}
          type="button"
        >
          <svg aria-hidden="true" viewBox="0 0 24 24">{type.icon}</svg>
        </button>
      ))}
    </nav>
  );
}
