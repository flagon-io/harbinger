"use client";

import { DownloadIcon } from "lucide-react";

import { CopyButton } from "@harbinger/ui/components/copy-button";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";

import { recoveryCodesFileName, recoveryCodesText } from "@/lib/sso";

// An owner's recovery codes, shown once, as they're made: to copy, or download as a text file, before closing. Each
// lets them into the workspace for an hour should its identity provider fail. Closing is saying they've stored them:
// they're never shown again, only how many are left.
export function RecoveryCodesDialog({
  workspace,
  codes,
  onDone,
}: {
  workspace: { name: string; slug: string };
  codes: readonly string[] | undefined;
  onDone: () => void;
}) {
  const text = codes ? recoveryCodesText(workspace, codes) : "";

  function download() {
    const url = URL.createObjectURL(new Blob([text], { type: "text/plain" }));
    const link = document.createElement("a");
    link.href = url;
    link.download = recoveryCodesFileName(workspace.slug);
    link.click();
    URL.revokeObjectURL(url);
  }

  return (
    <Dialog open={codes !== undefined} onOpenChange={(open) => !open && onDone()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Save your recovery codes</DialogTitle>
          <DialogDescription>
            Should your identity provider fail, one of these lets you into {workspace.name} for an hour, signed in with
            your password or an emailed code, to fix single sign-on. Each works once. They won&apos;t be shown again:
            keep them somewhere safe, like a password manager.
          </DialogDescription>
        </DialogHeader>
        <ol aria-label="Recovery codes" className="grid grid-cols-2 gap-x-6 gap-y-1 rounded-md bg-muted px-4 py-3">
          {codes?.map((code) => (
            <li key={code} className="font-mono text-sm">
              {code}
            </li>
          ))}
        </ol>
        <div className="flex flex-wrap gap-2">
          <CopyButton value={codes?.join("\n") ?? ""} label="Copy the recovery codes" size="icon-sm" />
          <Button type="button" variant="outline" size="sm" onClick={download}>
            <DownloadIcon aria-hidden data-icon="inline-start" />
            Download
          </Button>
        </div>
        <DialogFooter>
          <Button type="button" onClick={onDone}>
            I&apos;ve stored them
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
