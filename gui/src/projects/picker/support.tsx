export function FolderIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z" />
    </svg>
  );
}

export function FolderPlusIcon() {
  return <svg aria-hidden="true" viewBox="0 0 24 24"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z" /><path d="M12 10v6m-3-3h6" /></svg>;
}

export function GitUrlIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="M10 13a5 5 0 0 0 7.07 0l2-2a5 5 0 0 0-7.07-7.07l-1.15 1.15" />
      <path d="M14 11a5 5 0 0 0-7.07 0l-2 2A5 5 0 0 0 12 20.07l1.15-1.15" />
    </svg>
  );
}

export function ChevronLeftIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="m14 5-7 7 7 7" />
    </svg>
  );
}

export function ChevronRightIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="m10 5 7 7-7 7" />
    </svg>
  );
}

export function CheckIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="m5 12.5 4.2 4.2L19 7" />
    </svg>
  );
}

export function normalizeFolderPath(path: string) {
  const normalized = path.replaceAll("\\", "/");
  if (normalized === "/" || normalized === "~" || normalized === "~/") return normalized;
  if (/^[a-zA-Z]:\/?$/.test(normalized)) return `${normalized.slice(0, 2)}/`;
  return normalized.replace(/\/+$/, "");
}

export function displayFolderPath(path: string, homePath: string) {
  const normalized = normalizeFolderPath(path);
  const home = normalizeFolderPath(homePath);
  if (!normalized) return "This PC";
  if (!home) return normalized;
  if (sameFolderPath(normalized, home)) return "~/";

  const prefix = home.endsWith("/") ? home : `${home}/`;
  const insensitive = isWindowsFolderPath(home);
  const matchesHome = insensitive
    ? normalized.toLowerCase().startsWith(prefix.toLowerCase())
    : normalized.startsWith(prefix);
  return matchesHome ? `~/${normalized.slice(prefix.length)}` : normalized;
}

export function parentFolderPath(path: string) {
  const normalized = normalizeFolderPath(path);
  if (normalized === "/") return "/";
  if (/^[a-zA-Z]:\/$/.test(normalized)) return "";
  if (normalized.startsWith("//") && normalized.slice(2).split("/").filter(Boolean).length <= 2) return "";
  const lastSlash = normalized.lastIndexOf("/");
  if (lastSlash < 0) return "";
  return lastSlash === 0 ? "/" : normalizeFolderPath(normalized.slice(0, lastSlash));
}

export function isAbsoluteFolderPath(path: string) {
  const normalized = normalizeFolderPath(path);
  return normalized.startsWith("/")
    || normalized === "~"
    || normalized.startsWith("~/")
    || /^[a-zA-Z]:\//.test(normalized);
}

export function isWindowsFolderPath(path: string) {
  return /^[a-zA-Z]:\//.test(path) || path.startsWith("//");
}

export function sameFolderPath(leftPath: string, rightPath: string) {
  const left = normalizeFolderPath(leftPath);
  const right = normalizeFolderPath(rightPath);
  if (isWindowsFolderPath(left) || isWindowsFolderPath(right)) return left.toLowerCase() === right.toLowerCase();
  return left === right;
}

export function joinFolderPath(parent: string, child: string) {
  const normalizedParent = normalizeFolderPath(parent);
  const normalizedChild = normalizeFolderPath(child).replace(/^\/+/, "");
  if (!normalizedParent) return normalizedChild;
  if (normalizedParent === "/") return `/${normalizedChild}`;
  return `${normalizedParent.replace(/\/$/, "")}/${normalizedChild}`;
}

export function resolveFolderInputPath(input: string, currentPath: string, homePath: string) {
  const normalized = normalizeFolderPath(input.trim());
  if (!normalized || normalized === "This PC") return "";
  if (normalized === "~" || normalized === "~/") return homePath || "~";
  if (normalized.startsWith("~/")) return homePath ? joinFolderPath(homePath, normalized.slice(2)) : "~";
  if (/^[a-zA-Z]:$/.test(input.trim())) return `${normalized.slice(0, 2)}/`;
  if (isAbsoluteFolderPath(normalized)) return normalized;
  return joinFolderPath(currentPath || homePath || "~", normalized);
}

export function folderInputDraft(input: string, currentPath: string, homePath: string) {
  const trimmed = input.trim();
  if (!trimmed) return { path: currentPath, query: "" };
  if (trimmed === "This PC") return { path: "", query: "" };

  const normalizedInput = normalizeFolderPath(trimmed);
  const targetPath = resolveFolderInputPath(trimmed, currentPath, homePath);
  if (!targetPath) return { path: currentPath, query: "" };
  if (trimmed === "~" || trimmed === "~/" || /^[a-zA-Z]:$/.test(trimmed) || /[\\/]$/.test(trimmed)) {
    return { path: targetPath, query: "" };
  }
  if (sameFolderPath(targetPath, currentPath)) return { path: currentPath, query: "" };

  const uncParts = normalizedInput.startsWith("//") ? normalizedInput.slice(2).split("/").filter(Boolean) : [];
  if (uncParts.length === 2) return { path: targetPath, query: "" };

  const lastSlash = targetPath.lastIndexOf("/");
  if (lastSlash < 0) return { path: currentPath, query: targetPath };
  const parentPath = lastSlash === 0 ? "/" : normalizeFolderPath(targetPath.slice(0, lastSlash));
  return { path: parentPath, query: targetPath.slice(lastSlash + 1) };
}
