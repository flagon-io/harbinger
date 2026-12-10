"use client";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { toast } from "@harbinger/ui/components/ui/toast";

import { askForApp, installApp, removeApp } from "../actions";

// What an install screen offers, each asked first: an owner or admin installs the app, with what it brings, or removes
// it; a member asks them to install it. A refusal (another app still requires it) is shown in the dialog, in the
// API's words. Once done, focus goes to the heading of what it offers, since that has changed.

const focusTitle = () => document.getElementById("install")?.focus();

export function InstallButton({
  workspaceId,
  app,
  brings,
}: {
  workspaceId: string;
  app: { id: string; name: string; versionId: string };
  brings: readonly string[];
}) {
  return (
    <ConfirmButton
      label={`Install ${app.name}`}
      variant="default"
      size="default"
      destructive={false}
      title={`Install ${app.name}?`}
      description={
        brings.length > 0
          ? `${app.name} is installed with ${brings.join(", ")}, each with what it may do in the workspace, as listed.`
          : `${app.name} is installed with what it may do in the workspace, as listed.`
      }
      confirm="Install"
      action={async () => {
        const res = await installApp(workspaceId, app.id, app.versionId);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: `${app.name} installed`, type: "success" });
        focusTitle();
      }}
    />
  );
}

export function AskButton({ workspaceId, app }: { workspaceId: string; app: { id: string; name: string } }) {
  return (
    <ConfirmButton
      label="Ask an admin to install it"
      variant="default"
      size="default"
      destructive={false}
      title={`Ask for ${app.name}?`}
      description="The workspace's owners and admins see your request with its installed apps, to install it or decline."
      confirm="Ask"
      action={async () => {
        const res = await askForApp(workspaceId, app.id);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: `Asked for ${app.name}`, type: "success" });
        focusTitle();
      }}
    />
  );
}

export function RemoveButton({
  workspaceId,
  installationId,
  name,
}: {
  workspaceId: string;
  installationId: string;
  name: string;
}) {
  return (
    <ConfirmButton
      label={`Remove ${name}`}
      size="default"
      title={`Remove ${name}?`}
      description="It can no longer act in this workspace, and what it was granted is gone. The apps it brought stay until you remove them too."
      confirm="Remove"
      action={async () => {
        const res = await removeApp(workspaceId, installationId);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        toast.add({ title: `${name} removed`, type: "success" });
        focusTitle();
      }}
    />
  );
}
