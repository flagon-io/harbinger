"use client";

import { CameraIcon, ExternalLinkIcon, PaperclipIcon } from "lucide-react";
import { type ChangeEvent, useRef, useState } from "react";

import { idPrefixes, newTypeId } from "@harbinger/config/typeid";
import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { unusableFile, uploadName, uploadType } from "@/lib/files";

import { completeFileUpload, detachFile, fileLink, startFileUpload } from "./actions";

// A record's files, as its page offers them: Take a photo (the phone's camera, straight in), Attach files (any, several
// at once), and each file's Open and Remove. The bytes go from the browser straight to storage by the link the API
// signs, then the API checks them; the list is drawn again by the server once each is done.

/** The record files are attached to: its workspace, its object's key and its ID. */
export type FilesRecord = { workspaceId: string; object: string; recordId: string };

/** Uploads one file to the record: undefined once it's up and checked, or what went wrong. */
async function uploadOne(record: FilesRecord, file: File, photo: boolean): Promise<string | undefined> {
  const unusable = unusableFile(file);
  if (unusable) {
    return unusable;
  }
  const started = await startFileUpload(
    record.workspaceId,
    record.object,
    record.recordId,
    {
      id: newTypeId(idPrefixes.file),
      name: uploadName(file.name),
      contentType: uploadType(file.type),
      size: file.size,
      // A photo just taken was taken as the browser got it; any other file's time is when it was last changed.
      ...(photo ? { capturedAt: new Date(file.lastModified || Date.now()).toISOString() } : {}),
    },
    crypto.randomUUID(),
  );
  if (!started.ok) {
    return started.message;
  }
  const { fileId, versionId, url, headers } = started.upload;
  try {
    const put = await fetch(url, { method: "PUT", headers, body: file });
    if (!put.ok) {
      return `${file.name} couldn't be uploaded. Try again.`;
    }
  } catch {
    return `${file.name} couldn't be uploaded. Check your connection and try again.`;
  }
  const done = await completeFileUpload(record.workspaceId, fileId, versionId);
  if (!done.ok) {
    return done.message;
  }
  const rejected = done.file.pending_version?.state === "rejected" ? done.file.pending_version : undefined;
  return rejected
    ? `${file.name} was refused: ${rejected.rejected_reason ?? "it isn't what it says it is."}`
    : undefined;
}

/** Take a photo and Attach files: each file uploaded in turn, with how far it's come said as it goes. */
export function AttachFiles({ record }: { record: FilesRecord }) {
  const camera = useRef<HTMLInputElement>(null);
  const files = useRef<HTMLInputElement>(null);
  const [status, setStatus] = useState("");

  async function pick(event: ChangeEvent<HTMLInputElement>, photo: boolean) {
    const chosen = Array.from(event.target.files ?? []);
    event.target.value = "";
    if (chosen.length === 0) {
      return;
    }
    let done = 0;
    for (const [i, file] of chosen.entries()) {
      setStatus(chosen.length === 1 ? `Uploading ${file.name}…` : `Uploading ${i + 1} of ${chosen.length}…`);
      const failed = await uploadOne(record, file, photo);
      if (failed) {
        toast.add({ title: `${file.name} wasn't attached`, description: failed, type: "error" });
      } else {
        done++;
      }
    }
    setStatus("");
    if (done > 0) {
      toast.add({ title: done === 1 ? "The file is attached" : `${done} files are attached`, type: "success" });
    }
  }

  const busy = status !== "";
  return (
    <div className="flex flex-col gap-2 sm:items-end">
      <div className="flex flex-wrap gap-2">
        <Button variant="outline" disabled={busy} onClick={() => camera.current?.click()}>
          <CameraIcon aria-hidden data-icon="inline-start" />
          Take a photo
        </Button>
        <Button variant="outline" disabled={busy} onClick={() => files.current?.click()}>
          <PaperclipIcon aria-hidden data-icon="inline-start" />
          Attach files
        </Button>
      </div>
      <p role="status" className="flex items-center gap-2 text-sm text-muted-foreground empty:hidden">
        {busy && (
          <>
            <Spinner aria-hidden />
            {status}
          </>
        )}
      </p>
      <input
        ref={camera}
        type="file"
        accept="image/*"
        capture="environment"
        className="sr-only"
        tabIndex={-1}
        aria-hidden
        onChange={(e) => void pick(e, true)}
      />
      <input
        ref={files}
        type="file"
        multiple
        className="sr-only"
        tabIndex={-1}
        aria-hidden
        onChange={(e) => void pick(e, false)}
      />
    </div>
  );
}

/** Opens a file by a link asked for as it's opened, in a new tab. */
export function OpenFile({
  record,
  fileId,
  id,
  titleId,
}: {
  record: FilesRecord;
  fileId: string;
  id: string;
  titleId: string;
}) {
  const [pending, setPending] = useState(false);

  async function open() {
    // The tab is opened now, while the click still counts, so a phone doesn't block it, then sent to the link.
    const tab = window.open("about:blank", "_blank");
    if (tab) {
      tab.opener = null;
    }
    setPending(true);
    const link = await fileLink(record.workspaceId, fileId);
    setPending(false);
    if (!link.ok) {
      tab?.close();
      toast.add({ title: "The file can't be opened", description: link.message, type: "error" });
      return;
    }
    if (tab) {
      tab.location.replace(link.url);
    } else {
      window.location.assign(link.url);
    }
  }

  return (
    <Button
      id={id}
      variant="outline"
      size="sm"
      disabled={pending}
      aria-labelledby={`${id} ${titleId}`}
      onClick={() => void open()}
    >
      {pending ? (
        <Spinner aria-hidden data-icon="inline-start" />
      ) : (
        <ExternalLinkIcon aria-hidden data-icon="inline-start" />
      )}
      Open
    </Button>
  );
}

/** Takes a file off the record, asked first. */
export function RemoveFile({
  record,
  fileId,
  name,
  id,
  titleId,
  sectionId,
}: {
  record: FilesRecord;
  fileId: string;
  name: string;
  id: string;
  titleId: string;
  sectionId: string;
}) {
  return (
    <ConfirmButton
      id={id}
      label="Remove"
      ariaLabelledBy={`${id} ${titleId}`}
      title={`Remove ${name}?`}
      description="It's taken off this record. A file on no other record goes to the trash, and is deleted for good after 30 days."
      confirm="Remove"
      action={() => detachFile(record.workspaceId, record.object, record.recordId, fileId)}
      onConfirmed={() => {
        document.getElementById(sectionId)?.focus();
        toast.add({ title: "The file is removed", type: "success" });
      }}
    />
  );
}
