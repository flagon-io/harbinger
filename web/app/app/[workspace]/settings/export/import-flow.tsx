"use client";

import { FileArchiveIcon, UploadIcon } from "lucide-react";
import { type ChangeEvent, type ReactNode, useCallback, useEffect, useRef, useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Card, CardContent } from "@harbinger/ui/components/ui/card";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@harbinger/ui/components/ui/empty";
import { Progress, ProgressLabel, ProgressValue } from "@harbinger/ui/components/ui/progress";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { formatBytes, IMPORT_ACCEPT, type ImportUpload, unusableArchive } from "@/lib/workspace-exports";

import { checkImport, discardImport, startImport } from "./actions";

type Failure = { title: string; message: string; requestId?: string };

type Phase =
  | { step: "idle" }
  | { step: "chosen"; file: File }
  | { step: "starting"; file: File }
  | { step: "uploading"; file: File; loaded: number }
  | { step: "checking"; file: File };

// Bringing an archive in: choose a .zip (or drop one here), and it's uploaded straight from the browser to where the
// install keeps files, at the address the API gives for it, its progress shown as it goes; then its check (the dry
// run) starts on its own, and the page shows the import from there (`children`, the server's view of the newest one).
// While an import is under way (`underWay`), the API takes no other, so none is offered. This stays where it is on the
// page whatever the server draws around it, so an upload carries on while the page refreshes itself.
export function ImportFlow({
  workspaceId,
  underWay,
  children,
}: {
  workspaceId: string;
  underWay: boolean;
  children: ReactNode;
}) {
  const input = useRef<HTMLInputElement>(null);
  const request = useRef<XMLHttpRequest | null>(null);
  const key = useRef<string | null>(null);
  const [phase, setPhase] = useState<Phase>({ step: "idle" });
  const [failure, setFailure] = useState<Failure>();
  const [over, setOver] = useState(false);
  const sending = phase.step === "starting" || phase.step === "uploading" || phase.step === "checking";

  // Leaving the page mid-upload loses it: the browser asks first.
  useEffect(() => {
    if (!sending) {
      return;
    }
    const warn = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [sending]);

  const choose = useCallback((file: File | undefined) => {
    if (!file) {
      return;
    }
    const problem = unusableArchive(file);
    setFailure(problem ? { title: "That file can't be imported", message: problem } : undefined);
    key.current = null;
    setPhase(problem ? { step: "idle" } : { step: "chosen", file });
  }, []);

  function picked(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = "";
    choose(file);
  }

  // Dropping an archive on the chooser chooses it, as its button does: a shortcut for a mouse, the button being the way
  // for everyone. Bound to the element itself while it's drawn (only while nothing is being sent).
  const dropZone = useCallback(
    (zone: HTMLDivElement | null) => {
      if (!zone) {
        return;
      }
      const enter = (event: DragEvent) => {
        event.preventDefault();
        setOver(true);
      };
      const leave = () => setOver(false);
      const drop = (event: DragEvent) => {
        event.preventDefault();
        setOver(false);
        choose(event.dataTransfer?.files[0]);
      };
      zone.addEventListener("dragover", enter);
      zone.addEventListener("dragleave", leave);
      zone.addEventListener("drop", drop);
      return () => {
        zone.removeEventListener("dragover", enter);
        zone.removeEventListener("dragleave", leave);
        zone.removeEventListener("drop", drop);
      };
    },
    [choose],
  );

  async function send(file: File) {
    setFailure(undefined);
    setPhase({ step: "starting", file });
    key.current ??= crypto.randomUUID();
    const started = await startImport(workspaceId, file.size, key.current);
    if (!started.ok) {
      setFailure({ title: "The import wasn't started", message: started.message, requestId: started.requestId });
      setPhase({ step: "chosen", file });
      return;
    }
    key.current = null;
    setPhase({ step: "uploading", file, loaded: 0 });
    const sent = await upload(started.upload, file, (loaded) => setPhase({ step: "uploading", file, loaded }), request);
    if (sent !== "done") {
      // An upload that didn't finish is no use to anyone: it's discarded, so another can start at once.
      await discardImport(workspaceId, started.importId);
      if (sent === "cancelled") {
        setPhase({ step: "idle" });
        toast.add({ title: "Upload cancelled", description: "Nothing was imported." });
      } else {
        setFailure({
          title: "The archive wasn't uploaded",
          message: "The upload didn't finish. Check your connection and try again.",
        });
        setPhase({ step: "chosen", file });
      }
      return;
    }
    setPhase({ step: "checking", file });
    const checked = await checkImport(workspaceId, started.importId);
    if (!checked.ok) {
      setFailure({
        title: "The archive was uploaded, but its check didn't start",
        message: checked.message,
        requestId: checked.requestId,
      });
    }
    setPhase({ step: "idle" });
  }

  return (
    <div className="flex flex-col gap-4">
      <FailedAlert title={failure?.title ?? ""} message={failure?.message} requestId={failure?.requestId} />
      {phase.step === "uploading" || phase.step === "starting" || phase.step === "checking" ? (
        <Sending phase={phase} onCancel={() => request.current?.abort()} />
      ) : underWay ? null : (
        <Empty ref={dropZone} data-over={over || undefined} className="border data-over:border-primary">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <FileArchiveIcon aria-hidden />
            </EmptyMedia>
            {phase.step === "chosen" ? (
              <>
                <EmptyTitle className="break-all">{phase.file.name}</EmptyTitle>
                <EmptyDescription>
                  {formatBytes(phase.file.size)} · checked first, as a dry run: nothing is written until you import it
                </EmptyDescription>
              </>
            ) : (
              <>
                <EmptyTitle>Choose an archive to import</EmptyTitle>
                <EmptyDescription>
                  A .zip exported from Harbinger, up to 1 GB. Drop it here, or choose it.
                </EmptyDescription>
              </>
            )}
          </EmptyHeader>
          <EmptyContent>
            {phase.step === "chosen" ? (
              <div className="flex flex-wrap justify-center gap-2">
                <Button variant="outline" size="sm" onClick={() => input.current?.click()}>
                  Choose another
                </Button>
                <Button size="sm" onClick={() => send(phase.file)}>
                  <UploadIcon aria-hidden data-icon="inline-start" />
                  Upload and check
                </Button>
              </div>
            ) : (
              <Button variant="outline" size="sm" onClick={() => input.current?.click()}>
                <UploadIcon aria-hidden data-icon="inline-start" />
                Choose archive
              </Button>
            )}
          </EmptyContent>
          <input
            ref={input}
            type="file"
            accept={IMPORT_ACCEPT}
            className="sr-only"
            tabIndex={-1}
            aria-hidden
            onChange={picked}
          />
        </Empty>
      )}
      {phase.step !== "uploading" && phase.step !== "starting" && children}
    </div>
  );
}

// The archive on its way: started, uploading (how much of it, which can be cancelled), then its check starting.
function Sending({
  phase,
  onCancel,
}: {
  phase: Extract<Phase, { step: "starting" | "uploading" | "checking" }>;
  onCancel: () => void;
}) {
  const { file } = phase;
  const loaded = phase.step === "uploading" ? phase.loaded : phase.step === "checking" ? file.size : 0;
  const label =
    phase.step === "starting"
      ? `Starting the import of ${file.name}`
      : phase.step === "uploading"
        ? `Uploading ${file.name}`
        : `Starting the check of ${file.name}`;
  return (
    <Card aria-live="polite">
      <CardContent>
        <Progress value={phase.step === "starting" ? null : Math.round((loaded / Math.max(file.size, 1)) * 100)}>
          <ProgressLabel className="min-w-0 truncate">{label}</ProgressLabel>
          {phase.step !== "starting" && <ProgressValue />}
        </Progress>
        <div className="flex items-center justify-between gap-3">
          <p className="text-sm text-muted-foreground tabular-nums">
            {phase.step === "uploading"
              ? `${formatBytes(loaded)} of ${formatBytes(file.size)} · keep this page open until it's uploaded`
              : phase.step === "checking"
                ? "Uploaded. The dry run is starting: nothing is written."
                : formatBytes(file.size)}
          </p>
          {phase.step === "uploading" ? (
            <Button variant="outline" size="sm" onClick={onCancel}>
              Cancel
            </Button>
          ) : (
            <Spinner aria-hidden />
          )}
        </div>
      </CardContent>
    </Card>
  );
}

// Uploads the archive to where the API said, with exactly the headers it gave, reporting how much has gone as it goes
// (fetch can't say, so it's an XMLHttpRequest). The request is kept in `request`, so Cancel can abort it.
function upload(
  to: ImportUpload,
  file: File,
  progress: (loaded: number) => void,
  request: { current: XMLHttpRequest | null },
): Promise<"done" | "failed" | "cancelled"> {
  return new Promise((resolve) => {
    const xhr = new XMLHttpRequest();
    request.current = xhr;
    xhr.open("PUT", to.url);
    for (const [name, value] of Object.entries(to.headers)) {
      xhr.setRequestHeader(name, value);
    }
    xhr.upload.onprogress = (event) => progress(event.loaded);
    xhr.onload = () => resolve(xhr.status >= 200 && xhr.status < 300 ? "done" : "failed");
    xhr.onerror = () => resolve("failed");
    xhr.ontimeout = () => resolve("failed");
    xhr.onabort = () => resolve("cancelled");
    xhr.onloadend = () => {
      request.current = null;
    };
    xhr.send(file);
  });
}
