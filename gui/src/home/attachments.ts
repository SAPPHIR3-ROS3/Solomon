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
  return files.map(file => fileFromDataURL(file.data, file.name));
}

export function fileFromDataURL(value: string, name: string): File {
  const comma = value.indexOf(",");
  const header = /^data:([^,]*);base64$/i.exec(value.slice(0, Math.max(0, comma)));
  if (!header) throw new Error("Invalid file attachment response");
  const chunkLength = 4 * megabyte;
  const chunks: BlobPart[] = [];
  for (let start = comma + 1; start < value.length; start += chunkLength) {
    const binary = atob(value.slice(start, start + chunkLength));
    const bytes = new Uint8Array(binary.length);
    for (let index = 0; index < binary.length; index += 1) bytes[index] = binary.charCodeAt(index);
    chunks.push(bytes);
  }
  return new File(chunks, name, { type: header[1] });
}

const videoTypes = new Set(["video/mp4", "video/quicktime", "video/webm", "video/x-matroska", "video/matroska", "video/x-m4v", "video/3gpp"]);
const megabyte = 1024 * 1024;

export function attachmentLimitError(files: { kind: string; size: number }[]): string {
  const videos = files.filter(file => file.kind === "video");
  const others = files.filter(file => file.kind !== "video");
  const total = (items: { size: number }[]) => items.reduce((sum, item) => sum + item.size, 0);
  if (others.some(file => file.size > 5 * megabyte) || total(others) > 20 * megabyte) return "Attachments must be at most 5 MiB each and 20 MiB in total";
  return total(videos) > 64 * megabyte ? "Videos must be at most 64 MiB in total" : "";
}

export function attachmentKind(file: File): "image" | "video" | "file" {
  if (videoTypes.has(file.type) || (!file.type && /\.(mp4|m4v|mov|webm|mkv|3gp)$/i.test(file.name))) return "video";
  return file.type.startsWith("image/") || (!file.type && /\.(png|jpe?g|gif|webp)$/i.test(file.name)) ? "image" : "file";
}

export function normalizeAttachment(file: File): File {
  if (file.type) return file;
  const types: Record<string, string> = {png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg", gif: "image/gif", webp: "image/webp",
    mp4: "video/mp4", m4v: "video/mp4", mov: "video/quicktime", webm: "video/webm", mkv: "video/x-matroska", "3gp": "video/3gpp"};
  const type = types[file.name.toLowerCase().split(".").pop() ?? ""];
  return type ? new File([file], file.name, {type, lastModified: file.lastModified}) : file;
}
