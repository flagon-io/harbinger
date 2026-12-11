// A record's files (services/files): what the API answers, its paths, and the words and checks a page needs before a
// file is uploaded. Kept free of Next.js and the DOM so node --test runs it as it is.

/** One version of a file's bytes. */
export type FileVersion = {
  id: string;
  number: number;
  content_type: string;
  size: number;
  state: "uploading" | "checking" | "ready" | "rejected";
  scan: "pending" | "clean" | "infected" | "skipped";
  rejected_reason: string | null;
  captured_at: string | null;
  created_at: string;
};

/** A file as the API answers it (GET .../attachments, GET .../files/{fileId}). */
export type RecordFile = {
  id: string;
  name: string;
  current_version?: FileVersion | null;
  pending_version?: FileVersion | null;
  attachments: { object: string; id: string; attached_at: string }[];
  /** kept as a record by the app that made it (a signed quote): never renamed, replaced, detached or deleted */
  write_once?: boolean;
  version: number;
  created_by: string | null;
  created_at: string;
  updated_at: string;
};

/** The most a file may be: 64 MiB, as the API takes. */
export const MAX_FILE_BYTES = 64 * 1024 * 1024;

/** The most files a record's page shows at once. */
export const RECORD_FILES_LIMIT = 100;

/** A record's files: /workspaces/{id}/objects/{object}/records/{recordId}/attachments, one file's under it. */
export function attachmentsPath(workspaceId: string, object: string, recordId: string, fileId?: string): string {
  const base = `/workspaces/${workspaceId}/objects/${encodeURIComponent(object)}/records/${recordId}/attachments`;
  return fileId ? `${base}/${fileId}` : base;
}

/** One of a workspace's files, or what's under it (link, versions/{id}/completions). */
export function filePath(workspaceId: string, fileId: string, rest?: string): string {
  return `/workspaces/${workspaceId}/files/${fileId}${rest ? `/${rest}` : ""}`;
}

/**
 * The type to declare for a file the browser chose: its own, lowercase and without parameters, when it's a media type
 * the API takes; application/octet-stream when the browser doesn't know (an empty type) or it's malformed. The API
 * checks the bytes against it anyway.
 */
export function uploadType(type: string): string {
  const bare = type.split(";")[0]!.trim().toLowerCase();
  return /^[a-z0-9][a-z0-9!#$&^_.+-]*\/[a-z0-9][a-z0-9!#$&^_.+-]*$/.test(bare) && bare.length <= 255
    ? bare
    : "application/octet-stream";
}

/** Why a chosen file can't be uploaded, or undefined when it can: empty, or past the limit. */
export function unusableFile(file: { name: string; size: number }): string | undefined {
  if (file.size <= 0) {
    return `${file.name} is empty.`;
  }
  if (file.size > MAX_FILE_BYTES) {
    return `${file.name} is too large. Files can be up to 64 MB.`;
  }
  return undefined;
}

/** A file's name as the API takes it: trimmed, 1 to 255 characters, "Untitled" when there's none. */
export function uploadName(name: string): string {
  const trimmed = name.trim();
  if (trimmed === "") {
    return "Untitled";
  }
  // Cut by code point, so a name is never split inside a character.
  return Array.from(trimmed).slice(0, 255).join("");
}

/** A size in bytes, as people read it: 512 B, 2.4 MB. */
export function formatBytes(bytes: number): string {
  if (bytes < 1024) {
    return `${bytes} B`;
  }
  const units = ["KB", "MB", "GB"];
  let n = bytes / 1024;
  let unit = 0;
  while (n >= 1024 && unit < units.length - 1) {
    n /= 1024;
    unit++;
  }
  return `${n < 10 ? n.toFixed(1) : Math.round(n)} ${units[unit]}`;
}

/** Where a file stands, for its row: ready to open, or why not yet. */
export function fileState(file: RecordFile): { label: string; ready: boolean; failed: boolean } {
  if (file.current_version?.state === "ready") {
    return { label: "Ready", ready: true, failed: false };
  }
  const v = file.pending_version;
  switch (v?.state) {
    case "checking":
      return { label: "Checking", ready: false, failed: false };
    case "rejected":
      return { label: v.rejected_reason ? `Refused: ${v.rejected_reason}` : "Refused", ready: false, failed: true };
    default:
      return { label: "Not uploaded", ready: false, failed: false };
  }
}

/** The version people read, or the one on its way: what a row shows the type and size of. */
export function shownVersion(file: RecordFile): FileVersion | undefined {
  return file.current_version ?? file.pending_version ?? undefined;
}

/** Whether a file is a picture, by its type: what a row shows a picture's icon for. */
export function isImage(contentType: string): boolean {
  return contentType.startsWith("image/");
}
