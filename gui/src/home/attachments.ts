import { nativeBindings, postJSON } from "../platform";

export function attachmentFiles(data: DataTransfer): File[] {
  const files = Array.from(data.items ?? []).filter(item => item.kind === "file").flatMap(item => item.getAsFile() ?? []);
  return files.length ? files : Array.from(data.files ?? []);
}

export function attachmentPaths(data: DataTransfer): string[] {
  const uris = data.getData("text/uri-list");
  return (uris || data.getData("text/plain")).split(/\r?\n/).flatMap(value => {
    let path = value.trim();
    if (!path || path.startsWith("#")) return [];
    if (path.startsWith("file:")) {
      try {
        const url = new URL(path);
        if (url.hostname && url.hostname !== "localhost") return [];
        path = decodeURIComponent(url.pathname);
        if (/^\/[a-z]:\//i.test(path)) path = path.slice(1);
      } catch { return []; }
    } else if (uris) return [];
    else if ((path.startsWith('"') && path.endsWith('"')) || (path.startsWith("'") && path.endsWith("'"))) path = path.slice(1, -1);
    return /^(\/|[a-z]:[\\/])/i.test(path) ? [path] : [];
  });
}

export function supportsNativeAttachments(): boolean {
  return Boolean(nativeBindings()?.ServerBridge?.ReadDroppedFiles || nativeBindings()?.ServerBridge?.ReadDroppedImages);
}

export async function readNativeAttachments(paths: string[]): Promise<File[]> {
  const bridge = nativeBindings()?.ServerBridge;
  const read = bridge?.ReadDroppedFiles ?? bridge?.ReadDroppedImages;
  const files = read ? await read(paths) : await postJSON("/__solomon/filesystem-attachments", {paths}, "Unable to read selected files");
  if (!Array.isArray(files) || files.some(file => !file || typeof file.name !== "string" || typeof file.data !== "string")) throw new Error("Invalid file attachment response");
  return Promise.all(files.map(async file => {
    const blob = await (await fetch(file.data)).blob();
    return new File([blob], file.name, { type: blob.type });
  }));
}

export function attachmentKind(file: File): "image" | "file" {
  return file.type.startsWith("image/") || (!file.type && /\.(png|jpe?g|gif|webp)$/i.test(file.name)) ? "image" : "file";
}

export function normalizeAttachment(file: File): File {
  if (file.type) return file;
  const types: Record<string, string> = {png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg", gif: "image/gif", webp: "image/webp"};
  const type = types[file.name.toLowerCase().split(".").pop() ?? ""];
  return type ? new File([file], file.name, {type, lastModified: file.lastModified}) : file;
}
